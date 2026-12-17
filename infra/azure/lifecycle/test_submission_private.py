"""Offline checks for explicit, owner-scoped private provisioning. No Vault, SQL or Kubernetes calls."""
import base64
from pathlib import Path
import runpy
import tempfile
import unittest
from unittest.mock import patch

import runtime_secrets as loader


def database(name, user, digit):
    return (f"host=postgres.astracode-app.svc port=5432 dbname={name}_db user={user} "
            f"password={digit * 64} sslmode=verify-full sslrootcert=/run/astra/pg-ca/ca.crt")


class PrivateDelivery(unittest.TestCase):
    def setUp(self):
        self.tls = {"tls.crt": "-----BEGIN CERTIFICATE-----",
                    "client-ca.crt": "-----BEGIN CERTIFICATE-----",
                    "tls.key": "-----BEGIN PRIVATE KEY-----"}
        self.values = dict(self.tls,
            SUBMISSION_PRIVATE_REVIEW_DATABASE_URL=database("submission", "submission_review_solve_service", "a"),
            SUBMISSION_PRIVATE_PROBLEM_URI="spiffe://fixture/problem")

    def test_submission_only_delivers_its_own_secret(self):
        with patch.object(loader, "read_vault", side_effect=[
            {"DATABASE_PASSWORD": "b" * 64}, self.values
        ]) as read, patch.object(loader, "deliver_data") as send:
            loader.deliver_submission_review({"vault_host": "fixture"}, "unused")
            self.assertEqual([c.args[1] for c in read.call_args_list],
                             ["submission-service-runtime", "submission-review-solve-runtime"])
            self.assertEqual(read.call_args.args[3], {"submission-review-solve-runtime"})
            send.assert_called_once_with({"submission-review-solve-runtime": self.values}, initial_only=True)

    def test_submission_rejects_wrong_target_identity_or_reused_login(self):
        key = "SUBMISSION_PRIVATE_REVIEW_DATABASE_URL"
        dsn = self.values[key]
        for change in ({key: dsn.replace("submission_db", "auth_db")},
                       {key: dsn.replace("verify-full", "require")},
                       {key: dsn.replace("submission_review_solve_service", "submission_service")},
                       {key: dsn + " port=5432"}, {"extra": "unused"}, {"tls.crt": "invalid"},
                       {"SUBMISSION_PRIVATE_PROBLEM_URI": "https://fixture/problem"}):
            with self.assertRaises(ValueError):
                loader.generate_submission_review(self.values | change, "b" * 64)
        with self.assertRaises(ValueError):
            loader.generate_submission_review(self.values, "a" * 64)

    def test_auth_private_roles_remain_distinct_and_auth_only(self):
        fields = dict(self.tls, AUTH_PRIVATE_PROBLEM_URI="spiffe://fixture/problem",
                      AUTH_PRIVATE_NOTIFICATION_URI="spiffe://fixture/notification")
        fields["directory-signing-key"] = base64.b64encode(bytes(32)).decode()
        for i, (key, role) in enumerate(loader.AUTH_PRIVATE_DSN_ROLES.items()):
            fields[key] = database("auth", role, str(i))
        self.assertEqual(loader.generate_auth_private(fields, "f"*64), {"auth-private-runtime": fields})
        for key in loader.AUTH_PRIVATE_DSN_ROLES:
            with self.assertRaises(ValueError):
                loader.generate_auth_private(fields | {key: fields[key].replace("auth_db", "submission_db")}, "f"*64)

    def test_review_only_bootstrap_and_secret_do_not_replace_other_authorities(self):
        bootstrap = runpy.run_path(Path(__file__).resolve().parents[2] / "postgres/managed/bootstrap-host.py")["bootstrap"]
        with tempfile.TemporaryDirectory() as directory, patch("subprocess.run") as execute:
            root = Path(directory)
            for name, digit in (("auth", "a"), ("auth-review-account", "b")):
                (root / name).write_text(digit * 64)
                (root / name).chmod(0o600)
            with self.assertRaises(ValueError):
                bootstrap("42", root, auth_private=True, review_only=True)
            bootstrap("42", root, review_only=True)
            execute.assert_called_once()
            self.assertIn("private_login=auth_review_account_service", execute.call_args.args[0])
            self.assertIn("service=astra_bootstrap_auth", execute.call_args.args[0])
        values = dict(self.tls, AUTH_PRIVATE_REVIEW_DATABASE_URL=database("auth", "auth_review_account_service", "b"),
                      AUTH_PRIVATE_PROBLEM_URI="spiffe://fixture/problem")
        for changes in ({}, {"AUTH_PRIVATE_DATABASE_URL": "extra"},
                        {"AUTH_PRIVATE_REVIEW_DATABASE_URL": database("auth", "auth_review_account_service", "a")}):
            with patch.object(loader, "read_vault", side_effect=[{"DATABASE_PASSWORD": "a"*64}, values | changes]), \
                    patch.object(loader, "deliver_data") as send:
                if changes:
                    with self.assertRaises(ValueError):
                        loader.deliver_auth_review({"vault_host": "fixture"}, "unused")
                    send.assert_not_called()
                else:
                    loader.deliver_auth_review({"vault_host": "fixture"}, "unused")
                    send.assert_called_once_with({"auth-private-runtime": values}, initial_only=True)
        with patch("subprocess.check_output", return_value=b'{"data":{"directory-signing-key":"existing"}}'), \
                patch("subprocess.run") as execute, self.assertRaises(ValueError):
            loader.deliver_data({"auth-private-runtime": values}, initial_only=True)
        execute.assert_not_called()

    def test_bootstrap_scopes_role_and_keeps_credentials_out_of_argv(self):
        bootstrap = runpy.run_path(Path(__file__).resolve().parents[2] / "postgres/managed/bootstrap-host.py")["bootstrap"]
        with tempfile.TemporaryDirectory() as directory, patch("subprocess.run") as execute:
            root = Path(directory)
            for name in ("submission", "submission-review-solve"):
                (root / name).write_text("a" * 64)
                (root / name).chmod(0o600)
            with self.assertRaises(ValueError):
                bootstrap("42", root, auth_private=True, submission_private=True)
            with self.assertRaises(ValueError):
                bootstrap("42", root, submission_private=True)
            execute.assert_not_called()
            (root / "submission-review-solve").write_text("b" * 64)
            bootstrap("42", root, submission_private=True)
            execute.assert_called_once()
            argv = execute.call_args.args[0]
            self.assertIn("service=astra_bootstrap_submission", argv)
            self.assertIn("private_login=submission_review_solve_service", argv)
            self.assertFalse(any("b"*64 in arg or "SCRAM" in arg for arg in argv))
            self.assertIn("SCRAM-SHA-256", execute.call_args.kwargs["input"])

    def test_private_binding_is_opt_in_and_matches_approved_templates(self):
        import gitops
        import yaml
        root = Path(__file__).resolve().parents[3]
        desired = {
            "apiVersion": "kustomize.config.k8s.io/v1beta1", "kind": "Kustomization",
            "resources": ["../../overlays/staging"],
            "components": ["../../components/" + name for name in
                           ("on-demand", "auth-private", "kafka-authenticated")],
        }
        self.assertNotIn("submission-review-solve-runtime", gitops.render(root, desired))
        desired["components"].append("../../components/submission-review-solve")
        objects = {(o["kind"], o["metadata"]["name"]): o
                   for o in yaml.safe_load_all(gitops.render(root, desired))
                   if o and o["metadata"].get("namespace") == "astracode-app"}
        for name in ("problem-service", "submission-service"):
            pod = objects["Deployment", name]["spec"]["template"]["spec"]
            self.assertEqual(pod, objects["PodTemplate", "approved-" + name]["template"]["spec"])
            entries = pod["containers"][0]["env"]
            env = {e["name"]: e.get("value") for e in entries}
            self.assertEqual(len(entries), len(env))
            self.assertNotIn("PROBLEM_COMMUNITY_ENABLED", env)
            if name == "problem-service":
                tls = next(v["secret"] for v in pod["volumes"] if v["name"] == "problem-community")
                self.assertEqual(tls["secretName"], "problem-community-client-tls")
                for owner in ("auth", "submission"):
                    prefix = "PROBLEM_COMMUNITY_" + owner.upper()
                    host = owner + "-service.astracode-app.svc"
                    self.assertEqual(env[prefix + "_ADDRESS"], host + ":9092")
                    self.assertEqual(env[prefix + "_SERVER_NAME"], host)
                    ca = owner + "-ca.crt"
                    self.assertIn({"key": ca, "path": ca}, tls["items"])
                    self.assertEqual(env[prefix + "_CA_FILE"], "/run/astra/problem-community/" + ca)
            else:
                self.assertEqual(env["SUBMISSION_PRIVATE_ENABLE_REVIEW_SOLVES"], "true")
                self.assertEqual(env["SUBMISSION_PRIVATE_LISTEN_ADDRESS"], ":9092")
        for direction, key, peer in (("ingress", "from", "problem-service"),
                                     ("egress", "to", "submission-service")):
            rule = objects["NetworkPolicy", "submission-review-solve-" + direction]["spec"]
            self.assertEqual(rule[direction], [{
                key: [{"podSelector": {"matchLabels": {"app.kubernetes.io/name": peer}}}],
                "ports": [{"protocol": "TCP", "port": 9092}],
            }])
