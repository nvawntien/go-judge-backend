"""Execute a reviewed S1/S2/S3 saved plan from the protected operator context."""

import argparse
from datetime import datetime, timedelta, timezone
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import re
import signal
import subprocess
import sys
import tempfile


NODES = {
    role: f'azurerm_linux_virtual_machine.node["{role}"]' for role in ("app", "judge")
}
ATTACHMENT = "azurerm_virtual_machine_data_disk_attachment.app[0]"
DISK = "azurerm_managed_disk.app"
SCHEDULES = {
    role: f'azurerm_dev_test_global_vm_shutdown_schedule.node["{role}"]'
    for role in NODES
}
DELIVERY = "azurerm_role_assignment.delivery[0]"
KEEP_NETWORK = {
    "azurerm_network_interface",
    "azurerm_public_ip",
    "azurerm_nat_gateway",
    "azurerm_virtual_network",
    "azurerm_subnet",
}
EMPTY_READBACK = {
    "azurerm_linux_virtual_machine": {"tags"},
    "azurerm_managed_disk": {"tags"},
    "azurerm_network_interface": {"dns_servers", "tags"},
    "azurerm_public_ip": {"ip_tags", "tags", "zones"},
    "azurerm_subnet": {"service_endpoint_policy_ids", "service_endpoints"},
    "azurerm_virtual_network": {"tags"},
}


class Refused(ValueError):
    pass


def require(condition, message):
    if not condition:
        raise Refused(message)


def expires_at(value):
    deadline = datetime.fromisoformat(value)
    require(deadline.tzinfo is not None, "approval deadline requires a timezone")
    return deadline


def schedule_inputs(plan):
    return plan["variables"]["operations"]["value"]


def planned_schedules(plan):
    return {
        role: row["change"]
        for role, address in SCHEDULES.items()
        for row in plan["resource_changes"]
        if row["address"] == address and row["mode"] == "managed"
    }


def check_schedule_plan(plan, schedules, changing_vms, *, recovering):
    ids = plan["planned_values"]["outputs"]["vm_ids"]["value"]
    scheduled = plan["planned_values"]["outputs"]["plan_target"]["value"]["slot"] == "S3"
    settings = schedule_inputs(plan)
    region = plan["variables"]["target"]["value"]["location"]
    require(
        schedules.keys() == NODES.keys(),
        "the exact pair of native schedules is required",
    )
    for role, change in schedules.items():
        actions = change["actions"]
        before, after = change["before"], change["after"]
        notifications = after["notification_settings"]
        replacement = actions == ["delete", "create"]
        allowed = [["no-op"]]
        if role in changing_vms:
            allowed = [["create"], ["delete", "create"]]
        elif recovering:
            allowed.append(["create"])
        elif not changing_vms:
            allowed.extend((["create"], ["update"]))
        require(
            actions in allowed
            and (before is None) == (actions == ["create"])
            and (
                before is None
                or before["virtual_machine_id"].lower() == ids[role].lower()
            ),
            "unexpected native schedule action or previous target",
        )
        require(
            after["enabled"] is scheduled
            and after["timezone"] == "UTC"
            and after["daily_recurrence_time"] == settings["shutdown"]
            and after["tags"]["owner_approval"] == settings["approved"]
            and len(notifications) == 1
            and not notifications[0].get("webhook_url")
            and notifications[0]["enabled"] is scheduled
            and notifications[0]["time_in_minutes"] == 30
            and notifications[0]["email"] == settings["alert_email"]
            and (
                (after.get("virtual_machine_id") or "").lower() == ids[role].lower()
                or (
                    role in changing_vms
                    and after.get("virtual_machine_id") is None
                    and change.get("after_unknown", {}).get("virtual_machine_id") is True
                )
            )
            and after["location"] == region
            and (not replacement or before["location"] == region),
            "native schedule plan differs from the reviewed VM, UTC cutoff or notification",
        )


def check_subnet_readback(vnet, refreshed, rows):
    # Azure also lists the separately managed subnets inside the VNet readback.
    # Match every child and its association to the reviewed, retained resources.
    children = {}
    for address, row in rows.items():
        change = row["change"]
        child = change.get("before") or {}
        if row["type"] != "azurerm_subnet" or (
            child.get("virtual_network_name"), child.get("resource_group_name")
        ) != (vnet["name"], vnet["resource_group_name"]):
            continue
        if change["actions"] != ["no-op"]:
            return False
        association = rows.get(
            address.replace("azurerm_subnet.network", "azurerm_subnet_network_security_group_association.node")
        )
        binding = (association["change"].get("before") or {}) if association else {}
        children[child["id"].lower()] = (child, binding.get("network_security_group_id", ""))
    if len(refreshed) != len(children) or {s["id"].lower() for s in refreshed} != children.keys():
        return False
    for subnet in refreshed:
        child, nsg = children[subnet["id"].lower()]
        if (
            (subnet.get("security_group") or "").lower() != nsg.lower()
            or subnet.get("route_table_id")
            or any(
                (subnet.get(key) or []) != (child.get(key) or [])
                for key in ("delegation", "service_endpoint_policy_ids", "service_endpoints")
            )
            or any(
                subnet.get(key) != child.get(key)
                for key in (
                    "name", "address_prefixes", "default_outbound_access_enabled",
                    "private_endpoint_network_policies", "private_link_service_network_policies_enabled",
                )
            )
        ):
            return False
    return True


def retained_readback_only(row, rows):
    change = row["change"]
    planned = rows.get(row["address"])
    kind = row["type"]
    if (
        kind not in EMPTY_READBACK
        or change["actions"] != ["update"]
        or not planned
        or (planned["change"]["actions"] != ["no-op"]
            and not (kind == "azurerm_linux_virtual_machine" and diagnostics_only(planned["change"])))
    ):
        return False
    before, after = change["before"], change["after"]
    for key in before.keys() | after.keys():
        old, new = before.get(key), after.get(key)
        if old == new or (key in EMPTY_READBACK[kind] and old is None and new in ({}, [])):
            continue
        if kind == "azurerm_linux_virtual_machine":
            if key == "os_managed_disk_id" and same_disk_id(old, new):
                continue
            if (key == "os_disk" and isinstance(old, list) and isinstance(new, list)
                    and len(old) == len(new) == 1
                    and same_disk_id(old[0].get("id"), new[0].get("id"))
                    and {k: v for k, v in old[0].items() if k != "id"}
                    == {k: v for k, v in new[0].items() if k != "id"}):
                continue
        if (kind == "azurerm_network_interface" and key == "internal_domain_name_suffix"
                and old in (None, "") and new in (None, "")):
            continue
        if (kind == "azurerm_network_interface" and key == "internal_domain_name_suffix"
                and new in (None, "") and isinstance(old, str)
                and re.fullmatch(r"[a-z0-9]+(?:[.][a-z0-9]+)*[.]internal[.]cloudapp[.]net", old)
                and not before.get("internal_dns_name_label")
                and not after.get("internal_dns_name_label")
                and check_nic_readback(row["address"], after, rows)):
            # Azure clears this computed suffix when the orphan VM is detached.
            # Preserve the configured label, actual VM binding and all addresses.
            continue
        if (
            kind == "azurerm_virtual_network"
            and key == "subnet"
            and isinstance(new, list)
            and check_subnet_readback(after, new, rows)
        ):
            continue
        if (
            kind == "azurerm_network_interface"
            and key in {"virtual_machine_id", "mac_address"}
            and check_nic_readback(row["address"], after, rows)
        ):
            continue
        return False
    return True


def same_disk_id(old, new):
    # Azure can normalize ARM ID casing after a VM starts. No disk identity,
    # name, size, attachment or other disk property may change through this rule.
    pattern = r"/subscriptions/[a-f0-9-]{36}/resourceGroups/[^/]+/providers/Microsoft[.]Compute/disks/[^/]+"
    return (isinstance(old, str) and isinstance(new, str)
            and re.fullmatch(pattern, old, re.I) is not None
            and old.lower() == new.lower())


def check_nic_readback(address, nic, rows):
    vm = rows.get(address.replace("azurerm_network_interface", "azurerm_linux_virtual_machine"))
    observed_vm = vm["change"]["before"] if vm else None
    observed_binding = (nic.get("virtual_machine_id") or "").lower()
    mac = nic.get("mac_address") or ""
    if not observed_vm:
        # A failed S3 create can leave Judge in Azure but outside state. The
        # refreshed NIC may describe that exact orphan. Live apply still requires
        # Judge absent and the same NIC detached after separately approved cleanup.
        future = vm["change"].get("after") if vm else None
        if (address == 'azurerm_network_interface.node["judge"]'
                and vm is not None and future
                and vm["change"]["actions"] == ["create"]
                and future.get("name") == "astra-s3-judge"):
            expected = nic["id"].split("/providers/")[0] + "/providers/Microsoft.Compute/virtualMachines/astra-s3-judge"
            return (observed_binding in ("", expected.lower()) and
                    (not mac or re.fullmatch(r"[0-9a-f]{2}(?:[:-][0-9a-f]{2}){5}", mac, re.I)))
        return not observed_binding and not mac
    return (
        observed_binding == observed_vm["id"].lower()
        and observed_vm["network_interface_ids"] == [nic["id"]]
        and (not mac or re.fullmatch(r"[0-9a-f]{2}(?:[:-][0-9a-f]{2}){5}", mac, re.I))
    )


def diagnostics_only(change):
    before, after = change.get("before"), change.get("after")
    return (
        change["actions"] == ["update"] and before and after
        and {k for k in before.keys() | after.keys() if before.get(k) != after.get(k)} == {"boot_diagnostics"}
        and not before.get("boot_diagnostics")
        and after["boot_diagnostics"] in ([{"storage_account_uri": None}], [{"storage_account_uri": ""}])
    )


def recovery_network_updates(plan, changes, creating):
    addresses = {role: f'azurerm_network_security_group.node["{role}"]' for role in NODES}
    updated = {role for role, address in addresses.items()
               if changes.get(address, {}).get("actions") != ["no-op"] and address in changes}
    if not updated:
        return set()
    require(
        creating == {"judge"} and updated == set(NODES)
        and plan["planned_values"]["outputs"]["plan_target"]["value"]["slot"] == "S3"
        and plan["variables"]["network"]["value"].get("smtp_submission") is True
        and all(planned_schedules(plan)[r]["actions"] == ["create"] for r in NODES),
        "only the consolidated S3 Judge provisioning and App SMTP correction may accompany recovery",
    )
    source = changes['azurerm_network_interface.node["app"]']["before"]["ip_configuration"][0]["private_ip_address"]
    for role, address in addresses.items():
        change = changes[address]
        before, after = change["before"], change["after"]
        require(change["actions"] == ["update"] and before and after
                and {k for k in before.keys() | after.keys() if before.get(k) != after.get(k)} == {"security_rule"},
                "recovery must retain the exact NSG and all non-rule properties")
        def rules(values):
            # AzureRM normalizes an omitted empty description from null to "".
            return {r["name"]: {k: v for k, v in r.items()
                                if k != "description" or v not in (None, "")} for r in values}
        old = rules(before["security_rule"])
        new = rules(after["security_rule"])
        require(len(old) == len(before["security_rule"]) and len(new) == len(after["security_rule"]),
                "duplicate NSG rules require review")
        expected = dict(direction="Outbound", source_port_range="*",
                        destination_address_prefix="Internet", source_address_prefix=source,
                        name="Egress-Gmail-Submission", priority=105, access="Allow",
                        protocol="Tcp", destination_port_range="587")
        if role == "app":
            rule = new.pop("Egress-Gmail-Submission", {})
        else:
            rule = old.pop("Deny-Judge-IMDS", {})
            expected.update(name="Deny-Judge-IMDS", priority=4000, access="Deny", protocol="*",
                            source_address_prefix="*", destination_address_prefix="AzurePlatformIMDS",
                            destination_port_range="*")
        require(old == new and all(rule.get(k) == v for k, v in expected.items())
                and all(not v for k, v in rule.items() if k not in expected),
                "recovery NSG delta exceeds the exact IMDS removal and App-only TCP 587 approval")
    return set(addresses.values())


def classify(plan):
    rows = {
        row["address"]: row
        for row in plan["resource_changes"]
        if row["mode"] == "managed"
    }
    changes = {address: row["change"] for address, row in rows.items()}
    require(not plan.get("errored") and plan.get("complete") is True, "incomplete plan")
    require(
        not plan.get("deferred_changes"), "deferred resource actions require review"
    )
    vm_actions = {
        role: changes.get(address, {}).get("actions", ["no-op"])
        for role, address in NODES.items()
    }
    creating = {role for role, actions in vm_actions.items() if actions == ["create"]}
    replacing = {
        role for role, actions in vm_actions.items() if actions == ["delete", "create"]
    }
    diagnostic_updates = {role for role, actions in vm_actions.items()
                          if actions == ["update"] and diagnostics_only(changes[NODES[role]])}
    require(
        (not creating or not replacing)
        and len(replacing) <= 1
        and (not diagnostic_updates or (
            diagnostic_updates == {"app"} and creating == {"judge"}
            and plan["planned_values"]["outputs"]["plan_target"]["value"]["slot"] == "S3"
        ))
        and all(
            actions in (["no-op"], ["create"], ["delete", "create"])
            or role in diagnostic_updates
            for role, actions in vm_actions.items()
        ),
        "only initial pair creation or one delete-before-create VM replacement is supported",
    )
    changing_vms = creating | replacing
    dependency_updates = recovery_network_updates(plan, changes, creating) if changing_vms else set()
    schedules = planned_schedules(plan)
    changing_schedules = any(
        change["actions"] != ["no-op"] for change in schedules.values()
    )
    repairing_attachment = "app" not in changing_vms and (
        changes.get(ATTACHMENT, {}).get("actions") == ["create"]
    )
    delivery_change = changes.get(DELIVERY, {}).get("actions") == ["create"]
    if changing_vms or changing_schedules or repairing_attachment or delivery_change:
        check_schedule_plan(
            plan, schedules, changing_vms, recovering=len(creating) == 1
        )
    if changing_vms:
        require(
            not schedule_inputs(plan)["deployment_active"]
            and DELIVERY not in changes,
            "keep delivery inactive during VM creation, recovery and replacement",
        )
    require(
        not (delivery_change and (changing_schedules or repairing_attachment)),
        "verify both native shutdown schedules before granting delivery access",
    )
    if creating == NODES.keys():
        require(
            all(change["actions"] == ["create"] for change in schedules.values()),
            "initial provisioning can only create both absent native schedules",
        )
    missing_role = next(iter(creating)) if len(creating) == 1 else None
    permitted_drift = {NODES[missing_role]} if missing_role else set()
    permitted_drift.update(
        SCHEDULES[role]
        for role, change in schedules.items()
        if change["actions"] == ["create"]
    )
    if missing_role == "app" or repairing_attachment:
        permitted_drift.add(ATTACHMENT)
    require(
        not any(
            (
                row["address"]
                in (*NODES.values(), DISK, ATTACHMENT, *SCHEDULES.values())
                or row["type"] in KEEP_NETWORK
            )
            and not (
                row["address"] in permitted_drift
                and row["change"]["actions"] == ["delete"]
            )
            and not retained_readback_only(row, rows)
            for row in plan.get("resource_drift", [])
        ),
        "reconcile protected drift before applying; only the exact missing recovery target may be recreated",
    )
    for role in creating:
        vm = changes[NODES[role]]["after"]
        nic = changes[f'azurerm_network_interface.node["{role}"]']["before"]
        ip = changes[f'azurerm_public_ip.node["{role}"]']["before"]
        require(
            vm["name"] == nic["name"].removesuffix("-nic")
            and vm["size"] == plan["variables"]["compute"]["value"][role + "_size"]
            and vm["network_interface_ids"] == [nic["id"]]
            and nic["ip_configuration"][0]["public_ip_address_id"] == ip["id"],
            "VM creation must reuse the exact reviewed NIC, public IP and capacity",
        )
    approved_deletes = {
        SCHEDULES[role]
        for role in changing_vms
        if schedules[role]["actions"] == ["delete", "create"]
    }
    if replacing:
        role = next(iter(replacing))
        address = NODES[role]
        change = changes[address]
        for key in (
            "name",
            "resource_group_name",
            "location",
            "size",
            "network_interface_ids",
        ):
            require(
                bool(change["before"][key])
                and change["after"].get(key) == change["before"][key],
                "VM replacement must retain its name, scope, size and NIC",
            )
        approved_deletes.add(address)
        if role == "app":
            attachment = changes[ATTACHMENT]
            require(
                attachment["actions"] == ["delete", "create"]
                and attachment["before"]["managed_disk_id"]
                == attachment["after"]["managed_disk_id"]
                and attachment["before"]["lun"] == attachment["after"]["lun"] == 0,
                "replace the App attachment with the same retained disk at LUN 0",
            )
            approved_deletes.add(ATTACHMENT)
    for address, change in changes.items():
        actions = change["actions"]
        require(
            actions in (["no-op"], ["create"], ["update"])
            or (address in approved_deletes and actions == ["delete", "create"]),
            "plan contains an unapproved destructive action",
        )
        if address == ATTACHMENT:
            require(
                actions
                == (
                    ["create"]
                    if "app" in creating or (repairing_attachment and not replacing)
                    else ["delete", "create"]
                    if address in approved_deletes
                    else ["no-op"]
                ),
                "unexpected App disk attachment change",
            )
        if changing_vms and address not in {
            *NODES.values(),
            *SCHEDULES.values(),
            ATTACHMENT,
            "terraform_data.compute_admission",
            *dependency_updates,
        }:
            require(
                actions == ["no-op"], "prepare and arm dependencies before touching VMs"
            )
    if (changing_schedules or repairing_attachment) and not changing_vms:
        require(
            all(changes.get(address, {}).get("before") for address in NODES.values())
            and all(
                change["actions"] == ["no-op"] or address in (*SCHEDULES.values(), ATTACHMENT)
                for address, change in changes.items()
            ),
            "dependent-resource maintenance must be isolated on the existing VM pair",
        )
    if changing_vms or repairing_attachment:
        attachment = changes[ATTACHMENT]["after"]
        app_id = plan["planned_values"]["outputs"]["vm_ids"]["value"]["app"]
        require(
            set(NODES.values()) <= changes.keys()
            and changes[DISK]["before"]["id"]
            and attachment["managed_disk_id"] == changes[DISK]["before"]["id"]
            and attachment["lun"] == 0
            and (
                not repairing_attachment
                or attachment["virtual_machine_id"].lower() == app_id.lower()
            ),
            "the retained App disk must already exist and only attach to the reviewed App",
        )
    if replacing:
        return "replace", role
    if missing_role:
        return "recover", missing_role
    return ("create", None) if creating else ("maintenance", None)


def scope_sha256(plan):
    """Bind a reviewed preview across only the required short-lived grant refresh."""
    variables = json.loads(json.dumps(plan["variables"]))
    variables["compute"]["value"].pop("startup", None)
    scope = dict(
        variables=variables,
        configuration=plan.get("configuration"),
        outputs=plan["planned_values"]["outputs"],
        resources=sorted(plan["resource_changes"], key=lambda row: row["address"]),
        drift=sorted(plan.get("resource_drift", []), key=lambda row: row["address"]),
    )
    return hashlib.sha256(json.dumps(scope, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def has_unknown(value):
    if isinstance(value, dict):
        return any(map(has_unknown, value.values()))
    if isinstance(value, list):
        return any(map(has_unknown, value))
    return value is not False


def smtp_refresh(plan, rows):
    """Allow only first-boot computed NIC metadata and empty VM tag normalization."""
    current = {row["address"]: row["change"] for row in rows}
    seen = set()
    for row in plan.get("resource_drift", []):
        addr = row["address"]
        match = re.fullmatch(r'azurerm_(linux_virtual_machine|network_interface)\.node\["(app|judge)"\]', addr)
        change = row["change"]
        before, after = change["before"], change["after"]
        require(match and addr not in seen and row["mode"] == "managed" and change["actions"] == ["update"]
                and current[addr]["actions"] == ["no-op"] and current[addr]["before"] == after,
                "unrecognized S1 metadata refresh")
        seen.add(addr)
        kind, role = match.groups()
        if kind == "linux_virtual_machine":
            require(before["tags"] is None and after == before | {"tags": {}}, "unexpected VM drift")
        else:
            vm = plan["planned_values"]["outputs"]["vm_ids"]["value"][role]
            require(before["virtual_machine_id"] == before["mac_address"] == ""
                    and re.fullmatch(r"(?:[0-9A-F]{2}-){5}[0-9A-F]{2}", after["mac_address"])
                    and after["virtual_machine_id"].lower() == vm.lower()
                    and after == before | {k: after[k] for k in ("virtual_machine_id", "mac_address")},
                    "unexpected NIC drift")


def smtp_inventory(plan, host):
    def require(ok):
        if not ok:
            raise Refused("unexpected S1 SMTP network plan")

    addr = ipaddress.IPv4Address(host)
    require(str(addr) == host and addr.is_global and not addr.is_multicast and host != "168.63.129.16")
    inputs = plan["variables"]
    require(inputs["s1_auth_smtp_ipv4"]["value"] == host)
    network = inputs["network"]["value"]
    require(not network["production_https"] and not network["smtp_submission"] and not network["tester_ipv4"])

    require(plan["terraform_version"] == "1.13.5" and plan["complete"] and plan["applyable"]
            and not plan["errored"] and not plan.get("deferred_changes"))
    rows = [r for r in plan["resource_changes"] if r["mode"] == "managed"]
    addresses = [r["address"] for r in rows]
    require(len(set(addresses)) == len(rows) == 33)
    require(all(not r.get("deposed") and not r.get("previous_address")
                and not r["change"].get("importing") for r in rows))
    smtp_refresh(plan, rows)
    changed, = [r for r in rows if r["change"]["actions"] != ["no-op"]]
    require(changed["address"] == 'azurerm_network_security_group.node["app"]')
    change = changed["change"]
    require(change["actions"] == ["update"] and not has_unknown(change.get("after_unknown", {})))
    before, after = dict(change["before"]), dict(change["after"])
    previous, current = before.pop("security_rule"), after.pop("security_rule")
    require(before == after and before["name"] == "astra-s1-app-nsg" and before["resource_group_name"] == "astra-s1")
    rule = dict(name="Egress-S1-Auth-Submission", direction="Outbound", priority=105, protocol="Tcp",
                access="Allow", description="", source_port_range="*", source_address_prefix="10.71.0.4",
                destination_address_prefix=host + "/32", destination_port_range="587",
                source_address_prefixes=[], destination_address_prefixes=[], source_port_ranges=[],
                destination_port_ranges=[], source_application_security_group_ids=[],
                destination_application_security_group_ids=[])
    require(all(r["name"] != rule["name"] for r in previous))
    def normalized(rules):
        return sorted((r | {"description": ""} if r["description"] is None else r for r in rules),
                      key=lambda r: r["name"])

    require(normalized(current) == normalized(previous + [rule]))
    policy = plan["planned_values"]["outputs"]["s1_auth_smtp_policy"]["value"]
    require(policy == {
        "apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy",
        "metadata": {"namespace": "astracode-app", "name": "s1-auth-smtp"},
        "spec": {"podSelector": {"matchLabels": {"app.kubernetes.io/name": "auth-service"}},
                 "policyTypes": ["Egress"], "egress": [{"to": [{"ipBlock": {"cidr": host + "/32"}}],
                 "ports": [{"protocol": "TCP", "port": 587}]}]},
    })
    return addresses


def verify(plan, approval, plan_sha, now):
    outputs = plan["planned_values"]["outputs"]
    target = outputs["plan_target"]["value"]
    slot = target["slot"]
    require(
        plan_sha == approval["plan_sha256"]
        and target == approval["target"]
        and slot in {"S1", "S2", "S3"}
        and target["state_container"] == f"{slot.lower()}-tfstate"
        and target["state_key"] == "terraform.tfstate"
        and target["resource_group"] == f"astra-{slot.lower()}"
        and approval["approval_ref"].strip(),
        "approval does not bind this plan and S1/S2/S3 target",
    )
    deadline = expires_at(approval["expires_at"])
    require(now < deadline, "reviewed plan approval expired")
    if "scope_sha256" in approval:
        require(approval["scope_sha256"] == scope_sha256(plan),
                "fresh plan scope differs from the consolidated recovery approval")
    if slot == "S1":
        mapping = plan["variables"]["approved_subscription_ids"]["value"]
        require(mapping["S4"].lower() == approval["s4_subscription_id"].lower()
                and mapping["S1"].lower() == target["subscription_id"],
                "production backend or workload mapping mismatch")
        if "smtp_ipv4" in approval:
            require(approval["operation"] == "maintenance", "SMTP requires isolated maintenance")
            smtp_inventory(plan, approval["smtp_ipv4"])
        else:
            require(not plan.get("resource_drift") and all(
                r["change"]["actions"] in (["create"], ["no-op"])
                or (r["address"] == "terraform_data.compute_admission"
                    and approval["operation"] == "create"
                    and r["change"]["actions"] == ["update"]
                    and r["change"]["before"]["input"] is False
                    and r["change"]["after"]["input"] is True)
                for r in plan["resource_changes"] if r["mode"] == "managed"
            ), "first production provisioning requires a drift-free create-only plan")
    mode, role = classify(plan)
    require(
        (mode, role) == (approval["operation"], approval.get("role")),
        "plan does not match the approved operation",
    )
    compute = plan["variables"]["compute"]["value"]
    startup = compute.get("startup")
    if mode == "maintenance":
        require(
            startup is None, "remove expired or unused startup inputs for maintenance"
        )
    else:
        ids = outputs["vm_ids"]["value"]
        expected = {
            role: f"/subscriptions/{target['subscription_id']}/resourceGroups/{target['resource_group']}"
            f"/providers/Microsoft.Compute/virtualMachines/{target['resource_group']}-{role}"
            for role in NODES
        }
        require(
            compute["enabled"]
            and startup
            and ids == expected
            and sorted(i.lower() for i in startup["target_vm_ids"])
            == sorted(i.lower() for i in expected.values())
            and startup["approval_ref"] == approval["startup_approval_ref"]
            and deadline
            <= expires_at(startup["expires_at"])
            <= now + timedelta(minutes=30),
            "fresh owner-approved infrastructure window for the exact pair required",
        )
        # Infrastructure creation/replacement still binds the reviewed plan.
        # Ordinary S2 Portal start/deallocate never uses this infrastructure tool.
        if slot in {"S1", "S2"}:
            return target, deadline
        schedule = plan["variables"]["operations"]["value"]
        day = now.astimezone(timezone.utc).date().isoformat()
        cutoff = expires_at(
            f"{day}T{schedule['shutdown'][:2]}:{schedule['shutdown'][2:]}:00Z"
        )
        earliest = expires_at(
            f"{day}T{schedule['earliest_start'][:2]}:{schedule['earliest_start'][2:]}:00Z"
        )
        require(
            approval["window_ref"] == schedule["approved"]
            and earliest <= now
            # Reserve bounded emergency reconciliation plus 30 minutes before cutoff.
            and expires_at(startup["expires_at"]) + timedelta(minutes=50) <= cutoff,
            "approved infrastructure window or shutdown margin differs",
        )
    return target, deadline


def saved_backend(saved):
    """Decode just the backend fields from Terraform 1.13.5 planproto/planfile.proto."""
    from zipfile import ZipFile

    try:
        import msgpack
        from google.protobuf import descriptor_pb2, descriptor_pool, message_factory

        schema = descriptor_pb2.FileDescriptorProto(name="planfile.proto", syntax="proto3")
        for name, fields in (
            ("DynamicValue", [(1, "msgpack", "bytes")]),
            ("Backend", [(1, "type", "string"), (2, "config", "DynamicValue"),
                         (3, "workspace", "string")]),
            ("Plan", [(13, "backend", "Backend"), (29, "state_store", "bytes")]),
        ):
            message = schema.message_type.add(name=name)
            for number, key, kind in fields:
                field = message.field.add(number=number, name=key)
                if kind == "bytes":
                    field.type = field.TYPE_BYTES
                elif kind == "string":
                    field.type = field.TYPE_STRING
                else:
                    field.type = field.TYPE_MESSAGE
                    field.type_name = "." + kind
        desc = descriptor_pool.DescriptorPool().Add(schema)
        plan_type = message_factory.GetMessageClass(desc.message_types_by_name["Plan"])
        with ZipFile(saved) as archive:
            require(archive.namelist().count("tfplan") == 1, "ambiguous saved plan")
            message = plan_type.FromString(archive.read("tfplan"))
        require(not message.state_store and message.backend.workspace == "default",
                "unexpected saved plan workspace or state store")
        return {"type": message.backend.type,
                "config": msgpack.unpackb(message.backend.config.msgpack, raw=False)}
    except Exception:
        raise Refused("cannot verify embedded Terraform 1.13.5 backend") from None


def verify_saved_backend(saved, root, version):
    require(version == "1.13.5", "unexpected production plan format")
    backend_dir = root / os.environ.get("TF_DATA_DIR", ".terraform")
    initialized = json.loads((backend_dir / "terraform.tfstate").read_text())["backend"]
    actual = saved_backend(saved)
    require(actual["type"] == initialized["type"] == "azurerm"
            and actual["config"] == initialized["config"],
            "saved backend differs from initialized AzureRM backend")


def check_s1_backend(config, approval):
    # Match the explicit Terraform 1.13.5 backend in the protected state job.
    # No inherited credentials, endpoint overrides or CLI fallback for state.
    client = approval.get("state_client_id")
    require(isinstance(client, str) and re.fullmatch(
        r"[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}", client)
        and config.get("client_id") == client == os.environ.get("STATE_CLIENT")
        and config.get("use_oidc") is True and config.get("use_cli") is False
        and {k for k, v in config.items() if v is not None} == {
            "use_oidc", "use_cli", "use_azuread_auth", "client_id", "tenant_id",
            "subscription_id", "storage_account_name", "container_name", "key"}
        and not any(k.startswith("ARM_") for k in os.environ),
        "S1 requires the dedicated state federation without fallback")


def check_s1_lineage(root, saved, approval):
    from zipfile import ZipFile

    try:
        with ZipFile(saved) as archive:
            require(archive.namelist().count("tfstate") == 1, "ambiguous state")
            planned = json.loads(archive.read("tfstate"))
        live = json.loads(subprocess.check_output(
            ["terraform", f"-chdir={root}", "state", "pull"],
            stderr=subprocess.DEVNULL, timeout=90))
        lineage, serial = approval["state_lineage"], approval["state_serial"]
        require(isinstance(lineage, str) and re.fullmatch(
            r"[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}", lineage)
            and type(serial) is int and serial >= 0
            and all(state["lineage"] == lineage and type(state["serial"]) is int
                    and state["serial"] == serial for state in (planned, live)),
            "state lineage or serial changed")
    except Exception:
        raise Refused("cannot confirm S1 lineage and serial against approved plan") from None


def check_execution_scope(root, approval, target):
    backend_dir = root / os.environ.get("TF_DATA_DIR", ".terraform")
    backend = json.loads((backend_dir / "terraform.tfstate").read_text())["backend"]
    config = backend["config"]
    if target["slot"] == "S1":
        check_s1_backend(config, approval)
    else:
        require(config["use_cli"] is True, "expected CLI backend")
    require(
        backend["type"] == "azurerm"
        and config["use_azuread_auth"] is True
        and config.get("access_key") is None
        and config.get("sas_token") is None
        and config["tenant_id"].lower() == target["tenant_id"]
        and config["storage_account_name"] == approval["backend_account"]
        and (target["slot"] != "S1" or (
            config["storage_account_name"] == "astras4state"
            and config.get("subscription_id", "").lower() == approval["s4_subscription_id"].lower()
            and approval["s4_subscription_id"].lower() != target["subscription_id"]
        ))
        and config["container_name"] == target["state_container"]
        and config["key"] == target["state_key"]
        and subprocess.check_output(
            ["terraform", f"-chdir={root}", "workspace", "show"], text=True
        ).strip()
        == "default",
        "initialized Entra backend does not match the approved slot and state key",
    )
    account = json.loads(
        subprocess.check_output(["az", "account", "show", "-o", "json"])
    )
    if target["slot"] == "S1":
        require(account["user"]["type"] == "servicePrincipal"
                and account["user"]["name"].lower() == approval["provider_client_id"]
                and approval["provider_client_id"] != approval["state_client_id"],
                "unexpected S1 provider identity")
    require(
        account["id"].lower() == target["subscription_id"]
        and account["tenantId"].lower() == target["tenant_id"]
        and account["state"] == "Enabled",
        "Azure CLI subscription and tenant must match the enabled target",
    )


def azure_json(*args):
    return json.loads(subprocess.check_output(["az", *args, "-o", "json"], timeout=30))


def check_azure_vms(plan, target, missing, *, require_off):
    ids = plan["planned_values"]["outputs"]["vm_ids"]["value"]
    present = {
        vm["id"].lower()
        for vm in azure_json("vm", "list", "--resource-group", target["resource_group"])
    }
    require(
        present == {vm_id.lower() for role, vm_id in ids.items() if role not in missing},
        "actual absent VMs or extra VMs differ from the reviewed operation",
    )
    for role, vm_id in ids.items():
        if require_off and role not in missing:
            view = azure_json("vm", "get-instance-view", "--ids", vm_id)
            require(
                [
                    s["code"] for s in view["instanceView"]["statuses"]
                    if s["code"].startswith("PowerState/")
                ] == ["PowerState/deallocated"],
                "verify existing VM deallocation before compute apply",
            )


def check_azure_schedules(plan, target, *, before=False):
    ids = plan["planned_values"]["outputs"]["vm_ids"]["value"]
    schedules = planned_schedules(plan)
    if before:
        present = {
            row["name"].lower()
            for row in azure_json(
                "resource", "list", "--resource-type", "Microsoft.DevTestLab/schedules",
                "--resource-group", target["resource_group"],
            )
        }
    for role, vm_id in ids.items():
        name = "shutdown-computevm-" + vm_id.split("/")[-1]
        change = schedules[role]
        expected = change["before" if before else "after"]
        if before:
            require(
                (name.lower() in present) == (expected is not None),
                f"{role} native schedule existence differs from the reviewed plan",
            )
        if expected is None:
            continue
        native = azure_json(
            "resource", "show", "--resource-type", "Microsoft.DevTestLab/schedules",
            "--resource-group", target["resource_group"], "--name", name,
        )
        props = native.get("properties", {})
        notification = props.get("notificationSettings") or {}
        expected_notification = expected["notification_settings"][0]
        require(
            (native.get("tags") or {}).get("owner_approval")
            == (expected.get("tags") or {}).get("owner_approval")
            and props.get("status") == ("Enabled" if expected["enabled"] else "Disabled")
            and props.get("targetResourceId", "").lower() == vm_id.lower()
            and props.get("taskType") == "ComputeVmShutdownTask"
            and props.get("timeZoneId") == expected["timezone"]
            and (props.get("dailyRecurrence") or {}).get("time") == expected["daily_recurrence_time"]
            and notification.get("status") == ("Enabled" if expected_notification["enabled"] else "Disabled")
            and notification.get("timeInMinutes") == expected_notification["time_in_minutes"]
            and (notification.get("emailRecipient") or "") == (expected_notification.get("email") or "")
            and (notification.get("webhookUrl") or "") == (expected_notification.get("webhook_url") or ""),
            f"{role} native automatic shutdown differs from the approved cutoff or notification",
        )


def check_azure_compute(plan, approval, target):
    missing = {
        "create": {"app", "judge"},
        "recover": {approval.get("role")},
        "replace": set(),
    }[approval["operation"]]
    check_azure_vms(plan, target, missing, require_off=True)
    check_azure_schedules(plan, target, before=True)
    if approval["operation"] == "recover" and approval.get("role") == "judge" and target["slot"] == "S3":
        row = next(r for r in plan["resource_changes"] if r["address"] == 'azurerm_network_interface.node["judge"]')
        expected = row["change"]["before"]
        actual = azure_json("network", "nic", "show", "--ids", expected["id"])
        require(not actual.get("virtualMachine") and actual["id"].lower() == expected["id"].lower()
                and len(actual["ipConfigurations"]) == 1
                and actual["ipConfigurations"][0]["privateIPAddress"] == expected["ip_configuration"][0]["private_ip_address"]
                and actual["ipConfigurations"][0]["publicIPAddress"]["id"].lower() == expected["ip_configuration"][0]["public_ip_address_id"].lower(),
                "reviewed orphan cleanup must leave the exact Judge NIC detached with unchanged addresses")


def check_survivors_off(plan):
    for row in plan["resource_changes"]:
        if row["address"] in NODES.values() and row["change"]["actions"] in (["no-op"], ["update"]):
            view = azure_json("vm", "get-instance-view", "--ids", row["change"]["before"]["id"])
            require([s["code"] for s in view["instanceView"]["statuses"] if s["code"].startswith("PowerState/")]
                    == ["PowerState/deallocated"], "retained VM unexpectedly started during recovery")


def emergency_command(root, plan, target, profile):
    emergency_script = root.parent / "lifecycle" / "emergency.py"
    require(
        sys.stdin.isatty() and sys.stderr.isatty(),
        "VM provisioning must be attended in an operator terminal",
    )
    require(
        profile is not None
        and profile.is_dir()
        and profile.resolve()
        != Path(os.environ.get("AZURE_CONFIG_DIR", Path.home() / ".azure")).resolve()
        and emergency_script.is_file(),
        "use the separate scoped emergency CLI profile from the reviewed root",
    )
    env = {**os.environ, "AZURE_CONFIG_DIR": str(profile.resolve())}
    account = json.loads(subprocess.check_output(
        ["az", "account", "show", "-o", "json"], env=env, timeout=30
    ))
    principal = json.loads(subprocess.check_output(
        ["az", "ad", "signed-in-user", "show", "--query", "id", "-o", "json"],
        env=env, timeout=30,
    ))
    require(
        account["id"].lower() == target["subscription_id"]
        and account["tenantId"].lower() == target["tenant_id"]
        and account["state"] == "Enabled"
        and principal.lower() == schedule_inputs(plan)["emergency_id"].lower(),
        "separate CLI profile must be the approved emergency principal on the exact target",
    )
    return [
        sys.executable, str(emergency_script),
        "--slot", target["slot"].lower(),
        "--subscription", target["subscription_id"], "--reconcile-creation",
    ], env


def stop_apply(process):
    if process is None or process.poll() is not None:
        return
    try:
        os.killpg(process.pid, signal.SIGINT)
        process.wait(timeout=60)
    except subprocess.TimeoutExpired:
        os.killpg(process.pid, signal.SIGKILL)
        process.wait(timeout=10)
    except ProcessLookupError:
        process.wait(timeout=10)


def apply_compute(command, emergency, plan, target, deadline):
    # Reserve time in the approved window for the immediate Azure checks or a graceful stop.
    budget = (deadline - datetime.now(timezone.utc)).total_seconds() - 120
    require(budget > 0, "need two minutes for verification or shutdown before the approval expires")

    def interrupt(_signum, _frame):
        raise KeyboardInterrupt

    signals = (signal.SIGINT, signal.SIGTERM, signal.SIGHUP)
    handlers = {signum: signal.signal(signum, interrupt) for signum in signals}
    process = None
    try:
        try:
            process = subprocess.Popen(command, start_new_session=True, stdin=subprocess.DEVNULL)
            require(process.wait(timeout=budget) == 0, "Terraform compute apply failed")
            check_azure_vms(plan, target, set(), require_off=False)
            check_azure_schedules(plan, target)
            check_survivors_off(plan)
            require(datetime.now(timezone.utc) < deadline, "compute verification exceeded approval")
        except (Exception, KeyboardInterrupt) as exc:
            for signum in signals:
                signal.signal(signum, signal.SIG_IGN)
            try:
                stop_apply(process)
            except (OSError, subprocess.SubprocessError):
                print("Terraform process termination is uncertain.", file=sys.stderr)
            emergency_cli, env = emergency
            try:
                cleanup = subprocess.run(emergency_cli, env=env, check=False, timeout=1050)
                observed_off = cleanup.returncode == 0
            except (OSError, subprocess.SubprocessError):
                observed_off = False
            observation = (
                "both VMs observed deallocated" if observed_off
                else "VM creation or power state remains uncertain"
            )
            reason = str(exc) if isinstance(exc, Refused) else type(exc).__name__
            raise Refused(
                f"{reason}; emergency reconciliation: {observation}. "
                "Keep admission closed and reconcile Azure operations and Terraform state."
            ) from exc
    finally:
        for signum, handler in handlers.items():
            signal.signal(signum, handler)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("plan", type=Path)
    parser.add_argument("approval", type=Path)
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parent)
    parser.add_argument(
        "--check", action="store_true", help="verify offline without executing apply"
    )
    parser.add_argument(
        "--emergency-cli", type=Path,
        help="separate CLI directory for attended compute apply",
    )
    args = parser.parse_args()
    try:
        require(
            not any(name.startswith("TF_CLI_ARGS") for name in os.environ),
            "unset Terraform command-line overrides in the protected runner",
        )
        approval = json.loads(args.approval.read_text())
        raw = args.plan.read_bytes()
        plan_sha = hashlib.sha256(raw).hexdigest()
        require(plan_sha == approval["plan_sha256"], "saved plan digest changed")
        root = args.root.resolve()
        tf = ["terraform", f"-chdir={root}"]
        with tempfile.TemporaryDirectory(prefix="astracode-reviewed-plan-") as scratch:
            saved = Path(scratch) / "reviewed.tfplan"
            saved.write_bytes(raw)
            plan = json.loads(
                subprocess.check_output([*tf, "show", "-json", str(saved)])
            )
            target, deadline = verify(
                plan, approval, plan_sha, datetime.now(timezone.utc)
            )
            if target["slot"] == "S1":
                verify_saved_backend(saved, root, plan["terraform_version"])
            if not args.check or target["slot"] == "S1":
                check_execution_scope(root, approval, target)
            if target["slot"] == "S1":
                check_s1_lineage(root, saved, approval)
            if not args.check:
                command = [*tf, "apply", "-input=false", "-lock-timeout=0s", str(saved)]
                if approval["operation"] != "maintenance":
                    emergency = emergency_command(root, plan, target, args.emergency_cli)
                    check_azure_compute(plan, approval, target)
                    apply_compute(command, emergency, plan, target, deadline)
                else:
                    schedules = planned_schedules(plan)
                    repair = any(change["actions"] != ["no-op"] for change in schedules.values())
                    repair |= any(
                        row["address"] == ATTACHMENT and row["change"]["actions"] == ["create"]
                        for row in plan["resource_changes"] if row["mode"] == "managed"
                    )
                    activation = any(
                        row["address"] == DELIVERY and row["change"]["actions"] == ["create"]
                        for row in plan["resource_changes"] if row["mode"] == "managed"
                    )
                    if repair or activation:
                        check_azure_vms(plan, target, set(), require_off=repair)
                        check_azure_schedules(plan, target, before=True)
                    require(datetime.now(timezone.utc) < deadline, "approval expired before apply")
                    subprocess.run(command, check=True)
                    if repair:
                        check_azure_schedules(plan, target)
    except (
        Refused,
        OSError,
        KeyError,
        TypeError,
        ValueError,
        subprocess.CalledProcessError,
        subprocess.TimeoutExpired,
    ) as exc:
        # Terraform plan JSON and backend settings can include sensitive inputs.
        parser.exit(
            1,
            f"{exc if isinstance(exc, Refused) else 'plan, scope or execution verification failed'}\n",
        )


if __name__ == "__main__":
    main()
