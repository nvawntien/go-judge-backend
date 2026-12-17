import json
import runpy
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import base_plan as plan


class BasePlan(unittest.TestCase):
    def test_pair_records_disabled_schedule_default_in_saved_inputs(self):
        raw = json.dumps(dict(target=dict(slot="S1", tenant_id="tenant", subscription_id="s1"),
                              approved_subscription_ids=dict(S1="s1", S4="s4"), operations={},
                              network=dict(production_https=False), compute=dict(enabled=True))).encode()
        with patch.object(plan, "PAIR", plan.digest(raw)):
            result = json.loads(plan.pair_inputs(raw, "tenant", "s4", "s1"))
        self.assertEqual(result["operations"], {"shutdown": "2359"})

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


class PairPlan(unittest.TestCase):
    def test_only_pair_admission_and_creations(self):
        def create(name):
            return dict(mode="managed", address=name, change=dict(actions=["create"]))

        resources = [create("azurerm_virtual_machine_data_disk_attachment.app[0]")]
        for role in ("app", "judge"):
            resources += [create(f'azurerm_linux_virtual_machine.node["{role}"]'),
                          create(f'azurerm_dev_test_global_vm_shutdown_schedule.node["{role}"]')]
        resources.append(dict(mode="managed", address="terraform_data.compute_admission",
                              change=dict(actions=["update"], before=dict(input=False), after=dict(input=True))))
        data = dict(terraform_version="1.13.5", complete=True, applyable=True, errored=False, resource_changes=resources)
        self.assertEqual(len(plan.pair_inventory(data)), 5)
        for bad in (resources[1:], resources + [create("extra")], resources[:-1]):
            with self.assertRaises(ValueError):
                plan.pair_inventory(data | dict(resource_changes=bad))
        with self.assertRaises(ValueError):
            plan.pair_inventory(data | dict(resource_drift=[{}]))
        with self.assertRaises(ValueError):
            plan.pair_inputs(b"{}", "tenant", "s4", "s1")

    def test_resume_only_missing_private_connectivity(self):
        rows = [dict(mode="managed", address=str(i), change=dict(actions=["no-op"])) for i in range(28)]
        rows[0].update(address=plan.ZONE, change=dict(actions=["no-op"],
                       importing=dict(id=plan.retained("sub")[plan.ZONE])))
        rows[1].update(address=plan.LINK, change=dict(actions=["create"]))
        rows[2].update(address=plan.ENDPOINT, change=dict(actions=["create"]))
        data = dict(complete=True, errored=False, resource_changes=rows)
        self.assertEqual(len(plan.resume_inventory(data, "sub")), 28)
        with self.assertRaises(ValueError):
            plan.resume_inventory(data, "different")
        for actions in (["create"], ["update"], ["delete"], ["delete", "create"]):
            rows[3]["change"]["actions"] = actions
            with self.assertRaises(ValueError):
                plan.resume_inventory(data, "sub")

    def test_partial_state_requires_owning_terraform_anchor(self):
        expected = dict(slot="S1", subscription_id="sub", tenant_id="tenant", location="koreacentral",
                        storage_prefix="astras1", state_container="s1-tfstate")
        attrs = {k: dict(value=expected.copy()) for k in ("input", "output")}
        instance = dict(attributes=attrs)
        anchor = dict(mode="managed", type="terraform_data", name="target", instances=[instance])
        data = dict(outputs={}, resources=[anchor])
        plan.retained_target(data, "sub", "tenant", False)
        with self.assertRaises(KeyError):
            plan.retained_target(data, "sub", "tenant", True)
        for bad in (dict(resources=[]), dict(resources=[anchor, anchor]),
                    dict(outputs=dict(plan_target=dict(value=dict(slot="S2"))))):
            with self.assertRaises(ValueError):
                plan.retained_target(data | bad, "sub", "tenant", False)
        attrs["output"]["value"]["subscription_id"] = "other"
        with self.assertRaises(ValueError):
            plan.retained_target(data, "sub", "tenant", False)

    def test_state_order_preserves_attribute_values(self):
        a = dict(serial=3, resources=[dict(instances=[dict(dependencies=["a", "b"],
                                                           attributes=dict(entries=[1, 2]))])],
                 check_results=[dict(objects=["x", "y"]), dict(objects=None)])
        b = json.loads(json.dumps(a))
        item = b["resources"][0]["instances"][0]
        item["dependencies"].reverse()
        b["check_results"][0]["objects"].reverse()
        b["check_results"].reverse()
        self.assertEqual(plan.canonical_state(a), plan.canonical_state(b))
        item["attributes"]["entries"].reverse()
        self.assertNotEqual(plan.canonical_state(a), plan.canonical_state(b))
        self.assertNotEqual(plan.canonical_state(a), plan.canonical_state(a | dict(serial=4)))


class MailMaintenance(unittest.TestCase):
    def setUp(self):
        guard = Path(__file__).resolve().parents[1] / "environment/reviewed-apply.py"
        self.check = runpy.run_path(str(guard))["smtp_inventory"]
        self.host = "8.8.8.8"
        self.rule = dict(name="Egress-S1-Auth-Submission", direction="Outbound", priority=105,
                         protocol="Tcp", access="Allow", description="", source_port_range="*",
                         source_address_prefix="10.71.0.4", destination_address_prefix=self.host + "/32",
                         destination_port_range="587", source_address_prefixes=[], destination_address_prefixes=[],
                         source_port_ranges=[], destination_port_ranges=[], source_application_security_group_ids=[],
                         destination_application_security_group_ids=[])
        before = dict(name="astra-s1-app-nsg", resource_group_name="astra-s1", security_rule=[dict(name="deny", description="")])
        self.change = dict(actions=["update"], before=before,
                           after=before | dict(security_rule=[self.rule, dict(name="deny", description="")]),
                           after_unknown=dict(security_rule=[{}, {}]))
        self.rows = [dict(address='azurerm_network_security_group.node["app"]', mode="managed", change=self.change)]
        self.rows.extend(dict(address=str(i), mode="managed", change=dict(actions=["no-op"])) for i in range(32))
        self.policy = dict(apiVersion="networking.k8s.io/v1", kind="NetworkPolicy",
                           metadata=dict(namespace="astracode-app", name="s1-auth-smtp"),
                           spec=dict(podSelector=dict(matchLabels={"app.kubernetes.io/name": "auth-service"}),
                                     policyTypes=["Egress"], egress=[dict(to=[dict(ipBlock=dict(cidr="8.8.8.8/32"))],
                                                                      ports=[dict(protocol="TCP", port=587)])]))
        inputs = dict(s1_auth_smtp_ipv4=dict(value=self.host),
                      network=dict(value=dict(production_https=False, smtp_submission=False, tester_ipv4=[])))
        self.data = dict(variables=inputs, terraform_version="1.13.5", complete=True, applyable=True, errored=False,
                         resource_changes=self.rows,
                         planned_values=dict(outputs=dict(s1_auth_smtp_policy=dict(value=self.policy))))

    def test_only_one_private_app_rule(self):
        self.assertEqual(len(self.check(self.data, self.host)), 33)
        for key, value in (("destination_address_prefix", "Internet"), ("source_address_prefix", "*"),
                           ("destination_port_range", "25"), ("priority", 101), ("direction", "Inbound")):
            with patch.dict(self.rule, {key: value}), self.assertRaises(ValueError):
                self.check(self.data, self.host)
        self.policy["spec"]["podSelector"] = {}
        with self.assertRaises(ValueError):
            self.check(self.data, self.host)

    def test_no_other_edits_or_unknowns(self):
        for obj, override in [(self.rows[0], dict(address='azurerm_network_security_group.node["judge"]')),
                              (self.rows[1]["change"], dict(actions=["update"])),
                              (self.change, dict(after_unknown=dict(security_rule=[{"priority": True}]))),
                              (self.change, dict(actions=["delete", "create"])),
                              (self.data, dict(resource_drift=[self.rows[0]])),
                              (self.change["after"], dict(security_rule=[self.rule]))]:
            with patch.dict(obj, override), self.assertRaises(ValueError):
                self.check(self.data, self.host)

    def test_post_boot_attributes_only(self):
        self.change["after"]["security_rule"][1]["description"] = None
        self.data["planned_values"]["outputs"]["vm_ids"] = dict(value={"app": "app-id"})
        for index, (kind, old, new) in enumerate([
                ("network_interface", dict(mac_address="", virtual_machine_id=""),
                 dict(mac_address="AB-CD-EF-12-34-56", virtual_machine_id="app-id")),
                ("linux_virtual_machine", dict(tags=None), dict(tags={}))], 1):
            row = self.rows[index]
            row["address"] = f'azurerm_{kind}.node["app"]'
            row["change"]["before"] = new
            self.data.setdefault("resource_drift", []).append(
                row | dict(change=dict(actions=["update"], before=old, after=new)))
            self.check(self.data, self.host)
            with patch.dict(new, {"other": True}), self.assertRaises(ValueError):
                self.check(self.data, self.host)
        with patch.dict(self.rows[1]["change"]["before"], {"virtual_machine_id": "judge-id"}), self.assertRaises(ValueError):
            self.check(self.data, self.host)
        self.change["after"]["security_rule"][1]["description"] = "edited"
        with self.assertRaises(ValueError):
            self.check(self.data, self.host)

    def test_unchanged_pair_inputs_only(self):
        data = dict(target=dict(tenant_id="t", subscription_id="s1"), approved_subscription_ids=dict(S4="s4", S1="s1"))
        pin = plan.digest(json.dumps(data, sort_keys=True, separators=(",", ":")).encode())
        with patch.object(plan, "RUNNING", pin):
            values = data | dict(s1_auth_smtp_ipv4=self.host)
            self.assertEqual(plan.smtp_inputs(values, "t", "s4", "s1"), self.host)
            for bad in (dict(compute={}), dict(s1_auth_smtp_ipv4="168.63.129.16"), dict(s1_auth_smtp_ipv4="10.71.0.36"),
                        dict(s1_auth_smtp_ipv4="8.8.8.8/24"), dict(network={"production_https": True})):
                with self.assertRaises(ValueError):
                    plan.smtp_inputs(values | bad, "t", "s4", "s1")
