"""Node system service. Exchange only role-scoped observations and signed grants on the private API."""

import json
import os
from pathlib import Path
import subprocess
import time

from configuration import mounted_config, MONITORING
from node_state import cri
from permits import install, revoke, running_image, ROLES


def api(role, *args, data=None):
    proc = subprocess.run(
        [
            "/usr/local/bin/k3s",
            "kubectl",
            "--request-timeout=4s",
            "--kubeconfig=/etc/astracode/node-observer.kubeconfig",
            "-n",
            "astracode-" + role,
            *args,
        ],
        input=data,
        capture_output=True,
        timeout=5,
        check=True,
        text=True,
    )
    return json.loads(proc.stdout) if proc.stdout else None


def observe(role):
    containers = []
    monitoring = []
    exited = []
    backing = {}
    for c in cri("ps", "-a", "-o", "json")["containers"]:
        labels = c.get("labels", {})
        if labels.get("io.kubernetes.pod.namespace") != "astracode-" + role:
            continue
        name = c["metadata"]["name"]
        if role == "app" and name == "grafana-plugin":
            # The sequential initializer and server use one component scope;
            # the actual Pod/PID namespace binding prevents permit replay.
            name = "grafana"
        if (
            role == "app"
            and name in {"postgres", "redis", "kafka", "minio"}
            and c["state"] == "CONTAINER_RUNNING"
        ):
            if name in backing:
                raise RuntimeError("ambiguous backing-store identity")
            backing[name] = running_image(c)
        if name not in ROLES[role]:
            continue
        if name in MONITORING:
            # Telemetry faults must never discard the core CRI observation.
            if c["state"] == "CONTAINER_RUNNING":
                try:
                    detail = cri("inspect", "-o", "json", c["id"])
                    uid = labels["io.kubernetes.pod.uid"]
                    monitoring.append(dict(workload=name, uid=uid, container=c["id"],
                        image=running_image(c), pid_namespace=os.readlink(f"/proc/{int(detail['info']['pid'])}/ns/pid"),
                        config=mounted_config(name, uid, detail["status"].get("mounts", []))))
                except (OSError, ValueError, KeyError, RuntimeError, subprocess.SubprocessError):
                    pass
            continue
        row = {
            "workload": name,
            "uid": labels["io.kubernetes.pod.uid"],
            "image": c["image"].get("userSpecifiedImage", ""),
            "container": c["id"],
        }
        if name == "migrate":
            sandbox = cri("inspectp", "-o", "json", c["podSandboxId"])["status"]
            row["job_uid"] = sandbox["labels"]["batch.kubernetes.io/controller-uid"]
        if c["state"] == "CONTAINER_RUNNING":
            row["image"] = running_image(c)
            detail = cri("inspect", "-o", "json", c["id"])
            row["pid_namespace"] = os.readlink(
                f"/proc/{int(detail['info']['pid'])}/ns/pid"
            )
            mounts = detail["status"].get("mounts", [])
            row["config"] = mounted_config(name, row["uid"], mounts)
            containers.append(row)
        elif c["state"] == "CONTAINER_EXITED" and name in {
            "submission-service",
            "notification-service",
            "migrate",
        }:
            detail = cri("inspect", "-o", "json", c["id"])["status"]
            if int(detail["finishedAt"]) > 0:
                exited.append(
                    dict(
                        row,
                        exit_code=detail["exitCode"],
                        finished_at=int(detail["finishedAt"]),
                    )
                )
    result = {
        "epoch": Path("/run/astracode/epoch").read_text().strip(),
        "containers": containers,
        "backing": backing,
        "boot_id": Path("/proc/sys/kernel/random/boot_id").read_text().strip(),
        "exited": sorted(exited, key=lambda row: row["finished_at"], reverse=True)[:32],
        "reported_at": int(time.time()),
    }
    if Path('/etc/astracode/reader-capabilities.json').exists():
        # Optional on historical v1 hosts, mandatory evidence for v2 admission.
        try:
            from reader_capabilities import require_v2
            capability = require_v2(role=role)
            result['reader'] = {key: capability[key] for key in ('role', 'source', 'package_sha256', 'formats')}
        except (OSError, ValueError, RuntimeError):
            result['reader'] = None
    if role == "app":
        from telemetry_storage import current_attestation
        from observer_proxy import current
        result["telemetry"] = {"containers": monitoring, "mount": None}
        try:
            result["telemetry"]["mount"] = current_attestation()
        except (OSError, ValueError, KeyError, TypeError):
            pass
        try:
            result["operator_proxy"] = current()
        except (OSError, ValueError, KeyError, TypeError):
            pass
    return result


def run(role, slot):
    root = Path("/run/astracode")
    if role == "app":
        from observer_proxy import start
        start()
    while True:
        try:
            observed = observe(role)
            payload = {
                "data": {"observation": json.dumps(observed, separators=(",", ":"))}
            }
            api(
                role,
                "patch",
                "configmap/node-observation",
                "--type=merge",
                "--patch-file=/dev/stdin",
                "-o",
                "json",
                data=json.dumps(payload),
            )
            obj = api(role, "get", "configmap/node-permits", "-o", "json")
            grants = json.loads(obj.get("data", {}).get("grants", "{}"))
            for workload in ROLES[role]:
                grant = grants.get(workload)
                if not grant:
                    revoke(root, workload)
                    continue
                try:
                    install(
                        role,
                        slot,
                        grant,
                        Path("/etc/astracode/permit-issuer.pub"),
                        expected_workload=workload,
                    )
                except (
                    ValueError,
                    OSError,
                    KeyError,
                    RuntimeError,
                    subprocess.SubprocessError,
                ):
                    revoke(root, workload)
        except (
            ValueError,
            OSError,
            KeyError,
            RuntimeError,
            subprocess.SubprocessError,
        ):
            for workload in ROLES[role]:
                revoke(root, workload)
        time.sleep(1)


if __name__ == "__main__":
    run(
        Path("/etc/astracode/node-role").read_text().strip(),
        Path("/etc/astracode/slot").read_text().strip(),
    )
