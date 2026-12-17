import base64
import json
from pathlib import Path
import subprocess
import unittest
from unittest.mock import patch

import yaml

import runtime_secrets as loader


def secret(name, data=None, **changes):
    namespace = "astracode-judge" if name == "kafka-judge-tls" else "astracode-app"
    meta = dict(resourceVersion="42", name=name, namespace=namespace, uid="original")
    return json.dumps(dict(type="Opaque", metadata=meta | changes, data=data)).encode()


class QuizDelivery(unittest.TestCase):
    def test_exact_operator_scope(self):
        path = Path(__file__).with_name("quiz-delivery-rbac.yaml")
        resources = list(yaml.safe_load_all(path.read_text()))
        self.assertEqual(len(resources), 4)
        all_names = set(loader.QUIZ_TLS) | {loader.AUTH_PRIVATE_SECRET, loader.SUBMISSION_REVIEW_SECRET}
        self.assertEqual(len(all_names), 9)
        for ns, names in [("astracode-judge", {"kafka-judge-tls"}),
                          ("astracode-app", all_names - {"kafka-judge-tls"})]:
            role, binding = [r for r in resources if r["metadata"]["namespace"] == ns]
            self.assertEqual(role["kind"], "Role")
            self.assertEqual(binding["kind"], "RoleBinding")
            self.assertEqual(binding["roleRef"]["kind"], "Role")
            self.assertEqual(binding["roleRef"]["name"], role["metadata"]["name"])
            self.assertEqual(binding["subjects"], [dict(kind="User", name="astra-secret-loader",
                                                        apiGroup="rbac.authorization.k8s.io")])
            rule, = role["rules"]
            self.assertEqual(set(rule.pop("resourceNames")), names)
            self.assertEqual(rule, dict(apiGroups=[""], resources=["secrets"], verbs=["get", "patch"]))

    def test_roundtrip_all_tls_bindings(self):
        for name, keys in loader.QUIZ_TLS.items():
            with self.subTest(name=name):
                values = {}
                for key in keys:
                    values[key] = ("/wAB" if key.endswith(".p12") else
                                   "-----BEGIN CERTIFICATE-----" if key.endswith(".crt") else
                                   "-----BEGIN PRIVATE KEY-----" if key == "tls.key" else "test-property")
                data = {k: v if k.endswith(".p12") else base64.b64encode(v.encode()).decode()
                        for k, v in values.items()}
                with patch.object(loader, "read_vault", return_value=values) as read, \
                        patch("subprocess.check_output", side_effect=[secret(name), secret(name, data)]) as get, \
                        patch("subprocess.run") as send:
                    loader.deliver_quiz_tls({"vault_host": "fixture"}, "unused", name)
                    read.assert_called_once_with("fixture", name, "unused", {name})
                    send.assert_called_once()
                    self.assertEqual(get.call_count, 2)
                    argv = send.call_args.args[0]
                    self.assertEqual(argv[argv.index("-n") + 1],
                                     "astracode-judge" if name == "kafka-judge-tls" else "astracode-app")
                    self.assertIn("--patch-file=/dev/stdin", argv)
                    self.assertEqual(json.loads(send.call_args.kwargs["input"]),
                                     dict(metadata={"resourceVersion": "42"}, data=data))

    def test_wrong_namespace_ownership_or_occupied(self):
        name = "kafka-judge-tls"
        for old in [secret(name, namespace="astracode-app"), secret(name, uid=None),
                    secret(name, ownerReferences=[{}]), secret(name, {"tls.key": "existing"}),
                    secret(name, resourceVersion=None)]:
            with patch("subprocess.check_output", return_value=old), patch("subprocess.run") as send:
                with self.assertRaises(ValueError):
                    loader.deliver_data({name: {"tls.key": "example"}}, initial_only=True)
                send.assert_not_called()

    def test_no_duplicate_or_blind_retry(self):
        name = "kafka-judge-tls"
        fields = {name: {"tls.key": "example"}}
        current = secret(name, {"tls.key": "ZXhhbXBsZQ=="})
        with patch("subprocess.check_output", return_value=current), patch("subprocess.run") as send:
            loader.deliver_data(fields, initial_only=True)
            send.assert_not_called()
        for after in [secret(name), secret(name, {"tls.key": "ZXhhbXBsZQ=="}, uid="new")]:
            with patch("subprocess.check_output", side_effect=[secret(name), after]), patch("subprocess.run") as send:
                with self.assertRaises(RuntimeError):
                    loader.deliver_data(fields, initial_only=True)
                send.assert_called_once()
        with patch("subprocess.check_output", return_value=secret(name)), \
                patch("subprocess.run", side_effect=subprocess.CalledProcessError(1, "kubectl")) as send:
            with self.assertRaises(subprocess.CalledProcessError):
                loader.deliver_data(fields, initial_only=True)
            send.assert_called_once()

    def test_malformed_pkcs12_and_extra_key_never_patch(self):
        values = {"broker.p12": "bad!", "client-ca.p12": "/wAB", "broker.properties": "property"}
        for fields in [values, values | {"broker.p12": "/wAB", "ca.key": "forbidden"}]:
            with patch.object(loader, "read_vault", return_value=fields), patch.object(loader, "deliver_data") as send:
                with self.assertRaises(ValueError):
                    loader.deliver_quiz_tls({"vault_host": "fixture"}, "unused", "kafka-broker-tls")
                send.assert_not_called()
