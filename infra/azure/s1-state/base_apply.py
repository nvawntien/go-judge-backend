"""One reviewed S1 foundation. No VM, activation or automatic retry."""
import base64
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import subprocess
import tempfile
import uuid

from base_plan import ZONE, retained, verify_refresh, checked, resume_inventory, SOURCE, digest, initialize, inventory, require, run, state_id


def unpack(raw, expected, now):
    data = json.loads(raw)
    plan = base64.b64decode(data["binary"], validate=True)
    approval = data["approval"]
    require(digest(plan) == expected == approval["plan_sha256"])
    require(data["source"] == SOURCE and approval["operation"] == "maintenance")
    require(0 < (datetime.fromisoformat(approval["expires_at"]) - now).total_seconds() <= 3600)
    return plan, approval


def check(plan, target, approval):
    addresses = resume_inventory(plan, target) if approval.get("resume") else inventory(plan)
    require(len(addresses) == 28 and plan["complete"] and plan["applyable"] and not plan["errored"])
    require(plan["variables"]["target"]["value"]["slot"] == "S1")
    require(plan["variables"]["target"]["value"]["subscription_id"] == target)
    network = plan["variables"]["network"]["value"]
    require(not network["production_https"] and not network["smtp_submission"] and not network["tester_ipv4"])
    require(not plan["variables"]["compute"]["value"]["enabled"])
    require(plan["planned_values"]["outputs"]["plan_target"]["value"] == approval["target"])
    changes = {r["address"]: r["change"]["after"] for r in plan["resource_changes"]}
    role = str(uuid.uuid5(uuid.NAMESPACE_URL, f"/subscriptions/{target}/astracode/s1/emergency-deallocate"))
    require(changes["azurerm_role_definition.emergency"]["role_definition_id"] == role)
    require(changes["azurerm_role_assignment.emergency"]["principal_id"] == approval["emergency_id"])
    return addresses


def check_zone(state, target, live):
    zone, = [item for item in state["resources"] if item["type"] == "azurerm_private_dns_zone"
             and item["name"] == "service" and not item.get("module") and item["mode"] == "managed"]
    instance, = zone["instances"]
    require(instance["index_key"] == "vault" and instance.get("status") == "tainted" and not instance.get("deposed"))
    require(live["provisioningState"] == "Succeeded" and live["location"].lower() == "global")
    require(live["numberOfVirtualNetworkLinks"] == 0 and live["numberOfRecordSets"] == 1)
    require(not live.get("tags"))
    require(instance["attributes"]["id"].lower() == live["id"].lower() == retained(target)[ZONE].lower())


def refresh(tf, root, saved, receipt, approval, before, target, runner):
    # The reviewed apply guard forbids infrastructure changes with drift.
    # This branch only accepts a separately inspected metadata-only plan.
    show = json.loads(run(tf, "show", "-json", saved, cwd=root))
    verify_refresh(show, before["outputs"]["plan_target"]["value"])
    run(runner / "guard/bin/python", "-IB", "-c", """
import json, pathlib, runpy, sys
root = pathlib.Path.cwd()
guard = runpy.run_path(str(root / "reviewed-apply.py"))
saved = pathlib.Path(sys.argv[1])
approval = json.loads(pathlib.Path(sys.argv[2]).read_text())
guard["verify_saved_backend"](saved, root, "1.13.5")
guard["check_execution_scope"](root, approval, approval["target"])
guard["check_s1_lineage"](root, saved, approval)
""", saved, receipt, cwd=root)
    if show["applyable"]:
        run(tf, "apply", "-input=false", "-lock-timeout=60s", saved, cwd=root)
    current = json.loads(run(tf, "state", "pull", cwd=root))
    require(current["lineage"] == before["lineage"] and current["serial"] >= before["serial"])
    if approval.get("untaint") == ZONE:
        live = json.loads(run("az", "network", "private-dns", "zone", "show", "-g", "astra-s1-ops",
                              "-n", "privatelink.vaultcore.azure.net", "-o", "json"))
        check_zone(current, target, live)
        require(datetime.now(timezone.utc) < datetime.fromisoformat(approval["expires_at"]))
        run(tf, "untaint", "-lock-timeout=60s", ZONE, cwd=root)
        after = json.loads(run(tf, "state", "pull", cwd=root))
        require(after["lineage"] == current["lineage"] and after["serial"] > current["serial"])
    print("S1 state reconciled without Azure resource writes")


def main():
    os.umask(0o077)
    raw = os.environ.pop("BASE_AUTHORIZATION") + os.environ.pop("BASE_REMAINDER", "")
    plan, approval = unpack(raw, os.environ.pop("BASE_DIGEST"),
                            datetime.now(timezone.utc))
    require(not any(key.startswith(("TF_", "ARM_", "AZURE_CONFIG_DIR")) for key in os.environ))
    client, tenant, sub, target, reader = [str(uuid.UUID(os.environ[key])) for key in
        ("STATE_CLIENT", "STATE_TENANT", "STATE_SUBSCRIPTION", "TARGET_SUBSCRIPTION", "READER_CLIENT")]
    provider = str(uuid.UUID(approval["provider_client_id"]))
    require(client != reader and sub != target)
    metadata = approval.get("refresh_only") is True
    require(provider == reader if metadata else provider not in (reader, client))
    require(approval["state_client_id"] == client and approval["s4_subscription_id"] == sub)
    require(approval["backend_account"] == "astras4state")
    root = Path("platform/infra/azure/environment").resolve()
    require(run("git", "rev-parse", "HEAD", cwd=root).decode().strip() == SOURCE)
    runner = Path(os.environ["RUNNER_TEMP"])
    tf = runner / "terraform"
    os.environ["PATH"] = str(runner) + os.pathsep + os.environ["PATH"]
    with tempfile.TemporaryDirectory(dir="/dev/shm") as temp:
        private = Path(temp)
        before = initialize(private, root, tf, tenant, client, sub, target, provider)
        require(state_id(before) == (approval["state_lineage"], approval["state_serial"]))
        saved, receipt = private / "base.plan", private / "authorization.json"
        saved.write_bytes(plan)
        receipt.write_text(json.dumps(approval))
        require(bool(before["resources"]) == bool(approval.get("resume")))
        if metadata:
            require(approval["target"] == before["outputs"]["plan_target"]["value"])
            return refresh(tf, root, saved, receipt, approval, before, target, runner)
        expected = check(json.loads(run(tf, "show", "-json", saved, cwd=root)), target, approval)
        command = [runner / "guard/bin/python", "-IB", root / "reviewed-apply.py", saved, receipt]
        print("Verifying live lineage, backend and provider", flush=True)
        run(*command, "--check", cwd=root)
        print("Starting reviewed S1 base apply", flush=True)
        checked(subprocess.run(command, cwd=root, capture_output=True))
        after = json.loads(run(tf, "state", "pull", cwd=root))
        require(after["lineage"] == before["lineage"] and after["serial"] > before["serial"])
        require(sorted(run(tf, "state", "list", cwd=root).decode().splitlines()) ==
                sorted(expected + ["data.azurerm_client_config.current"]))
        print("S1 foundation recorded with stable lineage and exact inventory")


if __name__ == "__main__":
    try:
        main()
    except Exception:
        raise SystemExit("S1 foundation stopped. Reconcile state and Azure before any further operation.") from None
