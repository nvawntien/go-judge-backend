"""Verify the selected S2 gateway profile and its published configuration."""

import importlib.util
import copy
import hashlib
import os
import shutil
from pathlib import Path
import subprocess
import sys
import tempfile
from types import ModuleType
import unittest
from unittest.mock import patch

import yaml

import build
import gitops
import quiz
import quiz_candidate
from policy import Refused
from test_notification_release import v3

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("notification_gateway_generator", ROOT / "envoy/generate.py")
generator = importlib.util.module_from_spec(spec)
spec.loader.exec_module(generator)


def routes(config):
    return config["static_resources"]["listeners"][0]["filter_chains"][0]["filters"][0]["typed_config"]["route_config"]["virtual_hosts"][0]["routes"]


class NotificationGateway(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.sha = "d" * 40
        cls.stage = list(yaml.safe_load_all(build.render_bound(ROOT, "staging", "s2", cls.sha)))
        cls.testing = list(yaml.safe_load_all(build.render_bound(ROOT, "testing", "s3", cls.sha)))
        cls.native = list(yaml.safe_load_all(gitops.render(ROOT, {
            "apiVersion": "kustomize.config.k8s.io/v1beta1", "kind": "Kustomization",
            "resources": ["../../overlays/staging"],
            "components": ["../../components/on-demand"],
        })))

    def object(self, objects, kind, name):
        return next(o for o in objects if o["kind"] == kind and o["metadata"]["name"] == name)

    def envoy(self, objects):
        deployment = self.object(objects, "Deployment", "envoy")
        name = next(v["configMap"]["name"] for v in deployment["spec"]["template"]["spec"]["volumes"] if v["name"] == "config")
        return yaml.safe_load(self.object(objects, "ConfigMap", name)["data"]["envoy.yaml"])

    def test_selected_profile_is_exact_accepted_generator_output(self):
        path = ROOT / "infra/kubernetes/overlays/staging/notification-envoy.prod.yaml"
        selected = generator.build(True, notifications=True, membership=True)
        self.assertEqual(yaml.safe_load(path.read_text()), selected)
        self.assertEqual(self.envoy(self.native), selected)
        active = {r["name"]: r for r in routes(self.envoy(self.stage)) if "metadata" in r}
        notification = generator.build(True, notifications=True)
        baseline = {r["name"]: r for r in routes(notification) if "metadata" in r}
        self.assertEqual(len(baseline), 55)
        self.assertEqual(set(active) - set(baseline), {
            "GET /api/v1/me/membership", "POST /api/v1/me/membership/checkout",
            "GET /api/v1/admin/users/{user_id}/membership", "POST /api/v1/admin/users/{user_id}/membership",
            "DELETE /api/v1/admin/users/{user_id}/membership",
        })
        for name, route in baseline.items():
            self.assertEqual(active[name], route)

    def test_actual_publication_binds_selected_and_default_log_identity(self):
        for objects, environment in ((self.stage, "s2"), (self.testing, "s3")):
            found = []
            def visit(item):
                if isinstance(item, dict):
                    if item.get("service") == "envoy" and "correlation_id" in item:
                        found.append(item)
                    for child in item.values():
                        visit(child)
                elif isinstance(item, list):
                    for child in item:
                        visit(child)
            visit(self.envoy(objects))
            self.assertTrue(found)
            for log in found:
                self.assertEqual(log["environment"], environment)
                self.assertEqual(log["version"], "sha-" + self.sha)

    def test_native_exact_template_private_mounts_and_backend_order(self):
        deployment = self.object(self.native, "Deployment", "envoy")
        pod = deployment["spec"]["template"]["spec"]
        self.assertEqual(pod, self.object(self.native, "PodTemplate", "approved-envoy")["template"]["spec"])
        container = pod["containers"][0]
        self.assertEqual(container["command"], ["envoy"])
        self.assertEqual(container["resources"]["limits"], {"cpu": "1", "memory": "512Mi"})
        volumes = {v["name"]: v for v in pod["volumes"]}
        mounts = {v["name"]: v for v in container["volumeMounts"]}
        for name, secret in (("notification-upstream", "notification-upstream-ca"), ("notification-gateway", "notification-gateway-tls")):
            self.assertEqual(volumes[name]["secret"], {"secretName": secret, "defaultMode": 288})
            self.assertEqual(mounts[name]["mountPath"], "/etc/envoy/secrets/" + name)
            self.assertTrue(mounts[name]["readOnly"])
        self.assertEqual(deployment["metadata"]["annotations"]["argocd.argoproj.io/sync-wave"], "1")
        backend = self.object(self.native, "Deployment", "notification-service")
        self.assertEqual(backend["metadata"]["annotations"]["argocd.argoproj.io/sync-wave"], "0")
        policy = self.object(self.native, "NetworkPolicy", "envoy-to-notification")
        self.assertEqual(policy["spec"]["policyTypes"], ["Egress"])
        self.assertEqual(policy["spec"]["egress"], [{"to": [{
            "namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "astracode-app"}},
            "podSelector": {"matchLabels": {"app.kubernetes.io/name": "notification-service"}},
        }], "ports": [{"protocol": "TCP", "port": 8084}]}])

    def test_unselected_quiz_moderation_assembly(self):
        # Compare the combined profile to the reviewed transport/authority
        # components. Nothing else may change, including network and RBAC.
        def render(*components):
            desired = {
                "apiVersion": "kustomize.config.k8s.io/v1beta1", "kind": "Kustomization",
                "resources": ["../../overlays/staging"],
                "components": ["../../components/" + name for name in ("on-demand", *components)],
            }
            return gitops.render(ROOT, desired)

        def inventory(*snapshots):
            result = {}
            for snapshot in snapshots:
                for obj in yaml.safe_load_all(snapshot):
                    key = obj["kind"], obj["metadata"].get("namespace"), obj["metadata"]["name"]
                    self.assertNotIn(key, result)
                    result[key] = obj
            return result

        prior = inventory(render("auth-private", "kafka-authenticated", "submission-review-solve"))
        selected = render("notification-moderation")
        candidate = inventory(selected)
        namespace = "astracode-app"
        for service, flag in (("problem-service", "PROBLEM_COMMUNITY_ENABLED"),
                              ("notification-service", "NOTIFICATION_ENABLE_MODERATION")):
            deployment = candidate["Deployment", namespace, service]["spec"]["template"]
            approved = candidate["PodTemplate", namespace, "approved-" + service]["template"]
            self.assertEqual(deployment["spec"], approved["spec"])
            for spec in (deployment, approved):
                entries = next(c["env"] for c in spec["spec"]["containers"] if c["name"] == service)
                env = {entry["name"]: entry.get("value") for entry in entries}
                self.assertEqual(len(entries), len(env))
                self.assertEqual(env["KAFKA_BROKERS"], "kafka.astracode-app.svc:9092")
                self.assertEqual(env["KAFKA_TLS_ENABLED"], "true")
                self.assertIn("ASTRA_POD_UID", env)
                if service == "problem-service":
                    for owner in ("AUTH", "SUBMISSION"):
                        prefix = "PROBLEM_COMMUNITY_" + owner
                        self.assertEqual(env[prefix + "_ADDRESS"], env[prefix + "_SERVER_NAME"] + ":9092")
                else:
                    self.assertEqual(env["NOTIFICATION_ENABLE_FEATURES"], "inbox,realtime")
                    self.assertEqual([k for k in env if k.startswith("NOTIFICATION_ENABLE_")
                                      and k != "NOTIFICATION_ENABLE_FEATURES"], [flag])
                entries.remove({"name": flag, "value": "true"})
            for objects in (self.native, self.stage):
                pod = self.object(objects, "Deployment", service)["spec"]["template"]["spec"]
                self.assertFalse(any(e["name"] == flag for c in pod["containers"] for e in c.get("env", [])))
        self.assertEqual(candidate, prior)

        core, optional = gitops.split_snapshot(selected)
        inventory(core, optional)
        self.assertIn(("Deployment", namespace, "notification-service"), inventory(optional))
        self.assertIn(("Deployment", namespace, "problem-service"), inventory(core))
        # The backend component alone cannot rewrite an already bound gateway.
        self.assertEqual(self.envoy(list(yaml.safe_load_all(selected))), self.envoy(self.native))

    def test_quiz_gateway_before_release_binding(self):
        # The publisher binds the bootstrap before GitOps composes components.
        # Exercise this order in an isolated source tree.
        profile = generator.build(True, notifications=True, membership=True, quiz_moderation=True)
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for folder in ("base", "components", "observability", "overlays"):
                relative = Path("infra/kubernetes") / folder
                shutil.copytree(ROOT / relative, root / relative)
            shutil.copytree(ROOT / "infra/kafka", root / "infra/kafka")
            (root / "envoy").mkdir()
            for name in ("kustomization.yaml", "envoy.prod.yaml", "edge.lua"):
                shutil.copyfile(ROOT / "envoy" / name, root / "envoy" / name)
            path = root / "infra/kubernetes/overlays/staging/notification-envoy.prod.yaml"
            path.write_text(yaml.safe_dump(profile, sort_keys=False))
            bound = self.envoy(list(yaml.safe_load_all(build.render_bound(root, "staging", "s2", self.sha))))
        baseline = self.envoy(self.stage)
        extra = {
            "PUT /api/v1/quizzes/{quiz_id}/draft",
            "POST /api/v1/quizzes/{quiz_id}/reviews",
            "GET /api/v1/content-reviews",
            "GET /api/v1/content-reviews/{review_id}",
            "POST /api/v1/content-reviews/{review_id}/claim",
            "POST /api/v1/content-reviews/{review_id}/decisions",
            "GET /api/v1/content-reviews/{review_id}/decisions/{decision_id}",
        }
        additions = [route for route in routes(bound) if route.get("name") in extra]
        self.assertCountEqual([route["name"] for route in additions], extra)
        for route in additions:
            self.assertEqual(route["route"]["cluster"], "problem-service")
            policy = route["metadata"]["filter_metadata"]["envoy.filters.http.lua"]
            self.assertTrue(policy["protected"])
        # Each path also adds an OPTIONS preflight. Compare the complete
        # generated route list, including preflights and numbered fallbacks.
        self.assertEqual(routes(bound), routes(profile))
        self.assertEqual([r for r in routes(bound) if "metadata" in r and r["name"] not in extra],
                         [r for r in routes(baseline) if "metadata" in r])
        routes(bound).clear()
        routes(baseline).clear()
        self.assertEqual(bound, baseline)

    def test_quiz_candidate_requires_matching_gateway_and_migrations(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for folder in ("base", "components", "observability", "overlays"):
                relative = Path("infra/kubernetes") / folder
                shutil.copytree(ROOT / relative, root / relative)
            for relative in ["infra/kafka", *(f"services/{o}/migrations" for o in quiz.VERSIONS)]:
                shutil.copytree(ROOT / relative, root / relative)
            (root / "envoy").mkdir()
            for name in ("generate.py", "routes.json", "kustomization.yaml", "envoy.prod.yaml", "edge.lua"):
                shutil.copyfile(ROOT / "envoy" / name, root / "envoy" / name)
            # Validate any release input before exercising the absent-input case
            # in the disposable copy. The checkout may already select Quiz.
            if quiz.selected(root):
                self.assertEqual((root / quiz.BOOTSTRAP).read_bytes(), (ROOT / quiz.BOOTSTRAP).read_bytes())
                (root / quiz.BOOTSTRAP).unlink()
            self.assertFalse(quiz.selected(root))
            files = quiz_candidate.rehearse(root, self.sha)
            self.assertTrue(quiz.selected(root))
            migrations = {o + "/" + f.name: hashlib.sha256(f.read_bytes()).hexdigest()
                          for o in quiz.VERSIONS for f in (root / "services" / o / "migrations").glob("*.sql")}
            payload = dict(kind="canonical", configuration_revision=self.sha, versions=quiz.VERSIONS,
                           migration_files=migrations, environments={"s2": {"files": {"envoy": files}}})
            quiz.check_release(root, self.sha, payload)
            for change in (dict(configuration_revision="0" * 40), dict(kind="rehearsal"),
                           dict(versions=dict(quiz.VERSIONS, notification=6)), dict(migration_files={})):
                with self.assertRaises(Refused):
                    quiz.check_release(root, self.sha, dict(payload, **change))
            with self.assertRaises(Refused):
                quiz.check_gateway(root, self.sha, dict(files, **{"edge.lua": ""}))
            with self.assertRaises(Refused):
                quiz.check_gateway(root, self.sha, dict(files, **{"envoy.yaml": (root / quiz.OVERLAY).read_text()}))
            with self.assertRaises(Refused):
                build.render_bound(root, "testing", "s3", self.sha, moderation=True)
            extra = root / "services/notification/migrations/00006_unselected.sql"
            extra.touch()
            with self.assertRaises(Refused):
                quiz.selected(root)
            extra.unlink()
            (root / quiz.BOOTSTRAP).write_text("unreviewed")
            with self.assertRaises(Refused):
                quiz.selected(root)

    def test_testing_and_default_gateway_remain_off(self):
        default = generator.build(True)
        self.assertEqual(routes(self.envoy(self.testing)), routes(default))
        self.assertNotIn("notification-service", [c["name"] for c in self.envoy(self.testing)["static_resources"]["clusters"]])
        pod = self.object(self.testing, "Deployment", "envoy")["spec"]["template"]["spec"]
        self.assertFalse(any(v["name"].startswith("notification-") for v in pod["volumes"]))
        self.assertFalse(any(o["metadata"]["name"] == "envoy-to-notification" for o in self.testing))
        self.assertEqual(yaml.safe_load((ROOT / "envoy/envoy.prod.yaml").read_text()), default)

    def test_real_publisher_command_enables_only_canonical_website(self):
        class CapturedBuild(Exception):
            pass

        ci = v3()["ci"]
        sha = ci["source"]
        def output(*args, **kwargs):
            if args == ("git", "rev-parse", "HEAD"):
                return sha
            if args[:2] == ("git", "status"):
                return ""
            if "--format=%ct" in args:
                return "1797033600"
            if "--format=%cI" in args:
                return "2026-12-12T00:00:00+00:00"
            raise AssertionError("Unexpected command before Docker build")

        # Only external plugin transport and Git source extraction are replaced;
        # execute the publisher's actual command construction and CI validation.
        grafana = ModuleType("grafana")
        grafana.prepare = lambda *args: None
        for kind, name, enabled, moderation in (("canonical", "website", True, False),
                                                ("canonical", "website", True, True),
                                                ("rehearsal", "website", False, True),
                                                ("canonical", "auth-service", False, True)):
            commands = []
            def run(command, **kwargs):
                if command[0] == "curl":
                    return subprocess.CompletedProcess(command, 0)
                if command[:3] == ["docker", "buildx", "build"]:
                    commands.append(command)
                    raise CapturedBuild()
                raise AssertionError("Unexpected command before Docker build")
            with self.subTest(kind=kind, image=name), tempfile.TemporaryDirectory() as directory:
                # This V3 fixture predates Contest. Give it the original owner inventory.
                source = Path(directory) / "v3"
                (source / "services").mkdir(parents=True)
                for entry in ("services/notification", "infra", "tools", "build"):
                    (source / entry).symlink_to(ROOT / entry, target_is_directory=True)
                with patch.dict(os.environ, {"GITHUB_RUN_ID": ci["run"], "GITHUB_RUN_ATTEMPT": ci["attempt"]}), \
                        patch.dict(sys.modules, {"grafana": grafana}), \
                        patch.object(quiz, "selected", return_value=moderation), \
                        patch.object(build, "output", side_effect=output), \
                        patch.object(build, "source_tree", return_value=source), \
                        patch.object(build, "DOCKERFILES", {name: build.DOCKERFILES[name]}), \
                        patch.object(build.subprocess, "run", side_effect=run):
                    with self.assertRaises(CapturedBuild):
                        build.build(ROOT, kind, copy.deepcopy(ci), {"source": sha},
                                    "synthetic/astracode", Path(directory))
                self.assertEqual(len(commands), 1)
                self.assertEqual("NEXT_PUBLIC_NOTIFICATIONS_ENABLED=true" in commands[0], enabled)
                self.assertEqual("NEXT_PUBLIC_NOTIFICATION_REVIEW_DETAILS=true" in commands[0], enabled and moderation)
                self.assertIn("--push", commands[0])
                self.assertIn("VERSION=sha-" + sha, commands[0])


if __name__ == "__main__":
    unittest.main()
