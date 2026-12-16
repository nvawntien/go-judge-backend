import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import base_plan as plan


class BasePlan(unittest.TestCase):
    def test_only_closed_pinned_base(self):
        inputs = dict(approved_subscription_ids={"S1": "s1", "S4": "s4"},
                      target=dict(slot="S1", tenant_id="tenant", subscription_id="s1",
                                  state_container="s1-tfstate", location="koreacentral",
                                  storage_prefix="astras1"),
                      compute={"enabled": False}, runtime_secret_names=[],
                      network=dict(production_https=False, smtp_submission=False,
                                   tester_ipv4=[], vnet_cidr="10.71.0.0/24"),
                      operations=dict(deployment_active=False), budget=dict(amount=15))

        def check(data):
            raw = json.dumps(data).encode()
            with patch.object(plan, "INPUTS", plan.digest(raw)):
                plan.validate(raw, "tenant", "s4", "s1")

        check(inputs)
        for delta in (dict(target=inputs["target"] | {"slot": "S2"}),
                      dict(compute={"enabled": True}), dict(runtime_secret_names=["key"]),
                      dict(network=inputs["network"] | {"production_https": True}),
                      dict(operations={"deployment_active": True}), dict(budget={"amount": 20})):
            with self.assertRaises(ValueError):
                check(inputs | delta)
        with self.assertRaises(ValueError):
            plan.validate(json.dumps(inputs).encode(), "tenant", "s4", "s1")

    def test_state(self):
        initial = dict(version=4, serial=0, lineage="00000000-0000-4000-8000-000000000001")
        self.assertEqual(plan.state_id(initial), (initial["lineage"], 0))
        for delta in (dict(version=3), dict(serial=True), dict(serial=-1), dict(lineage="")):
            with self.assertRaises(ValueError):
                plan.state_id(initial | delta)

    def test_no_compute_or_non_create(self):
        items = [dict(mode="managed", address="azurerm_resource_group."+name,
                      type="azurerm_resource_group", change=dict(actions=["create"]))
                 for name in ("workload", "operations")]
        data = dict(terraform_version="1.13.5", resource_changes=items)
        self.assertEqual(len(plan.inventory(data)), 2)
        for extra in (dict(type="azurerm_linux_virtual_machine"),
                      dict(type="azurerm_federated_identity_credential"),
                      dict(change=dict(actions=["delete", "create"]))):
            with self.assertRaises(ValueError):
                plan.inventory(data | dict(resource_changes=items+[items[0] | extra]))
        with self.assertRaises(ValueError):
            plan.inventory(data | dict(resource_drift=[{}]))

    def test_encrypted_handoff(self):
        with tempfile.TemporaryDirectory() as work:
            key, cert, src, out = [Path(work, x) for x in ["key", "cert", "src", "out"]]
            plan.run("openssl", "req", "-x509", "-newkey", "rsa:3072", "-nodes", "-subj",
                     "/CN=offline", "-addext", "basicConstraints=critical,CA:FALSE",
                     "-keyout", key, "-out", cert, "-days", "1")
            src.write_bytes(b"private fixture")
            plan.encrypt(src, cert, out)
            self.assertNotIn(src.read_bytes(), out.read_bytes())
            args = ["openssl", "cms", "-decrypt", "-binary", "-inform", "DER",
                    "-in", out, "-inkey", key]
            self.assertEqual(plan.run(*args), src.read_bytes())
            content = bytearray(out.read_bytes())
            content[-1] ^= 1
            out.write_bytes(content)
            with self.assertRaises(subprocess.CalledProcessError):
                plan.run(*args)
