"""Closed S1 foundation only. No init of virgin state, applies or public access."""
import hashlib
import ipaddress
import json
import os
import re
import runpy
from datetime import datetime, timezone, timedelta
from pathlib import Path
import subprocess
import tempfile
import uuid
from zipfile import ZipFile

from verify import assertion, backend, require, state_identity

SOURCE = "aef4c9bf28381777f7c4e7dae0445cdc6121fd0a"
INPUTS = "9d5ac5a735f46cc00c5eba30a7e1dced641a59c348e85adfcc7843afa2784faa"
RECIPIENT = "5101ffcdfcc2ee8b688b0a59be2563d34955758b8a9f1d6faddec4707d57cc82"


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def state_id(record):
    return state_identity(json.dumps(record), first=False)


def canonical_state(state):
    # Terraform emits check results and dependency sets in map iteration order.
    # Keep every value and the order of all attribute lists.
    def ordered(rows):
        return sorted(rows, key=lambda row: json.dumps(row, sort_keys=True))

    result = json.loads(json.dumps(state))
    for check in result.get("check_results") or []:
        if isinstance(check.get("objects"), list):
            check["objects"] = ordered(check["objects"])
    if isinstance(result.get("check_results"), list):
        result["check_results"] = ordered(result["check_results"])
    for resource in result["resources"]:
        for instance in resource["instances"]:
            if isinstance(instance.get("dependencies"), list):
                instance["dependencies"].sort()
        resource["instances"] = ordered(resource["instances"])
    result["resources"] = ordered(result["resources"])
    return result


def validate(raw, tenant, sub, target):
    require(digest(raw) == INPUTS)
    data = json.loads(raw)
    ids = data["approved_subscription_ids"]
    require(ids["S1"] == target and ids["S4"] == sub and target != sub)
    require(data["target"] == dict(slot="S1", tenant_id=tenant, subscription_id=target,
            state_container="s1-tfstate", location="koreacentral", storage_prefix="astras1"))
    require(data["compute"] == {"enabled": False} and not data["runtime_secret_names"])
    require(data["network"] == dict(production_https=False, smtp_submission=False,
            tester_ipv4=[], vnet_cidr="10.71.0.0/24"))
    require(data["operations"]["deployment_active"] is False and data["budget"]["amount"] == 15)


LINK = 'azurerm_private_dns_zone_virtual_network_link.service["vault"]'
ENDPOINT = 'azurerm_private_endpoint.service["vault"]'
ZONE = 'azurerm_private_dns_zone.service["vault"]'
VAULT = "azurerm_key_vault.runtime"


def retained(target):
    scope = f"/subscriptions/{target}/resourceGroups/astra-s1-ops/providers"
    return {ZONE: scope + "/Microsoft.Network/privateDnsZones/privatelink.vaultcore.azure.net",
            VAULT: scope + "/Microsoft.KeyVault/vaults/astras1-vault"}


def verify_refresh(plan, target):
    require(plan["terraform_version"] == "1.13.5" and plan["complete"] and not plan["errored"])
    require(not plan.get("resource_changes") and not plan.get("deferred_changes"))
    require(plan["planned_values"]["outputs"]["plan_target"]["value"] == target)
    for row in plan.get("resource_drift", []):
        change = row["change"]
        require(row["mode"] == "managed" and change["actions"] == ["update"])
        old, new = change["before"]["id"], change["after"]["id"]
        if old != new:
            prefix = "/subscriptions/" + target["subscription_id"].lower() + "/"
            require(old.lower().startswith(prefix) and old.lower() == new.lower())
    require(all(c["actions"] == ["no-op"] for c in plan.get("output_changes", {}).values()))


def resume_inventory(plan, target):
    require(not plan.get("resource_drift") and plan["complete"] and not plan["errored"])
    rows = [r for r in plan["resource_changes"] if r["mode"] == "managed"]
    require(len(rows) == 28)
    for row in rows:
        addr, change = row["address"], row["change"]
        if change.get("importing"):
            require(addr in retained(target) and change["importing"]["id"] == retained(target)[addr])
        require(change["actions"] == ["no-op"] or
                (addr in (LINK, ENDPOINT) and change["actions"] == ["create"]))
    return sorted(r["address"] for r in rows)


def inventory(plan):
    require(plan["terraform_version"] == "1.13.5" and not plan.get("resource_drift"))
    created = []
    for item in plan["resource_changes"]:
        if item["mode"] == "data":
            continue
        require(item["mode"] == "managed" and item["change"]["actions"] == ["create"])
        require("virtual_machine" not in item["type"] and "federated_identity" not in item["type"])
        created.append(item["address"])
    require("azurerm_resource_group.workload" in created and "azurerm_resource_group.operations" in created)
    return sorted(created)


def checked(result):
    if result.returncode:
        # Never print raw Terraform output, Azure IDs, request bodies or command arguments.
        text = re.sub(r"\x1b\[[0-9;]*m", "", (result.stdout + b"\n" + result.stderr).decode(errors="replace"))
        print("Protected command failed, exit", result.returncode, flush=True)
        for label in ("AuthorizationFailed", "LinkedAuthorizationFailed", "RequestDisallowedByPolicy",
                      "ResourceNotFound", "InvalidResourceReference", "Conflict", "already exists",
                      "timeout", "Error acquiring", "context deadline exceeded", "Plan is stale",
                      "Saved plan is stale", "InsufficientQuota", "SkuNotAvailable", "OperationNotAllowed",
                      "MissingSubscriptionRegistration", "Provider produced inconsistent result",
                      "polling", "PrivateDnsOperationStatuses", "PrivateDnsOperationResults"):
            if label.lower() in text.lower():
                print("Operation diagnostic", label, flush=True)
        for status in sorted(set(re.findall(r"(?i)(?:status(?: code)?[=: ]+|HTTP/1.1 )([45][0-9]{2})\b", text))):
            print("HTTP status", status, flush=True)
        for resource in sorted(set(re.findall(
                r"(?:with |^)(azurerm_[a-z_]+\.[a-z_]+)(?=[:\[, ])", text, re.MULTILINE))):
            print("Terraform resource", resource, flush=True)
        raise subprocess.CalledProcessError(result.returncode, "protected operation")
    return result.stdout


def run(*cmd, cwd=None, data=None):
    return checked(subprocess.run(cmd, input=data, cwd=cwd, capture_output=True, timeout=300))


def encrypt(saved, recipient, output):
    run("openssl", "cms", "-encrypt", "-binary", "-aes-256-gcm", "-outform", "DER",
        "-in", saved, "-out", output, "-recip", recipient, "-keyopt", "rsa_padding_mode:oaep",
        "-keyopt", "rsa_oaep_md:sha256")


PAIR = "f43e2429e899cead4d126eb207b5d3b057bcec238dea6484d9bf55c5c58364e2"


def pair_inputs(raw, tenant, sub, target):
    require(digest(raw) == PAIR)
    data = json.loads(raw)
    require(data["target"]["tenant_id"] == tenant and data["target"]["subscription_id"] == target)
    ids = data["approved_subscription_ids"]
    require(ids["S1"] == target and ids["S4"] == sub and target != sub)
    require(data["target"]["slot"] == "S1" and not data["network"]["production_https"])
    require(data["compute"]["enabled"] and "startup" not in data["compute"])
    # terraform show preserves raw inputs and omits the optional HCL default.
    require(data["operations"].setdefault("shutdown", "2359") == "2359")
    expiry = datetime.now(timezone.utc) + timedelta(minutes=29)
    data["compute"]["startup"] = dict(
        approval_ref="owner-private-s1-initial-pair",
        expires_at=expiry.strftime("%Y-%m-%dT%H:%M:%SZ"),
        target_vm_ids=[f"/subscriptions/{target}/resourceGroups/astra-s1/providers/Microsoft.Compute/virtualMachines/astra-s1-{n}"
                       for n in ("app", "judge")])
    return json.dumps(data).encode()


def pair_inventory(plan):
    require(plan["terraform_version"] == "1.13.5" and plan["complete"] and plan["applyable"]
            and not plan.get("resource_drift") and not plan["errored"])
    created = {'azurerm_virtual_machine_data_disk_attachment.app[0]'}
    for node in ("app", "judge"):
        created.add(f'azurerm_linux_virtual_machine.node["{node}"]')
        created.add(f'azurerm_dev_test_global_vm_shutdown_schedule.node["{node}"]')
    changed = {}
    for item in plan["resource_changes"]:
        if item["mode"] != "managed" or item["change"]["actions"] == ["no-op"]:
            continue
        changed[item["address"]] = item["change"]["actions"]
        if item["address"] == "terraform_data.compute_admission":
            require(item["change"]["before"]["input"] is False and item["change"]["after"]["input"] is True)
    require(changed == ({k: ["create"] for k in created} | {"terraform_data.compute_admission": ["update"]}))
    return sorted(created)


# Exact verified pair inputs after removal of the expired one-time startup grant.
RUNNING = "8cefb9d2c7dc2dbc916341ef4946ecb220975df480df3d341826efe2bc012c20"


def smtp_inputs(values, tenant, sub, target):
    data = dict(values)
    host = data.pop("s1_auth_smtp_ipv4")
    ip = ipaddress.IPv4Address(host)
    require(str(ip) == host and ip.is_global and not ip.is_multicast and host != "168.63.129.16")
    require(digest(json.dumps(data, sort_keys=True, separators=(",", ":")).encode()) == RUNNING)
    require(data["target"]["tenant_id"] == tenant and data["target"]["subscription_id"] == target)
    ids = data["approved_subscription_ids"]
    require(ids["S4"] == sub and ids["S1"] == target and sub != target)
    return host


def retained_target(before, target, tenant, pair, mail=False):
    # Terraform may persist managed instances before evaluating root outputs.
    expected = dict(slot="S1", subscription_id=target, tenant_id=tenant, location="koreacentral",
                    storage_prefix="astras1", state_container="s1-tfstate")
    rows = before["resources"]
    anchor, = [r for r in rows if r.get("mode") == "managed" and not r.get("module")
               and r["type"] == "terraform_data" and r["name"] == "target"]
    instance, = anchor["instances"]
    require(not instance.get("status") and not instance.get("deposed"))
    for key in ("input", "output"):
        require(instance["attributes"][key]["value"] == expected)
    if pair or mail or "plan_target" in before["outputs"]:
        require(before["outputs"]["plan_target"]["value"] == dict(
            slot="S1", subscription_id=target, tenant_id=tenant, resource_group="astra-s1",
            state_container="s1-tfstate", state_key="terraform.tfstate"))
    vms = [i for r in rows if r["type"] == "azurerm_linux_virtual_machine" for i in r["instances"]]
    if mail:
        require(not pair and len(vms) == 2 and all(not i.get("status") and not i.get("deposed") for i in vms))
        require({i["attributes"]["name"] for i in vms} == {"astra-s1-app", "astra-s1-judge"})
    else:
        require(not vms)


def initialize(private, root, tf, tenant, client, sub, target, reader, pair=False, mail=False):
    os.environ.update(AZURE_CONFIG_DIR=str(private / "az"), AZURE_CORE_COLLECT_TELEMETRY="false",
                      AZURE_LOGGING_ENABLE_LOG_FILE="false")
    # Pass the assertion through stdin, never as a process argument.
    run("/opt/az/bin/python3", "-IB", "-c", """
import sys, json
from azure.cli.core import get_default_cli
reader, tenant, jwt = json.load(sys.stdin)
sys.exit(get_default_cli().invoke(["login", "--service-principal", "--username", reader,
    "--tenant", tenant, "--federated-token", jwt, "--output", "none"]))
""", data=json.dumps([reader, tenant, assertion()]).encode())
    run("az", "account", "set", "--subscription", target)
    account = json.loads(run("az", "account", "show", "-o", "json"))
    require(account["id"] == target and account["tenantId"] == tenant and account["state"] == "Enabled"
            and account["user"]["type"] == "servicePrincipal" and account["user"]["name"].lower() == reader)
    groups = set(json.loads(run("az", "group", "list", "--query", "[].name", "-o", "json")))
    expected = {"astra-s1-plan-identity"}
    if pair or mail or "astra-s1" in groups:
        expected.update(["astra-s1", "astra-s1-ops"])
    print("Checking S1 group inventory", len(groups), flush=True)
    require(groups - {"NetworkWatcherRG"} == expected)
    config = backend(tenant, client, sub)
    run(tf, "init", "-input=false", "-lockfile=readonly",
        *[f"-backend-config={k}={v}" for k, v in config.items()], cwd=root)
    print("Pulling S1 state", flush=True)
    before = json.loads(run(tf, "state", "pull", cwd=root))
    if pair or mail or "astra-s1" in groups:
        print("Checking S1 anchor, root output present", "plan_target" in before["outputs"], flush=True)
        retained_target(before, target, tenant, pair, mail)
    else:
        require(not before["resources"] and not before["outputs"])
    return before


def main():
    os.umask(0o077)
    raw = os.environ.pop("BASE_INPUTS").encode()
    pem = os.environ.pop("PLAN_RECIPIENT").encode()
    require(digest(pem) == RECIPIENT)
    require(not any(key.startswith(("TF_", "ARM_", "AZURE_CONFIG_DIR")) for key in os.environ))
    client, tenant, sub, target, reader = [str(uuid.UUID(os.environ[key])) for key in
        ("STATE_CLIENT", "STATE_TENANT", "STATE_SUBSCRIPTION", "TARGET_SUBSCRIPTION", "READER_CLIENT")]
    require(client != reader)
    require(os.environ["PLAN_PAIR"] in ("true", "false"))
    pair = os.environ["PLAN_PAIR"] == "true"
    mail = "s1_auth_smtp_ipv4" in json.loads(raw)
    if mail:
        require(not pair)
        host = smtp_inputs(json.loads(raw), tenant, sub, target)
    elif pair:
        raw = pair_inputs(raw, tenant, sub, target)
    else:
        validate(raw, tenant, sub, target)
    root = Path("platform/infra/azure/environment").resolve()
    require(run("git", "rev-parse", "HEAD", cwd=root).decode().strip() == SOURCE)
    runner = Path(os.environ["RUNNER_TEMP"])
    tf = runner / "terraform"
    with tempfile.TemporaryDirectory(dir="/dev/shm") as temp:
        private = Path(temp)
        before = initialize(private, root, tf, tenant, client, sub, target, reader, pair, mail)
        identity = state_id(before)
        inputs, saved, cert = private / "base.tfvars.json", private / "base.plan", private / "recipient.pem"
        inputs.write_bytes(raw)
        cert.write_bytes(pem)
        resume = bool(before["resources"]) and not pair and not mail
        if resume:
            current = set(run(tf, "state", "list", cwd=root).decode().splitlines())
            print("Retained state entries", len(current), flush=True)
            for addr, resource in retained(target).items():
                if addr not in current:
                    print("Planning existing resource import", addr, flush=True)
                    with (root / "retained.tf").open("a") as output:
                        output.write(f'import {{\n  to = {addr}\n  id = "{resource}"\n}}\n')
        options = ["-input=false", "-lock-timeout=60s", f"-var-file={inputs}", f"-out={saved}"]
        run(tf, "plan", *options, cwd=root)
        plan = json.loads(run(tf, "show", "-json", saved, cwd=root))
        if mail:
            try:
                runpy.run_path(str(root / "reviewed-apply.py"))["smtp_inventory"](plan, host)
            except (ValueError, KeyError, TypeError):
                # Keep rejected plans non-executable. Only the pinned operator
                # can inspect the encrypted Terraform JSON on a failed run.
                inspection = private / "inspection.json"
                inspection.write_text(json.dumps(plan))
                encrypt(inspection, cert, runner / "s1-inspection.cms")
                print("SMTP inventory rejected. No apply binary exported.", flush=True)
                raise
            resources = []
            print("Verified one App NSG SMTP addition")
        elif resume:
            zone, = [r for r in plan["resource_changes"] if r["address"] == ZONE]
            replacement = zone["change"]["actions"] == ["delete", "create"]
            if replacement:
                require(zone.get("action_reason") == "replace_because_tainted")
                require(zone["change"]["before"]["id"].lower() == retained(target)[ZONE].lower())
                print("Confirmed tainted S1 private DNS zone", flush=True)
            if replacement or plan.get("resource_drift"):
                # Never hand off a replacement. Send the native refresh-only
                # binary for exact review with the same encrypted transport.
                run(tf, "plan", "-refresh-only", *options, cwd=root)
                plan = json.loads(run(tf, "show", "-json", saved, cwd=root))
                print("Refresh only, drift count", len(plan.get("resource_drift", [])), flush=True)
                # An inspection artifact cannot authorize writes. Keep the
                # independent verify_refresh check mandatory on apply.
                require(not plan.get("resource_changes") and not plan.get("deferred_changes"))
                try:
                    verify_refresh(plan, before["outputs"]["plan_target"]["value"])
                except (ValueError, KeyError, TypeError):
                    print("Inspection only. Metadata apply refused.", flush=True)
                resources = []
            else:
                resume_inventory(plan, target)
                resources = [r for r in plan["resource_changes"] if r["change"]["actions"] == ["create"]]
        else:
            resources = (pair_inventory if pair else inventory)(plan)
        with ZipFile(saved) as archive:
            require(state_id(json.loads(archive.read("tfstate"))) == identity)
        after = json.loads(run(tf, "state", "pull", cwd=root))
        require(state_id(after) == identity)
        if after != before:
            print("Checking unordered state metadata", flush=True)
            require(canonical_state(after) == canonical_state(before))
        output = runner / "s1-base.cms"
        encrypt(saved, cert, output)
        print("S1 pair creates" if pair else "S1 base creates", len(resources), "plan SHA256", digest(saved.read_bytes()))
        print("Source", SOURCE, "encrypted artifact SHA256", digest(output.read_bytes()))


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:
        trace = exc.__traceback__
        locations = []
        while trace:
            if trace.tb_frame.f_code.co_filename == __file__:
                locations.append(trace.tb_lineno)
            trace = trace.tb_next
        print("S1 plan failure", type(exc).__name__, "source lines", locations, flush=True)
        raise SystemExit("S1 base plan stopped. Do not apply. Check protected inputs and state.") from None
