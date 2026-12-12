import copy
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import yaml

import gitops
from test_notification_release import v3
from policy import ARTIFACT_V3
from policy import Refused, envelope, verify_record
from test_policy import fixture


class GitOps(unittest.TestCase):
    def test_moderation_kafka_path_is_limited_to_s2_and_tcp9092(self):
        def network_policies(rendered):
            return {
                (resource["metadata"].get("namespace"), resource["metadata"]["name"]): resource["spec"]
                for resource in yaml.safe_load_all(rendered)
                if resource and resource["kind"] == "NetworkPolicy"
            }

        root = Path(__file__).resolve().parents[2]
        staging = network_policies(gitops.render(root, {
            "apiVersion": "kustomize.config.k8s.io/v1beta1",
            "kind": "Kustomization",
            "resources": ["../../overlays/staging"],
            "components": ["../../components/on-demand"],
        }))
        testing = network_policies(subprocess.check_output([
            "kustomize", "build", str(root / "infra/kubernetes/overlays/testing"),
        ], text=True))
        namespace = "astracode-app"
        egress = (namespace, "moderation-to-kafka")
        ingress = (namespace, "kafka-from-moderation")
        clients = {
            "matchExpressions": [{
                "key": "app.kubernetes.io/name",
                "operator": "In",
                "values": ["notification-service", "problem-service"],
            }],
        }
        broker = {"matchLabels": {"app.kubernetes.io/name": "kafka"}}
        kafka_port = [{"protocol": "TCP", "port": 9092}]
        self.assertEqual(staging[egress], {
            "podSelector": clients,
            "policyTypes": ["Egress"],
            "egress": [{"to": [{"podSelector": broker}], "ports": kafka_port}],
        })
        self.assertEqual(staging[ingress], {
            "podSelector": broker,
            "policyTypes": ["Ingress"],
            "ingress": [{"from": [{"podSelector": clients}], "ports": kafka_port}],
        })
        self.assertEqual(staging[namespace, "kafka"], testing[namespace, "kafka"])
        self.assertNotIn(egress, testing)
        self.assertNotIn(ingress, testing)

    def test_v3_preserves_four_owner_format_and_notification_digest(self):
        payload = v3(3)
        payload["images"]["kafka-init"] = payload["images"]["kafka"]
        record = envelope(payload, ARTIFACT_V3)
        desired = gitops.manifests(record, record["source"])
        notification = next(image for image in desired["images"] if image["name"].endswith("/notification-service"))
        self.assertEqual(notification["newName"] + "@" + notification["digest"], payload["images"]["notification-service"])
        release = next(c for c in desired["configMapGenerator"] if c["name"] == "native-release")
        self.assertIn("release_format=" + ARTIFACT_V3, release["literals"])

    def record(self):
        payload = fixture()
        payload["images"]["kafka-init"] = payload["images"]["kafka"]
        return envelope(payload)

    def test_all_published_digests_and_receipt_are_preserved(self):
        record = self.record()
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            with patch.object(gitops, "latest_source", return_value=record["source"]), patch.object(gitops, "render", return_value="fixture snapshot\n"):
                self.assertTrue(gitops.select(root, record, record["source"]))
            selected = json.loads((root / gitops.VERSION_PATH / "release.json").read_text())
            payload = verify_record(record)
            self.assertEqual(selected["bundle"], record["bundle"])
            for key in ("source", "images", "versions", "configuration_revision"):
                self.assertEqual(selected[key], payload[key])
            self.assertEqual((root / gitops.VERSION_PATH / "workloads.yaml").read_text(), "fixture snapshot\n")
            self.assertFalse((root / gitops.VERSION_PATH / "kustomization.yaml").exists())
            k = gitops.manifests(record, record["source"])
            self.assertTrue(all(x["digest"].startswith("sha256:") for x in k["images"]))
            self.assertEqual(len(k["images"]), 12)
            configs = {x["name"]: x for x in k["configMapGenerator"]}
            for name, files in payload["environments"]["s2"]["files"].items():
                self.assertEqual(configs[name + "-config"]["literals"], [key + "=" + value for key, value in sorted(files.items())])

    def test_stale_build_cannot_write_desired_state(self):
        with tempfile.TemporaryDirectory() as directory:
            with patch.object(gitops, "latest_source", return_value="b" * 40):
                self.assertFalse(gitops.select(Path(directory), self.record(), "a" * 40))
            self.assertEqual(list(Path(directory).iterdir()), [])

    def test_manifest_only_commit_does_not_change_source_selection(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            def git(*args):
                return subprocess.check_output(["git", *args], cwd=root, text=True).strip()
            git("init", "-q")
            git("config", "user.name", "Fixture")
            git("config", "user.email", "fixture@example.invalid")
            (root / "source.txt").write_text("code")
            git("add", "."); git("commit", "-qm", "source")
            source = git("rev-parse", "HEAD")
            version = root / gitops.VERSION_PATH
            version.mkdir(parents=True)
            (version / "release.json").write_text("{}")
            git("add", "."); git("commit", "-qm", "version")
            self.assertEqual(gitops.latest_source(root), source)

    def test_tampered_receipt_is_rejected_before_writing(self):
        record = copy.deepcopy(self.record())
        record["bundle"] = "sha256:" + "0" * 64
        with self.assertRaises(Refused):
            gitops.manifests(record, record["source"])


if __name__ == "__main__":
    unittest.main()
