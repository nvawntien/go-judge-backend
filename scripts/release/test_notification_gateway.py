"""Verify the selected S2 gateway profile and its published configuration."""

import importlib.util
import copy
import os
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
        for kind, name, enabled in (("canonical", "website", True),
                                    ("rehearsal", "website", False),
                                    ("canonical", "auth-service", False)):
            commands = []
            def run(command, **kwargs):
                if command[0] == "curl":
                    return subprocess.CompletedProcess(command, 0)
                if command[:3] == ["docker", "buildx", "build"]:
                    commands.append(command)
                    raise CapturedBuild()
                raise AssertionError("Unexpected command before Docker build")
            with self.subTest(kind=kind, image=name), tempfile.TemporaryDirectory() as directory:
                with patch.dict(os.environ, {"GITHUB_RUN_ID": ci["run"], "GITHUB_RUN_ATTEMPT": ci["attempt"]}), \
                        patch.dict(sys.modules, {"grafana": grafana}), \
                        patch.object(build, "output", side_effect=output), \
                        patch.object(build, "source_tree", return_value=ROOT), \
                        patch.object(build, "DOCKERFILES", {name: build.DOCKERFILES[name]}), \
                        patch.object(build.subprocess, "run", side_effect=run):
                    with self.assertRaises(CapturedBuild):
                        build.build(ROOT, kind, copy.deepcopy(ci), {"source": sha},
                                    "synthetic/astracode", Path(directory))
                self.assertEqual(len(commands), 1)
                self.assertEqual("NEXT_PUBLIC_NOTIFICATIONS_ENABLED=true" in commands[0], enabled)
                self.assertIn("--push", commands[0])
                self.assertIn("VERSION=sha-" + sha, commands[0])


if __name__ == "__main__":
    unittest.main()
