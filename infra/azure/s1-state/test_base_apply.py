import base64
from datetime import datetime, timezone, timedelta
import json
import unittest
import uuid

import base_apply as app


class BaseApply(unittest.TestCase):
    def test_retained_pair_plan_handoff(self):
        data = "a" * 423640
        names = ["BASE_AUTHORIZATION", "BASE_REMAINDER", "PAIR_THIRD", "PAIR_FOURTH"]
        names += [f"PLAN_PART_{i:02d}" for i in range(5, 14)]
        env = dict(zip(names, (data[i:i+33000] for i in range(0, len(data), 33000)), strict=True))
        with self.assertRaises(ValueError):
            app.read_parts(env | {"PLAN_PART_09": ""})
        self.assertEqual(app.read_parts(env), data)
        self.assertEqual(env, {})
        self.assertEqual(app.read_parts({"BASE_AUTHORIZATION": "legacy"}), "legacy")

    def test_exact_binary_source_and_deadline(self):
        now = datetime.now(timezone.utc)
        sha = app.digest(b"fixture")
        grant = dict(operation="maintenance", expires_at=(now + timedelta(minutes=45)).isoformat(),
                     plan_sha256=sha)
        data = dict(source=app.SOURCE, binary=base64.b64encode(b"fixture").decode(), approval=grant)
        self.assertEqual(app.unpack(json.dumps(data), sha, now), (b"fixture", grant))
        encoded = json.dumps(data)
        start, tail = encoded[:31], encoded[31:]
        self.assertEqual(app.unpack(start + tail, sha, now), (b"fixture", grant))
        binary = b"x" * 94000
        pin = app.digest(binary)
        payload = json.dumps(data | dict(binary=base64.b64encode(binary).decode(), approval=grant | dict(plan_sha256=pin)))
        parts = [payload[i:i+33000] for i in range(0, len(payload), 33000)]
        self.assertEqual(len(parts), 4)
        self.assertEqual(app.unpack("".join(parts), pin, now)[0], binary)
        with self.assertRaises(ValueError):
            app.unpack(start, sha, now)
        for bad in (dict(source="other"), dict(binary="AAAA"), dict(approval=grant | dict(operation="create"))):
            with self.assertRaises(ValueError):
                app.unpack(json.dumps(data | bad), sha, now)
        for pin, t in [("bad", now), (sha, now + timedelta(hours=1)), (sha, now - timedelta(hours=1))]:
            with self.assertRaises(ValueError):
                app.unpack(json.dumps(data), pin, t)

    def test_attended_only(self):
        now = datetime.now(timezone.utc)
        sha = app.digest(b"fixture")
        grant = dict(operation="create", resume=True, attended="local-emergency-s1-pair",
                     startup_approval_ref="owner-private-s1-initial-pair",
                     expires_at=(now + timedelta(minutes=20)).isoformat(), plan_sha256=sha)
        data = dict(source=app.SOURCE, binary=base64.b64encode(b"fixture").decode(), approval=grant)
        self.assertEqual(app.unpack(json.dumps(data), sha, now)[1], grant)
        for bad in (dict(attended=""), dict(operation="replace"), dict(resume=False),
                    dict(startup_approval_ref="other"), dict(refresh_only=True), dict(untaint="x")):
            with self.assertRaises(ValueError):
                app.unpack(json.dumps(data | dict(approval=grant | bad)), sha, now)

    def test_scope(self):
        names = ["azurerm_resource_group.workload", "azurerm_resource_group.operations",
                 "azurerm_role_definition.emergency", "azurerm_role_assignment.emergency"]
        names.extend("example." + str(i) for i in range(24))
        changes = [dict(address=n, mode="managed", type=n.split(".")[0],
                        change=dict(actions=["create"], after={})) for n in names]
        role = str(uuid.uuid5(uuid.NAMESPACE_URL, "/subscriptions/sub/astracode/s1/emergency-deallocate"))
        changes[2]["change"]["after"]["role_definition_id"] = role
        changes[3]["change"]["after"]["principal_id"] = "stop"
        network = dict(production_https=False, smtp_submission=False, tester_ipv4=[])
        variables = dict(target=dict(value=dict(slot="S1", subscription_id="sub")),
                         network=dict(value=network), compute=dict(value=dict(enabled=False)))
        plan = dict(terraform_version="1.13.5", resource_changes=changes, complete=True, applyable=True,
                    errored=False, variables=variables, planned_values=dict(outputs=dict(plan_target=dict(value={}))))
        grant = dict(emergency_id="stop", target={})
        self.assertEqual(app.check(plan, "sub", grant), sorted(names))
        for bad in ("production_https", "smtp_submission", "tester_ipv4"):
            network[bad] = True
            with self.assertRaises(ValueError):
                app.check(plan, "sub", grant)
            network[bad] = False
        with self.assertRaises(ValueError):
            app.check(plan, "sub", grant | dict(emergency_id="other"))
        changes[2]["change"]["after"]["role_definition_id"] = "unknown"
        with self.assertRaises(ValueError):
            app.check(plan, "sub", grant)

        changes[2]["change"]["after"]["role_definition_id"] = role
        for r in changes:
            r["change"]["actions"] = ["no-op"]
        changes[-1].update(address="terraform_data.compute_admission",
                           change=dict(actions=["update"], before=dict(input=False), after=dict(input=True)))
        for name in ["azurerm_virtual_machine_data_disk_attachment.app[0]"] + [
                f'azurerm_{kind}.node["{role}"]' for role in ("app", "judge")
                for kind in ("linux_virtual_machine", "dev_test_global_vm_shutdown_schedule")]:
            changes.append(dict(address=name, mode="managed", change=dict(actions=["create"], after={})))
        variables["compute"]["value"]["enabled"] = True
        pair = grant | dict(operation="create")
        self.assertEqual(len(app.check(plan, "sub", pair)), 33)
        with self.assertRaises(ValueError):
            app.check(plan, "sub", grant)
        changes[-1]["change"]["actions"] = ["delete", "create"]
        with self.assertRaises(ValueError):
            app.check(plan, "sub", pair)

    def test_apply_does_not_upload_a_missing_plan(self):
        from pathlib import Path
        workflow = Path(__file__).resolve().parents[3] / ".github/workflows/s1-state.yml"
        lines = workflow.read_text().splitlines()
        upload, inspection = [i for i, line in enumerate(lines) if "uses: actions/upload-artifact@" in line]
        self.assertEqual(lines[upload - 1].strip(), "if: inputs.plan_pair || inputs.plan_base")

        self.assertEqual(lines[inspection - 1].strip(), "if: failure() && inputs.plan_base")
        self.assertEqual(lines[inspection + 3].strip(), "path: ${{ runner.temp }}/s1-inspection.cms")
        self.assertEqual(lines[inspection + 5].strip(), "retention-days: 1")

    def test_zone_must_be_tainted_and_match_live_resource(self):
        rid = app.retained("sub")[app.ZONE]
        instance = dict(index_key="vault", status="tainted", attributes=dict(id=rid))
        state = dict(resources=[dict(mode="managed", name="service", type="azurerm_private_dns_zone",
                                     instances=[instance])])
        live = dict(id=rid, provisioningState="Succeeded", location="global",
                    numberOfRecordSets=1, numberOfVirtualNetworkLinks=0)
        app.check_zone(state, "sub", live)
        for delta in [dict(id="other"), dict(numberOfRecordSets=2), dict(numberOfVirtualNetworkLinks=1),
                      dict(provisioningState="Failed")]:
            with self.assertRaises(ValueError):
                app.check_zone(state, "sub", live | delta)
        del instance["status"]
        with self.assertRaises(ValueError):
            app.check_zone(state, "sub", live)

    def test_refresh_rejects_writes_and_resource_loss(self):
        target = dict(slot="S1")
        plan = dict(terraform_version="1.13.5", complete=True, errored=False,
                    planned_values=dict(outputs=dict(plan_target=dict(value=target))))
        app.verify_refresh(plan, target)
        with self.assertRaises(ValueError):
            app.verify_refresh(plan | dict(resource_changes=[dict(change=dict(actions=["create"]))]), target)
        with self.assertRaises(ValueError):
            app.verify_refresh(plan | dict(resource_drift=[dict(mode="managed", change=dict(actions=["delete"]))]), target)

    def test_refresh_arm_id_casing_only(self):
        target = dict(subscription_id="s1")
        before = "/subscriptions/s1/resourceGroups/astra-s1"
        change = dict(actions=["update"], before=dict(id=before), after=dict(id=before.lower()))
        plan = dict(terraform_version="1.13.5", complete=True, errored=False,
                    planned_values=dict(outputs=dict(plan_target=dict(value=target))),
                    resource_drift=[dict(mode="managed", change=change)])
        app.verify_refresh(plan, target)
        for wrong in (before + "-ops", before.replace("/s1/", "/s2/")):
            change["after"]["id"] = wrong
            with self.assertRaises(ValueError):
                app.verify_refresh(plan, target)

    def test_redacted_terraform_failure(self):
        import contextlib
        import io
        import subprocess
        output = io.StringIO()
        failure = subprocess.CompletedProcess(["tool", "private-argument"], 1,
            b'azurerm_private_dns_zone.service["hidden"]: Creating...',
            b'AuthorizationFailed: polling status code 403 PrivateDnsOperationStatuses/read private-body')
        with contextlib.redirect_stdout(output), self.assertRaises(subprocess.CalledProcessError):
            app.checked(failure)
        for token in ("403", "AuthorizationFailed", "PrivateDnsOperationStatuses", "azurerm_private_dns_zone.service"):
            self.assertIn(token, output.getvalue())
        for token in ("private-body", "hidden", "private-argument"):
            self.assertNotIn(token, output.getvalue())
