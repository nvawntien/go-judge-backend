"""Regressions for initial compute, failed replacement recovery and plan scoping."""

from copy import deepcopy
from datetime import datetime, timedelta, timezone
from pathlib import Path
import json
import os
import runpy
import tempfile
from zipfile import ZipFile
import signal
import subprocess
import unittest
from unittest.mock import Mock, patch


runner = runpy.run_path(Path(__file__).resolve().parents[1] / "reviewed-apply.py")
verify = runner["verify"]
live = runner["check_azure_compute"]
post = runner["check_azure_schedules"]
apply_compute = runner["apply_compute"]
emergency = runpy.run_path(
    Path(__file__).resolve().parents[2] / "lifecycle" / "emergency.py"
)["run"]
Refused = runner["Refused"]
NODES, ATTACHMENT, DISK, SCHEDULES = (
    runner[name] for name in ("NODES", "ATTACHMENT", "DISK", "SCHEDULES")
)


class ProductionBackend(unittest.TestCase):
    client = "00000000-0000-4000-8000-000000000001"
    provider = "00000000-0000-4000-8000-000000000002"

    def test_state_lineage_and_serial(self):
        state = dict(lineage=self.client, serial=3)
        approval = dict(state_lineage=self.client, state_serial=3)
        with tempfile.TemporaryDirectory() as work:
            saved = Path(work) / "plan"
            for change in ({}, {"lineage": self.provider}, {"serial": 4}, {"serial": True}):
                for stale_file in (True, False):
                    with ZipFile(saved, "w") as plan:
                        plan.writestr("tfstate", json.dumps(state | change if stale_file else state))
                    live = json.dumps(state if stale_file else state | change)
                    with patch.object(subprocess, "check_output", return_value=live):
                        if change:
                            with self.assertRaises(Refused):
                                runner["check_s1_lineage"](work, saved, approval)
                        else:
                            runner["check_s1_lineage"](work, saved, approval)

    def test_separate_oidc_backend_and_provider(self):
        config = dict(client_id=self.client, use_cli=False, use_oidc=True,
                      use_azuread_auth=True, storage_account_name="astras4state",
                      container_name="s1-tfstate", key="terraform.tfstate",
                      subscription_id="s4", tenant_id="tenant", access_key=None)
        target = dict(subscription_id="s1", tenant_id="tenant", slot="S1",
                      state_container="s1-tfstate", state_key="terraform.tfstate")
        approval = dict(state_client_id=self.client, provider_client_id=self.provider,
                        backend_account="astras4state", s4_subscription_id="s4")
        account = dict(id="s1", tenantId="tenant", state="Enabled",
                       user=dict(type="servicePrincipal", name=self.provider))
        with tempfile.TemporaryDirectory() as work, patch.dict(
                os.environ, {"STATE_CLIENT": self.client}, clear=True):
            root = Path(work)
            (root / ".terraform").mkdir()

            def check(change, identity):
                backend = dict(type="azurerm", config=config | change)
                (root / ".terraform/terraform.tfstate").write_text(json.dumps(dict(backend=backend)))
                with patch.object(subprocess, "check_output", side_effect=["default", json.dumps(identity)]):
                    runner["check_execution_scope"](root, approval, target)

            check({}, account)
            for delta in (dict(use_cli=True), dict(use_oidc=False), dict(client_id=self.provider),
                          dict(access_key="invalid"), dict(oidc_token="invalid"), dict(use_msi=True),
                          dict(subscription_id="s1"), dict(container_name="s2-tfstate")):
                with self.assertRaises(Refused):
                    check(delta, account)
            with self.assertRaises(Refused):
                check({}, account | dict(user=dict(type="servicePrincipal", name=self.client)))
            with patch.dict(os.environ, {"ARM_CLIENT_ID": self.provider}), self.assertRaises(Refused):
                check({}, account)


class ReviewedApply(unittest.TestCase):
    def setUp(self):
        self.now = datetime(2026, 11, 28, 12, tzinfo=timezone.utc)
        self.deadline = (self.now + timedelta(minutes=10)).isoformat()
        self.sha = "d" * 64
        self.target = dict(
            slot="S2",
            subscription_id="00000000-0000-4000-8000-000000000002",
            tenant_id="00000000-0000-4000-8000-000000000010",
            resource_group="astra-s2",
            state_container="s2-tfstate",
            state_key="terraform.tfstate",
        )
        scope = (
            "/subscriptions/"
            + self.target["subscription_id"]
            + "/resourceGroups/astra-s2"
        )
        self.ids = {
            role: scope
            + "/providers/Microsoft.Compute/virtualMachines/astra-s2-"
            + role
            for role in NODES
        }
        self.sizes = {"app": "Standard_B4s_v2", "judge": "Standard_B2ls_v2"}
        self.plan = dict(
            complete=True,
            resource_changes=[],
            variables={
                "target": {"value": {"location": "koreacentral"}},
                "compute": {
                    "value": dict(
                        enabled=True,
                        startup=None,
                        **{role + "_size": size for role, size in self.sizes.items()},
                    )
                },
                "operations": {
                    "value": dict(
                        approved="window", earliest_start="0700", shutdown="1800",
                        alert_email="example@example.invalid", deployment_active=False,
                    )
                },
            },
            planned_values=dict(
                outputs={
                    name: {"value": value}
                    for name, value in dict(
                        plan_target=self.target, vm_ids=self.ids
                    ).items()
                }
            ),
        )
        self.approval = dict(
            target=self.target,
            plan_sha256=self.sha,
            operation="maintenance",
            approval_ref="approved-plan",
            expires_at=self.deadline,
        )
        for role, address in NODES.items():
            name = f"astra-s2-{role}"
            nic, ip = scope + "/nic-" + role, scope + "/ip-" + role
            self.row(
                address,
                dict(
                    id=self.ids[role],
                    name=name,
                    size=self.sizes[role],
                    resource_group_name="astra-s2",
                    location="koreacentral",
                    network_interface_ids=[nic],
                ),
            )
            self.row(
                f'azurerm_network_interface.node["{role}"]',
                dict(
                    id=nic,
                    name=name + "-nic",
                    ip_configuration=[dict(public_ip_address_id=ip)],
                ),
            )
            self.row(f'azurerm_public_ip.node["{role}"]', dict(id=ip))
            self.row(SCHEDULES[role], dict(
                enabled=False, timezone="UTC", daily_recurrence_time="1800",
                tags={"owner_approval": "window"}, virtual_machine_id=self.ids[role],
                location="koreacentral",
                notification_settings=[dict(
                    enabled=False, email="example@example.invalid", time_in_minutes=30,
                )],
            ))
        disk = scope + "/providers/Microsoft.Compute/disks/astra-s2-app-data"
        self.row(DISK, dict(id=disk))
        self.row(ATTACHMENT, dict(managed_disk_id=disk, lun=0, virtual_machine_id=self.ids["app"]))

    def row(self, addr, value):
        self.plan["resource_changes"].append(
            dict(
                address=addr,
                mode="managed",
                type=addr.split(".")[0],
                change=dict(actions=["no-op"], before=value, after=deepcopy(value)),
            )
        )

    def change(self, addr, actions=None):
        row = next(
            row for row in self.plan["resource_changes"] if row["address"] == addr
        )
        if actions:
            row["change"]["actions"] = actions
            if actions == ["create"]:
                row["change"]["before"] = None
        return row["change"]

    def approve(self, mode, role=None):
        self.plan["variables"]["compute"]["value"]["startup"] = dict(
            approval_ref="bounded",
            expires_at=self.deadline,
            target_vm_ids=list(self.ids.values()),
        )
        self.approval.update(
            operation=mode,
            role=role,
            window_ref="window",
            startup_approval_ref="bounded",
        )

    def check(self):
        return verify(self.plan, self.approval, self.sha, self.now)

    def provision(self, *roles):
        for role in roles:
            self.change(NODES[role], ["create"])
            schedule = self.change(SCHEDULES[role], ["create"])
            del schedule["after"]["virtual_machine_id"]
            schedule["after_unknown"] = {"virtual_machine_id": True}
        if "app" in roles:
            self.change(ATTACHMENT, ["create"])

    def cloud(
        self, existing, schedules, *, after=False, bad_schedule=False,
        existing_power="PowerState/deallocated"
    ):
        def query(*args):
            if args[:2] == ("vm", "list"):
                return [dict(id=self.ids[r]) for r in existing]
            if args[:2] == ("vm", "get-instance-view"):
                return {"instanceView": {"statuses": [{"code": existing_power}]}}
            if args[:2] == ("resource", "list"):
                return [dict(name="shutdown-computevm-astra-s2-" + role) for role in schedules]
            role = args[-1].split("-")[-1]
            if role not in schedules:
                raise subprocess.CalledProcessError(1, "az")
            return {
                "tags": {"owner_approval": "window"},
                "properties": {
                    "status": "Enabled" if bad_schedule else "Disabled",
                    "targetResourceId": self.ids[role],
                    "taskType": "ComputeVmShutdownTask",
                    "timeZoneId": "UTC",
                    "dailyRecurrence": {"time": "1800"},
                    "notificationSettings": {
                        "status": "Disabled",
                        "timeInMinutes": 30,
                        "emailRecipient": "example@example.invalid",
                    },
                },
            }

        with patch.dict(live.__globals__, azure_json=query):
            if after:
                post(self.plan, self.target)
            else:
                live(self.plan, self.approval, self.target)

    def test_initial_create_has_no_off_history_and_uses_exact_native_schedules(self):
        self.provision("app", "judge")
        with self.assertRaises(Refused):
            self.check()
        self.approve("create")
        self.check()
        self.cloud(set(), set())
        with self.assertRaisesRegex(Refused, "existence differs"):
            self.cloud(set(), {"judge"})
        self.cloud(set(NODES), set(NODES), after=True)
        with self.assertRaisesRegex(Refused, "native automatic shutdown"):
            self.cloud(set(NODES), set(NODES), after=True, bad_schedule=True)
        with self.assertRaises(subprocess.CalledProcessError):
            self.cloud(set(NODES), {"app"}, after=True)
        with self.assertRaisesRegex(Refused, "actual absent VMs"):
            self.cloud({"judge"}, set())

    def test_production_create_and_isolation(self):
        import json
        self.provision("app", "judge")
        self.approve("create")
        self.plan, self.approval = json.loads(json.dumps(
            [self.plan, self.approval]).replace("s2", "s1").replace("S2", "S1"))
        self.approval["s4_subscription_id"] = "00000000-0000-4000-8000-000000000004"
        self.plan["variables"]["approved_subscription_ids"] = {"value": {
            "S1": self.target["subscription_id"], "S4": self.approval["s4_subscription_id"]}}
        admission = dict(address="terraform_data.compute_admission", mode="managed",
                         change=dict(actions=["update"], before=dict(input=False), after=dict(input=True)))
        self.plan["resource_changes"].append(admission)
        self.check()
        admission["change"]["after"]["input"] = False
        with self.assertRaisesRegex(Refused, "drift-free"):
            self.check()
        admission["change"]["after"]["input"] = True
        self.plan["resource_drift"] = [{}]
        with self.assertRaisesRegex(Refused, "drift-free"):
            self.check()
        self.plan["resource_drift"] = []
        self.approval["s4_subscription_id"] = self.target["subscription_id"]
        with self.assertRaisesRegex(Refused, "mapping mismatch"):
            self.check()

    def test_initial_compute_refuses_other_resources_and_bad_schedule_fields(self):
        self.provision("app", "judge")
        self.approve("create")
        operations = self.plan["variables"]["operations"]["value"]
        operations["deployment_active"] = True
        with self.assertRaisesRegex(Refused, "keep delivery inactive"):
            self.check()
        operations["deployment_active"] = False
        notification = self.change(SCHEDULES["app"])["after"]["notification_settings"][0]
        notification["time_in_minutes"] = 15
        with self.assertRaisesRegex(Refused, "UTC cutoff or notification"):
            self.check()
        notification["time_in_minutes"] = 30
        self.change(SCHEDULES["app"])["after"]["virtual_machine_id"] = self.ids["judge"]
        with self.assertRaisesRegex(Refused, "reviewed VM"):
            self.check()

    def test_failed_app_replacement_can_recreate_only_missing_app(self):
        self.provision("app")
        self.plan["resource_drift"] = [
            dict(address=addr, type=addr.split(".")[0], change=dict(actions=["delete"]))
            for addr in (NODES["app"], ATTACHMENT, SCHEDULES["app"])
        ]
        self.approve("recover", "app")
        self.check()
        self.cloud({"judge"}, {"judge"})
        with self.assertRaisesRegex(Refused, "verify existing VM deallocation"):
            self.cloud({"judge"}, {"judge"}, existing_power="PowerState/running")
        self.approval["role"] = "judge"
        with self.assertRaisesRegex(Refused, "approved operation"):
            self.check()
        self.approval["role"] = "app"
        self.change(ATTACHMENT)["after"]["managed_disk_id"] = "wrong-disk"
        with self.assertRaisesRegex(Refused, "retained App disk"):
            self.check()

    def test_failed_judge_replacement_reuses_existing_network_and_app_disk(self):
        self.provision("judge")
        self.approve("recover", "judge")
        self.check()
        self.cloud({"app"}, {"app"})
        self.change(NODES["judge"])["after"]["network_interface_ids"] = ["another-nic"]
        with self.assertRaisesRegex(Refused, "exact reviewed NIC"):
            self.check()

    def test_delete_before_create_is_one_exact_target(self):
        self.change(NODES["app"], ["delete", "create"])
        self.change(ATTACHMENT, ["delete", "create"])
        self.change(SCHEDULES["app"], ["delete", "create"])
        self.approve("replace", "app")
        self.check()
        self.cloud(set(NODES), set(NODES))
        with self.assertRaisesRegex(Refused, "app native schedule existence"):
            self.cloud(set(NODES), {"judge"})
        self.change(SCHEDULES["app"], ["create"])
        self.check()
        self.cloud(set(NODES), {"judge"})
        self.change(NODES["judge"], ["delete", "create"])
        with self.assertRaisesRegex(Refused, "one delete-before-create"):
            self.check()

    def test_maintenance_keeps_power_and_retained_resources_unchanged(self):
        self.check()
        self.change('azurerm_public_ip.node["app"]', ["delete", "create"])
        with self.assertRaisesRegex(Refused, "unapproved destructive"):
            self.check()

    def test_s2_rejects_reenabling_automatic_shutdown(self):
        change = self.change(SCHEDULES["app"], ["update"])
        change["after"]["enabled"] = True
        with self.assertRaisesRegex(Refused, "native schedule plan differs"):
            self.check()

    def consolidated_recovery(self):
        def s3(value):
            if isinstance(value, str):
                return value.replace("astra-s2", "astra-s3").replace("s2-tfstate", "s3-tfstate")
            if isinstance(value, list):
                return [s3(v) for v in value]
            if isinstance(value, dict):
                return {k: s3(v) for k, v in value.items()}
            return value
        self.plan = s3(self.plan)
        self.target = s3(self.target)
        self.target["slot"] = "S3"
        self.plan["planned_values"]["outputs"]["plan_target"]["value"] = self.target
        for address in SCHEDULES.values():
            for phase in ("before", "after"):
                schedule = self.change(address)[phase]
                schedule["enabled"] = True
                schedule["notification_settings"][0]["enabled"] = True
        self.approval["target"] = self.target
        self.ids = s3(self.ids)
        self.plan["variables"]["network"] = {"value": {"smtp_submission": True}}
        self.provision("judge")
        self.change(SCHEDULES["app"], ["create"])
        app = self.change(NODES["app"], ["update"])
        app["before"]["boot_diagnostics"] = []
        app["after"]["boot_diagnostics"] = [{"storage_account_uri": None}]
        for role in NODES:
            address = f'azurerm_network_interface.node["{role}"]'
            self.change(address)["before"]["ip_configuration"][0]["private_ip_address"] = "10.73.0.4" if role == "app" else "10.73.0.36"
            self.change(address)["after"] = deepcopy(self.change(address)["before"])
            common = dict(name="Deny-Remaining-Outbound", description=None, priority=4096,
                          access="Deny", protocol="*", direction="Outbound", source_address_prefix="*",
                          destination_address_prefix="*", source_port_range="*", destination_port_range="*")
            rules = [common]
            if role == "judge":
                rules.append(dict(name="Deny-Judge-IMDS", priority=4000, direction="Outbound", access="Deny",
                              protocol="*", source_port_range="*", destination_port_range="*",
                              source_address_prefix="*", destination_address_prefix="AzurePlatformIMDS"))
            nsg = f'azurerm_network_security_group.node["{role}"]'
            self.row(nsg, dict(name="astra-s3-" + role + "-nsg", security_rule=rules))
            change = self.change(nsg, ["update"])
            common = dict(common, description="")
            change["after"]["security_rule"] = [common] if role == "judge" else [common, dict(
                name="Egress-Gmail-Submission", priority=105, direction="Outbound", access="Allow",
                protocol="Tcp", source_port_range="*", destination_port_range="587",
                source_address_prefix="10.73.0.4", destination_address_prefix="Internet")]
        self.approve("recover", "judge")

    def test_consolidated_s3_recovery_preserves_app_and_retained_resources(self):
        self.consolidated_recovery()
        self.check()
        self.change(NODES["app"])["after"]["size"] = "Standard_B8s_v2"
        with self.assertRaisesRegex(Refused, "only initial pair creation"):
            self.check()

    def test_recovery_rejects_broader_smtp_or_additional_nsg_changes(self):
        self.consolidated_recovery()
        app = self.change('azurerm_network_security_group.node["app"]')["after"]["security_rule"][1]
        for field, value in (("source_address_prefix", "*"), ("destination_port_range", "25"),
                             ("destination_address_prefix", "*"), ("priority", 99)):
            original = app[field]
            app[field] = value
            with self.subTest(field=field), self.assertRaisesRegex(Refused, "NSG delta"):
                self.check()
            app[field] = original
        self.change('azurerm_network_security_group.node["judge"]')["after"]["security_rule"].append(deepcopy(app))
        with self.assertRaisesRegex(Refused, "NSG delta"):
            self.check()

    def test_recovery_diagnostics_cannot_select_public_storage_or_change_other_vm_fields(self):
        self.consolidated_recovery()
        self.change(NODES["app"])["after"]["boot_diagnostics"] = [{"storage_account_uri": "https://other.invalid/"}]
        with self.assertRaisesRegex(Refused, "only initial pair creation"):
            self.check()

    def test_recovery_accepts_only_empty_vm_tag_readback(self):
        self.consolidated_recovery()
        before = deepcopy(self.change(NODES["app"])["before"])
        before["tags"] = None
        after = dict(before, tags={})
        self.plan["resource_drift"] = [dict(type="azurerm_linux_virtual_machine",address=NODES["app"],
            change=dict(actions=["update"],before=before,after=after))]
        self.check()
        after["tags"] = {"unreviewed":"change"}
        with self.assertRaisesRegex(Refused,"protected drift"):
            self.check()

    def test_started_vm_accepts_only_os_disk_id_casing_readback(self):
        before = deepcopy(self.change(NODES["app"])["before"])
        disk = self.ids["app"].split("/providers/")[0] + "/providers/Microsoft.Compute/disks/app-os"
        before.update(os_managed_disk_id=disk,
                      os_disk=[dict(id=disk, name="app-os", disk_size_gb=32, caching="ReadWrite")])
        after = deepcopy(before)
        after["os_managed_disk_id"] = disk.upper()
        after["os_disk"][0]["id"] = disk.upper()
        drift = dict(type="azurerm_linux_virtual_machine", address=NODES["app"],
                     change=dict(actions=["update"], before=before, after=after))
        self.plan["resource_drift"] = [drift]
        self.check()
        for changed in ("identity", "name", "size", "caching", "empty"):
            bad = deepcopy(after)
            if changed == "identity":
                bad["os_managed_disk_id"] += "-other"
                bad["os_disk"][0]["id"] += "-other"
            if changed == "name": bad["os_disk"][0]["name"] = "another-disk"
            if changed == "size": bad["os_disk"][0]["disk_size_gb"] = 64
            if changed == "caching": bad["os_disk"][0]["caching"] = "ReadOnly"
            if changed == "empty": bad["os_managed_disk_id"] = ""
            drift["change"]["after"] = bad
            with self.subTest(changed=changed), self.assertRaisesRegex(Refused, "protected drift"):
                self.check()

    def test_nic_dns_readback_accepts_only_empty_equivalence(self):
        address = 'azurerm_network_interface.node["judge"]'
        before = deepcopy(self.change(address)["before"])
        drift = dict(type="azurerm_network_interface", address=address,
                     change=dict(actions=["update"], before=before, after=deepcopy(before)))
        self.plan["resource_drift"] = [drift]
        for old, new in ((None, ""), ("", None)):
            drift["change"]["before"]["internal_domain_name_suffix"] = old
            drift["change"]["after"]["internal_domain_name_suffix"] = new
            self.check()
        drift["change"]["after"]["internal_domain_name_suffix"] = "unreviewed.internal"
        with self.assertRaisesRegex(Refused, "protected drift"):
            self.check()

    def test_cleared_computed_dns_suffix_requires_unchanged_vm_and_no_configured_label(self):
        address = 'azurerm_network_interface.node["judge"]'
        before = deepcopy(self.change(address)["before"])
        before.update(internal_domain_name_suffix="generated.region.internal.cloudapp.net",
                      internal_dns_name_label=None, virtual_machine_id=self.ids["judge"],
                      mac_address="00-11-22-33-44-55")
        after = dict(before, internal_domain_name_suffix="")
        drift = dict(type="azurerm_network_interface", address=address,
                     change=dict(actions=["update"], before=before, after=after))
        self.plan["resource_drift"] = [drift]
        self.check()
        for changed in ("label", "binding", "suffix"):
            bad = deepcopy(after)
            if changed == "label": bad["internal_dns_name_label"] = "configured-name"
            if changed == "binding": bad["virtual_machine_id"] = self.ids["app"]
            if changed == "suffix": bad["internal_domain_name_suffix"] = "another.internal.cloudapp.net"
            drift["change"]["after"] = bad
            with self.subTest(changed=changed), self.assertRaisesRegex(Refused, "protected drift"):
                self.check()

    def test_recovery_network_exception_is_not_available_to_s2(self):
        self.consolidated_recovery()
        self.target["slot"] = "S2"
        with self.assertRaises(Refused):
            self.check()

    def test_orphan_nic_readback_binds_only_exact_judge_and_live_cleanup(self):
        self.consolidated_recovery()
        address = 'azurerm_network_interface.node["judge"]'
        nic = self.change(address)["before"]
        # Use the real ARM NIC form so the orphan ID can be derived independently.
        nic["id"] = self.ids["judge"].split("/providers/")[0] + "/providers/Microsoft.Network/networkInterfaces/astra-s3-judge-nic"
        self.change(address)["after"] = deepcopy(nic)
        self.change(NODES["judge"])["after"]["network_interface_ids"] = [nic["id"]]
        drift = dict(nic, virtual_machine_id=self.ids["judge"], mac_address="00-11-22-33-44-55")
        self.plan["resource_drift"] = [dict(type="azurerm_network_interface",address=address,
            change=dict(actions=["update"], before=dict(nic, virtual_machine_id=None, mac_address=None), after=drift))]
        self.check()
        drift["virtual_machine_id"] = self.ids["app"]
        with self.assertRaisesRegex(Refused, "protected drift"):
            self.check()
        actual = dict(id=nic["id"], virtualMachine=None,
                      ipConfigurations=[dict(privateIPAddress=nic["ip_configuration"][0]["private_ip_address"],
                                             publicIPAddress=dict(id=nic["ip_configuration"][0]["public_ip_address_id"]))])
        with patch.dict(live.__globals__, check_azure_vms=Mock(), check_azure_schedules=Mock(),
                        azure_json=Mock(return_value=actual)):
            live(self.plan, self.approval, self.target)
            actual["virtualMachine"] = {"id":self.ids["judge"]}
            with self.assertRaisesRegex(Refused, "orphan cleanup"):
                live(self.plan, self.approval, self.target)

    def test_retained_app_must_stay_deallocated_after_recovery(self):
        observe = runner["check_survivors_off"]
        self.consolidated_recovery()
        with patch.dict(observe.__globals__, azure_json=Mock(return_value={
                "instanceView":{"statuses":[{"code":"PowerState/running"}]}})):
            with self.assertRaisesRegex(Refused,"unexpectedly started"):
                observe(self.plan)

    def test_s3_grant_preserves_legacy_shutdown_margin(self):
        self.consolidated_recovery()
        self.now = self.now.replace(hour=16, minute=50)
        self.deadline = self.now.replace(hour=17, minute=10).isoformat()
        self.approval["expires_at"] = self.deadline
        self.approve("recover", "judge")
        self.check()
        self.deadline = self.now.replace(hour=17, minute=11).isoformat()
        self.approval["expires_at"] = self.deadline
        self.approve("recover", "judge")
        with self.assertRaisesRegex(Refused, "shutdown margin"):
            self.check()

    def test_scope_binding_allows_only_the_time_bound_startup_grant_refresh(self):
        self.consolidated_recovery()
        scope = runner["scope_sha256"]
        self.approval["scope_sha256"] = scope(self.plan)
        self.check()
        self.plan["variables"]["compute"]["value"]["startup"]["approval_ref"] = "fresh-bounded"
        self.approval["startup_approval_ref"] = "fresh-bounded"
        self.check()
        self.plan["variables"]["network"]["value"]["unreviewed"] = "change"
        with self.assertRaisesRegex(Refused, "scope differs"):
            self.check()

    def test_missing_vm_recovery_replaces_only_its_existing_schedule(self):
        self.change(NODES["judge"], ["create"])
        self.change(SCHEDULES["judge"], ["delete", "create"])
        self.approve("recover", "judge")
        self.check()
        self.cloud({"app"}, set(NODES))
        self.change(SCHEDULES["app"], ["delete", "create"])
        with self.assertRaisesRegex(Refused, "unexpected native schedule action"):
            self.check()

    def test_schedule_failure_with_both_vms_uses_isolated_maintenance(self):
        self.change(SCHEDULES["judge"], ["create"])
        self.change(ATTACHMENT, ["create"])
        self.check()
        self.row(runner["DELIVERY"], {})
        self.change(runner["DELIVERY"], ["create"])
        with self.assertRaisesRegex(Refused, "before granting delivery"):
            self.check()

    def test_recover_from_partial_initial_creation_without_survivor_schedule(self):
        self.provision("judge")
        self.change(SCHEDULES["app"], ["create"])
        self.change(ATTACHMENT, ["create"])
        self.approve("recover", "judge")
        self.check()
        self.cloud({"app"}, set())
        self.change(ATTACHMENT)["after"]["virtual_machine_id"] = self.ids["judge"]
        with self.assertRaisesRegex(Refused, "only attach to the reviewed App"):
            self.check()

    def test_compute_disabled_preparation_has_no_vm_or_schedule_changes(self):
        absent = {*NODES.values(), *SCHEDULES.values(), ATTACHMENT}
        self.plan["resource_changes"] = [
            row for row in self.plan["resource_changes"] if row["address"] not in absent
        ]
        self.plan["variables"]["compute"]["value"]["enabled"] = False
        self.check()

    def test_readback_accepts_managed_children_but_rejects_changed_network(self):
        vnet_address = "azurerm_virtual_network.environment"
        subnet_address = 'azurerm_subnet.network["app"]'
        subnet = dict(
            id="retained/subnet/app", name="app",
            virtual_network_name="astra-s2-vnet", resource_group_name="astra-s2",
            address_prefixes=["10.72.0.0/27"], default_outbound_access_enabled=False,
        )
        vnet = dict(name="astra-s2-vnet", resource_group_name="astra-s2")
        binding = 'azurerm_subnet_network_security_group_association.node["app"]'
        self.row(subnet_address, subnet)
        self.row(binding, dict(network_security_group_id="approved/nsg"))
        self.row(vnet_address, dict(vnet, subnet=[]))
        child_readback = dict(subnet, security_group="approved/nsg")
        self.plan["resource_drift"] = [dict(
            type="azurerm_virtual_network", address=vnet_address,
            change=dict(actions=["update"], before=dict(vnet, subnet=[]),
                        after=dict(vnet, subnet=[child_readback])),
        )]
        self.check()
        child_readback["security_group"] = "other/nsg"
        with self.assertRaisesRegex(Refused, "protected drift"):
            self.check()
        child_readback["security_group"] = "approved/nsg"
        child_readback["route_table_id"] = "unexpected/route"
        with self.assertRaisesRegex(Refused, "protected drift"):
            self.check()

    def test_retained_nic_readback_must_match_its_actual_vm(self):
        address = 'azurerm_network_interface.node["app"]'
        before = self.change(address)["before"]
        after = dict(before, virtual_machine_id=self.ids["app"], mac_address="00-11-22-33-44-55")
        self.plan["resource_drift"] = [dict(
            type="azurerm_network_interface", address=address,
            change=dict(actions=["update"], before=before, after=after),
        )]
        self.check()
        after["virtual_machine_id"] = self.ids["judge"]
        with self.assertRaisesRegex(Refused, "protected drift"):
            self.check()

    def test_s2_plan_preserves_digest_without_session_cutoff(self):
        self.provision("app", "judge")
        self.approve("create")
        self.approval["plan_sha256"] = "a" * 64
        with self.assertRaisesRegex(Refused, "does not bind"):
            self.check()
        self.approval["plan_sha256"] = self.sha
        self.plan["variables"]["operations"]["value"]["shutdown"] = "1215"
        for addr in SCHEDULES.values():
            self.change(addr)["after"]["daily_recurrence_time"] = "1215"
        self.check()

    def test_apply_checks_cloud_before_handoff_and_compensates_all_failure_paths(self):
        for failure in ("none", "partial", "schedule", "survivor", "interrupt", "timeout", "observed_off"):
            with self.subTest(failure=failure):
                proc = Mock()
                proc.wait.return_value = 1 if failure in ("partial", "observed_off") else 0
                if failure == "interrupt":
                    proc.wait.side_effect = KeyboardInterrupt
                elif failure == "timeout":
                    proc.wait.side_effect = subprocess.TimeoutExpired("terraform", 30)
                check_vms, check_native = Mock(), Mock()
                if failure == "schedule":
                    check_native.side_effect = Refused("schedule unreadable")
                check_survivors = Mock(side_effect=Refused("retained VM started") if failure == "survivor" else None)
                cleanup = Mock(return_value=Mock(returncode=0 if failure == "observed_off" else 1))
                stop = Mock()
                with (
                    patch.dict(
                        apply_compute.__globals__, check_azure_vms=check_vms,
                        check_azure_schedules=check_native, check_survivors_off=check_survivors, stop_apply=stop,
                    ),
                    patch.object(subprocess, "Popen", return_value=proc),
                    patch.object(subprocess, "run", cleanup),
                ):
                    args = (
                        ["terraform"], (["emergency"], {"AZURE_CONFIG_DIR": "/emergency"}),
                        self.plan, self.target, datetime.now(timezone.utc) + timedelta(minutes=5),
                    )
                    if failure == "none":
                        apply_compute(*args)
                        check_vms.assert_called_once()
                        check_native.assert_called_once()
                        cleanup.assert_not_called()
                    else:
                        outcome = (
                            "both VMs observed deallocated" if failure == "observed_off"
                            else "power state remains uncertain"
                        )
                        with self.assertRaisesRegex(Refused, outcome):
                            apply_compute(*args)
                        stop.assert_called_once_with(proc)
                        self.assertEqual(cleanup.call_args.kwargs["env"]["AZURE_CONFIG_DIR"], "/emergency")

    def test_interrupt_requests_graceful_terraform_stop(self):
        process = Mock(pid=123)
        process.poll.return_value = None
        with patch.object(runner["os"], "killpg") as kill:
            runner["stop_apply"](process)
        kill.assert_called_once_with(123, signal.SIGINT)
        process.wait.assert_called_once_with(timeout=60)

    def test_emergency_deallocates_visible_vm_and_watches_for_late_creation(self):
        for later in (False, True):
            with self.subTest(later=later):
                elapsed = 0
                deallocated = set()
                requested = []

                def wait(seconds):
                    nonlocal elapsed
                    elapsed += seconds

                def cli(*args):
                    if args[:2] == ("account", "show"):
                        return dict(id=self.target["subscription_id"], state="Enabled")
                    if args[-1] == self.ids["judge"]:
                        if elapsed < 15 or not later:
                            raise subprocess.CalledProcessError(1, "az")
                        if elapsed < 30:
                            return {"provisioningState": "Creating"}
                    return {"provisioningState": "Succeeded"}

                def stop(args, **_):
                    vm_id = args[args.index("--ids") + 1]
                    deallocated.add(vm_id)
                    requested.append(vm_id)

                with (
                    patch.dict(emergency.__globals__, cli=cli, observed=lambda vm: (
                        "PowerState/deallocated" if vm in deallocated else "PowerState/running"
                    )),
                    patch.object(subprocess, "run", side_effect=stop),
                ):
                    states = emergency(
                        "s2", self.target["subscription_id"], False, reconcile_creation=True,
                        clock=lambda: elapsed, wait=wait,
                    )
                self.assertEqual(requested, [self.ids["app"], self.ids["judge"]] if later else [self.ids["app"]])
                self.assertEqual(states["app"], "PowerState/deallocated")
                self.assertEqual(states["judge"], "PowerState/deallocated" if later else "unknown")


class ProductionBackend(unittest.TestCase):
    def test_embedded_state_must_match_checkout(self):
        import json
        import tempfile
        check = runner["verify_saved_backend"]
        expected = dict(type="azurerm", config=dict(container_name="s1-tfstate"))
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / ".terraform").mkdir()
            (root / ".terraform/terraform.tfstate").write_text(json.dumps(dict(backend=expected)))
            with patch.dict(check.__globals__, saved_backend=lambda _: expected):
                check(None, root, "1.13.5")
            for wrong in (dict(type="local", config=expected["config"]),
                          dict(type="azurerm", config=dict(container_name="s2-tfstate"))):
                with patch.dict(check.__globals__, saved_backend=lambda _: wrong):
                    with self.assertRaises(Refused):
                        check(None, root, "1.13.5")


if __name__ == "__main__":
    unittest.main()
