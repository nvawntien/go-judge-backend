"""Verify the protected receipt offline. Never connect to Argo or a live cluster."""
import json
import os
from pathlib import Path
import unittest
import tempfile
from unittest.mock import patch

import yaml

import contest_selection as s
from s2_contest import kafka


class Trust(unittest.TestCase):
    def test_literal_delta(self):
        self.assertEqual(len(set(kafka.LITERAL)), 14)
        for principal, resource, action, target in kafka.LITERAL:
            self.assertNotIn("*", target)
            if resource == "Group":
                self.assertIn((principal, action, target), [
                    ("contest", "Read", "contest-standings-v1"),
                    ("notification", "Read", "notification-reminder-v1")])
            else:
                self.assertEqual(resource, "Topic")
                self.assertIn(target, kafka.TOPICS)
                self.assertIn(action, ("Create", "Describe") if principal == "topic-init" else ("Read", "Write"))

    def test_client_validation(self):
        # Ephemeral self-signed non-CA test leaf, never part of the S2 trust store.
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            cert = root / "tls.crt"
            kafka.openssl("req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256",
                          "-nodes", "-days", "1", "-subj", "/CN=contest",
                          "-addext", "basicConstraints=critical,CA:FALSE",
                          "-addext", "extendedKeyUsage=clientAuth",
                          "-keyout", root / "tls.key", "-out", cert)
            (root / "ca.crt").write_bytes(cert.read_bytes())
            with self.assertRaises(ValueError):
                kafka.check(root)
            digest = kafka.sha256(kafka.ssl.PEM_cert_to_DER_cert(cert.read_text())).hexdigest()
            with patch.object(kafka, "ROOT", digest):
                kafka.check(root)
                (root / "tls.key").chmod(0o644)
                with self.assertRaises(ValueError):
                    kafka.check(root)

    def test_unbound(self):
        with self.assertRaises(ValueError):
            kafka.check(Path(__file__).parent)
        with self.assertRaises(s.Refused):
            s.candidate({"bundle": "sha256:" + "0"*64}, s.build.ROOT)


@unittest.skipUnless(os.environ.get("CONTEST_RECEIPT"), "requires PR 250 publication artifact")
class Selection(unittest.TestCase):
    def test_actual_publication(self):
        receipt = json.loads(Path(os.environ["CONTEST_RECEIPT"]).read_text())
        temp = self.enterContext(tempfile.TemporaryDirectory())
        base = s.build.source_tree(s.build.ROOT, s.SOURCE, Path(temp)) / s.gitops.VERSION_PATH
        closed = s.candidate(receipt, s.build.ROOT, prestage=True)
        for filename in ("notification.yaml", "release.json"):
            self.assertEqual(closed[filename], (base / filename).read_text())
        before = list(yaml.safe_load_all((base / "workloads.yaml").read_text()))
        after = list(yaml.safe_load_all(closed["workloads.yaml"]))
        self.assertEqual(len(after), len(before) + 4)
        for old, new in zip(before, after):
            if old["kind"] != "ValidatingAdmissionPolicy":
                self.assertEqual(old, new)
        self.assertEqual(s.one(after, "Deployment", "contest-service")["spec"]["replicas"], 0)
        selected = s.candidate(receipt, s.build.ROOT)
        docs = list(yaml.safe_load_all(selected["workloads.yaml"])) + list(yaml.safe_load_all(selected["notification.yaml"]))
        rule, = s.one(docs, "ValidatingAdmissionPolicy", "astracode-workloads")["spec"]["matchConditions"]
        original, = s.one(before, "ValidatingAdmissionPolicy", "astracode-workloads")["spec"]["matchConditions"]
        self.assertIn('"contest-service"', rule["expression"])
        self.assertEqual(rule["expression"].replace(', "contest-service"]', ']'), original["expression"])
        self.assertEqual(s.one(docs, "Deployment", "contest-service")["spec"]["replicas"], 1)
        self.assertEqual(s.one(docs, "Job", "migrate-contest")["metadata"]["annotations"][s.WAVE], "-1")
        for name in ("notification-service", "contest-service", "auth-service"):
            spec = s.one(docs, "Deployment", name)["spec"]["template"]["spec"]
            env = {e["name"]: e.get("value") for e in spec["containers"][0]["env"]}
            if name == "notification-service":
                for switch in ("NOTIFICATION_ENABLE_EMAIL", "NOTIFICATION_ENABLE_INAPP_ADMISSION"):
                    self.assertEqual(env[switch], "false")
                self.assertEqual(env["NOTIFICATION_SMTP_HOST"], "127.0.0.1")
                _, sink, clock = spec["containers"]
                self.assertNotIn("env", sink)
                self.assertEqual(sink["image"], clock["image"])
                self.assertEqual({v["name"] for v in sink["volumeMounts"]}, {"fixture", "receipts"})
            elif name == "contest-service":
                self.assertEqual(env["CONTEST_REMINDER_FACTS"], "false")
            else:
                self.assertEqual(env["AUTH_PRIVATE_ENABLE_FEATURES"], "email-recipient,review-account")

    def test_notification_only_repair(self):
        receipt = json.loads(Path(os.environ["CONTEST_RECEIPT"]).read_text())
        sha = "1" * 40
        base = "51bd94b8d84aaa71b2d59f76cfc70b79fb734a17"
        proof = dict(source=sha, base="develop", pull_request=258)
        changes = "\n".join(["scripts/release/build.py", "scripts/release/test_contest_selection.py",
                             "services/notification/cmd/server/main.go",
                             "services/notification/cmd/server/supervisor.go",
                             "services/notification/cmd/server/supervisor_test.go"])
        with patch.object(s.build, "output", side_effect=[base, changes]):
            retained = s.build.notification_repair(s.build.ROOT, sha, proof, receipt)
        expected = s.verify_record(receipt, s.SOURCE)["images"].copy()
        del expected["notification-service"]
        self.assertEqual(retained, expected)
        for parent, scope, bundle in [(sha, changes, s.BUNDLE), (base, changes + "\npkg/other.go", s.BUNDLE),
                                      (base, changes, "sha256:" + "0"*64)]:
            with patch.object(s.build, "output", side_effect=[parent, scope]), self.assertRaises(s.Refused):
                s.build.notification_repair(s.build.ROOT, sha, proof, dict(receipt, bundle=bundle))
