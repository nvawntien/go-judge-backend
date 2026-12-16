"""Closed S1 foundation only. No init of virgin state, applies or public access."""
import hashlib
import json
import os
from datetime import datetime, timezone, timedelta
from pathlib import Path
import subprocess
import tempfile
import uuid
from zipfile import ZipFile

from verify import assertion, backend, require, state_identity

SOURCE = "7b34242caf604fae1fab2de2b52901e75a93b452"
INPUTS = "9d5ac5a735f46cc00c5eba30a7e1dced641a59c348e85adfcc7843afa2784faa"
RECIPIENT = "5101ffcdfcc2ee8b688b0a59be2563d34955758b8a9f1d6faddec4707d57cc82"


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def state_id(record):
    return state_identity(json.dumps(record), first=False)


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


def run(*cmd, cwd=None, data=None):
    return subprocess.run(cmd, input=data, cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                          check=True, timeout=300).stdout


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


def initialize(private, root, tf, tenant, client, sub, target, reader, pair=False):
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
    expected = ["astra-s1-plan-identity"]
    if pair:
        expected.extend(["astra-s1", "astra-s1-ops"])
    require(sorted(json.loads(run("az", "group", "list", "--query", "[].name", "-o", "json"))) == sorted(expected))
    config = backend(tenant, client, sub)
    run(tf, "init", "-input=false", "-lockfile=readonly",
        *[f"-backend-config={k}={v}" for k, v in config.items()], cwd=root)
    before = json.loads(run(tf, "state", "pull", cwd=root))
    if pair:
        require(before["outputs"]["plan_target"]["value"]["subscription_id"] == target)
        require(before["outputs"]["plan_target"]["value"]["slot"] == "S1")
        require(not any(r["type"] == "azurerm_linux_virtual_machine" for r in before["resources"]))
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
    if pair:
        raw = pair_inputs(raw, tenant, sub, target)
    else:
        validate(raw, tenant, sub, target)
    root = Path("platform/infra/azure/environment").resolve()
    require(run("git", "rev-parse", "HEAD", cwd=root).decode().strip() == SOURCE)
    runner = Path(os.environ["RUNNER_TEMP"])
    tf = runner / "terraform"
    with tempfile.TemporaryDirectory(dir="/dev/shm") as temp:
        private = Path(temp)
        before = initialize(private, root, tf, tenant, client, sub, target, reader, pair)
        identity = state_id(before)
        inputs, saved, cert = private / "base.tfvars.json", private / "base.plan", private / "recipient.pem"
        inputs.write_bytes(raw)
        cert.write_bytes(pem)
        run(tf, "plan", "-input=false", "-lock-timeout=60s", f"-var-file={inputs}", f"-out={saved}", cwd=root)
        resources = (pair_inventory if pair else inventory)(json.loads(run(tf, "show", "-json", saved, cwd=root)))
        with ZipFile(saved) as archive:
            require(state_id(json.loads(archive.read("tfstate"))) == identity)
        require(json.loads(run(tf, "state", "pull", cwd=root)) == before)
        output = runner / "s1-base.cms"
        encrypt(saved, cert, output)
        print("S1 pair creates" if pair else "S1 base creates", len(resources), "plan SHA256", digest(saved.read_bytes()))
        print("Source", SOURCE, "encrypted artifact SHA256", digest(output.read_bytes()))


if __name__ == "__main__":
    try:
        main()
    except Exception:
        raise SystemExit("S1 base plan stopped. Do not apply. Check protected inputs and state.") from None
