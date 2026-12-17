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
    def test_authenticated_kafka_component_is_opt_in_and_matches_admission(self):
        root = Path(__file__).resolve().parents[2]
        desired = {
            "apiVersion": "kustomize.config.k8s.io/v1beta1",
            "kind": "Kustomization",
            "resources": ["../../overlays/staging"],
            "components": ["../../components/on-demand"],
        }

        def render():
            return {
                (o["kind"], o["metadata"].get("namespace"), o["metadata"]["name"]): o
                for o in yaml.safe_load_all(gitops.render(root, desired))
                if o
            }

        baseline = render()
        desired["components"].append("../../components/kafka-authenticated")
        secure = render()
        app, judge = "astracode-app", "astracode-judge"
        config_key = ("ConfigMap", app, "kafka-native-config")
        self.assertEqual(secure.keys() - baseline.keys(), {
            config_key,
            ("NetworkPolicy", app, "moderation-to-kafka"),
            ("NetworkPolicy", app, "kafka-from-moderation"),
        })
        self.assertFalse(baseline.keys() - secure.keys())
        broker_config = secure[config_key]["data"]["server.properties"]
        for setting in (
            "listeners=INTERNAL://:9092,CONTROLLER://localhost:9093",
            "advertised.listeners=INTERNAL://kafka.astracode-app.svc:9092",
            "listener.security.protocol.map=INTERNAL:SSL,CONTROLLER:SSL",
            "ssl.client.auth=required",
            "ssl.endpoint.identification.algorithm=HTTPS",
            "authorizer.class.name=org.apache.kafka.metadata.authorizer.StandardAuthorizer",
            "allow.everyone.if.no.acl.found=false",
            "auto.create.topics.enable=false",
            "super.users=User:CN=broker",
        ):
            self.assertIn(setting, broker_config.splitlines())
        identities = {
            ("Deployment", app, "kafka"): "broker",
            ("Deployment", app, "submission-service"): "submission",
            ("Deployment", judge, "judge-worker"): "judge",
            ("Deployment", app, "problem-service"): "problem",
            ("Deployment", app, "notification-service"): "notification",
            ("Job", app, "kafka-init"): "topic-init",
        }
        expected_changes = set(identities)
        for key, identity in identities.items():
            kind, namespace, name = key
            with self.subTest(workload=name):
                template_key = ("PodTemplate", namespace, "approved-" + name)
                expected_changes.add(template_key)
                spec = secure[key]["spec"]["template"]["spec"]
                template = secure[template_key]["template"]["spec"]
                baseline_spec = baseline[key]["spec"]["template"]["spec"]
                before = baseline_spec["containers"][0]
                after = spec["containers"][0]
                approved = template["containers"][0]
                self.assertEqual(after["env"], approved["env"])
                self.assertEqual(after["volumeMounts"], approved["volumeMounts"])
                self.assertEqual(spec["volumes"], template["volumes"])
                self.assertEqual(spec.get("securityContext"), template.get("securityContext"))
                volume_name = "broker-pkcs12" if identity == "broker" else "kafka-tls"
                self.assertFalse(any(v["name"] == volume_name for v in baseline_spec["volumes"]))
                self.assertEqual(after["image"], before["image"])
                volume = next(v["secret"] for v in spec["volumes"] if v["name"] == volume_name)
                self.assertEqual(volume["secretName"], "kafka-" + identity + "-tls")
                self.assertEqual(volume["defaultMode"], 0o440)
                mount = next(m for m in after["volumeMounts"] if m["name"] == volume_name)
                self.assertTrue(mount["readOnly"])
                settings = {e["name"]: e.get("value") for e in after["env"]}
                self.assertNotIn("NOTIFICATION_ENABLE_MODERATION", settings)
                if identity in {"problem", "notification"}:
                    self.assertNotIn("PROBLEM_COMMUNITY_ENABLED", settings)
                    self.assertEqual(settings["KAFKA_BROKERS"], "kafka.astracode-app.svc:9092")
                    self.assertNotIn("KAFKA_BROKERS", {entry["name"] for entry in before["env"]})
                if identity not in {"broker", "topic-init"}:
                    self.assertEqual(settings["KAFKA_TLS_ENABLED"], "true")
                    self.assertEqual(settings["KAFKA_TLS_SERVER_NAME"], "kafka.astracode-app.svc")
                    self.assertEqual({item["key"] for item in volume["items"]}, {"ca.crt", "tls.crt", "tls.key"})
                if identity == "topic-init":
                    self.assertEqual(settings["KAFKA_COMMAND_CONFIG"], "/run/astra/kafka/client.properties")
                if identity == "broker":
                    self.assertEqual(settings["KAFKA_CFG_LISTENER_SECURITY_PROTOCOL_MAP"], "INTERNAL:SSL,CONTROLLER:SSL")
                    self.assertEqual(settings["KAFKA_CFG_LISTENERS"], "INTERNAL://:9092,CONTROLLER://localhost:9093")
                    self.assertEqual(settings["KAFKA_SKIP_KRAFT_STORAGE_INIT"], "yes")
                    self.assertEqual(settings["KAFKA_CFG_AUTO_CREATE_TOPICS_ENABLE"], "false")
                    self.assertEqual(settings["KAFKA_CFG_ADVERTISED_LISTENERS"], "INTERNAL://kafka.astracode-app.svc:9092")
                    self.assertIn({"name":"data", "persistentVolumeClaim":{"claimName":"kafka-data"}}, spec["volumes"])
        self.assertEqual({key for key in baseline if baseline[key] != secure[key]}, expected_changes)

    def test_moderation_kafka_path_is_limited_to_s2_and_tcp9092(self):
        def network_policies(rendered):
            return {
                (resource["metadata"].get("namespace"), resource["metadata"]["name"]): resource["spec"]
                for resource in yaml.safe_load_all(rendered)
                if resource and resource["kind"] == "NetworkPolicy"
            }

        root = Path(__file__).resolve().parents[2]
        desired = {
            "apiVersion": "kustomize.config.k8s.io/v1beta1",
            "kind": "Kustomization",
            "resources": ["../../overlays/staging"],
            "components": ["../../components/on-demand"],
        }
        baseline = network_policies(gitops.render(root, desired))
        desired["components"].append("../../components/kafka-authenticated")
        staging = network_policies(gitops.render(root, desired))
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
        self.assertNotIn(egress, baseline)
        self.assertNotIn(ingress, baseline)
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
            with patch.object(gitops, "latest_source", return_value=record["source"]), patch.object(gitops, "render", return_value="fixture snapshot\n"), patch.object(gitops, "split_snapshot", return_value=("fixture snapshot\n", "optional snapshot\n")):
                self.assertTrue(gitops.select(root, record, record["source"]))
            selected = json.loads((root / gitops.VERSION_PATH / "release.json").read_text())
            payload = verify_record(record)
            self.assertEqual(selected["bundle"], record["bundle"])
            for key in ("source", "images", "versions", "configuration_revision"):
                self.assertEqual(selected[key], payload[key])
            self.assertEqual((root / gitops.VERSION_PATH / "workloads.yaml").read_text(), "fixture snapshot\n")
            self.assertEqual((root / gitops.VERSION_PATH / "notification.yaml").read_text(), "optional snapshot\n")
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


from test_gitops_split import Split, NativeAdmission  # Included by the existing explicit CI entrypoint.


if __name__ == "__main__":
    unittest.main()
