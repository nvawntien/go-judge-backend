"""Verify the private Notification and Problem relay path in the S2 render."""

from pathlib import Path
import subprocess
import unittest

import yaml

import gitops


ROOT = Path(__file__).resolve().parents[2]
NAMESPACE = "astracode-app"
CLIENTS = {
    "matchExpressions": [{
        "key": "app.kubernetes.io/name",
        "operator": "In",
        "values": ["notification-service", "problem-service"],
    }],
}
BROKER = {"matchLabels": {"app.kubernetes.io/name": "kafka"}}
PORT = [{"protocol": "TCP", "port": 9092}]


def policies(rendered):
    return {
        (resource["metadata"].get("namespace"), resource["metadata"]["name"]): resource["spec"]
        for resource in yaml.safe_load_all(rendered)
        if resource and resource["kind"] == "NetworkPolicy"
    }


class NotificationKafkaNetwork(unittest.TestCase):
    def test_moderation_path_is_limited_to_s2_and_tcp9092(self):
        staging = policies(gitops.render(ROOT, {
            "apiVersion": "kustomize.config.k8s.io/v1beta1",
            "kind": "Kustomization",
            "resources": ["../../overlays/staging"],
            "components": ["../../components/on-demand"],
        }))
        testing = policies(subprocess.check_output([
            "kustomize", "build", str(ROOT / "infra/kubernetes/overlays/testing"),
        ], text=True))
        egress = (NAMESPACE, "moderation-to-kafka")
        ingress = (NAMESPACE, "kafka-from-moderation")
        self.assertEqual(staging[egress], {
            "podSelector": CLIENTS,
            "policyTypes": ["Egress"],
            "egress": [{"to": [{"podSelector": BROKER}], "ports": PORT}],
        })
        self.assertEqual(staging[ingress], {
            "podSelector": BROKER,
            "policyTypes": ["Ingress"],
            "ingress": [{"from": [{"podSelector": CLIENTS}], "ports": PORT}],
        })
        self.assertEqual(staging[NAMESPACE, "kafka"], testing[NAMESPACE, "kafka"])
        self.assertNotIn(egress, testing)
        self.assertNotIn(ingress, testing)
