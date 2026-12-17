"""Collect counts for retained official work after the guarded processes exit."""

from copy import deepcopy
import json
import subprocess
import time

from kube_rollout import Cluster
from node_state import RecoveryRequired


def observe(app, judge):
    report = {}
    for role, client in (("app", app), ("judge", judge)):
        view = client.observation()
        report[role] = dict(
            epoch=view["epoch"],
            boot=view["boot_id"],
            retired_jobs=sorted(
                {r["job_uid"] for r in view["exited"] if r["workload"] == "migrate"}
            ),
        )
        # Preserve the original node timestamp, rather than making an old
        # observation fresh merely because Journal read it again. These are
        # optional for historical core observations; operator access requires
        # fresh timestamps and the separate App evidence below.
        if "reported_at" in view:
            report[role]["reported_at"] = view["reported_at"]
        if role == "app":
            for key in ("telemetry", "operator_proxy"):
                if key in view:
                    report[role][key] = deepcopy(view[key])
    return report


def finish(activation, settings, kubeconfig, status):
    roles = ("app", "judge")
    if (
        status.get("phase") != "draining"
        or status.get("in_flight")
        or not status.get("generation")
        or any(
            not status.get(key, {}).get(role)
            for key in ("epochs", "window_boots")
            for role in roles
        )
    ):
        raise RecoveryRequired("drain authority incomplete or operation in flight")
    app = Cluster("app", kubeconfig)
    judge = Cluster("judge", kubeconfig)
    judge.scale("judge-worker", 0)
    app.scale("submission-service", 0)
    deadline = time.monotonic() + 20
    while True:
        left = app.observation()
        right = judge.observation()
        for role, view in zip(roles, (left, right)):
            if (
                not isinstance(view, dict)
                or view.get("epoch") != status["epochs"][role]
                or view.get("boot_id") != status["window_boots"][role]
                or not isinstance(view.get("reported_at"), (int, float))
                or not 0 <= time.time() - view["reported_at"] < 10
                or any(not isinstance(view.get(key), list) for key in ("containers", "exited"))
            ):
                raise RecoveryRequired("invalid drain observation")
            for key in ("containers", "exited"):
                for row in view[key]:
                    if (
                        not isinstance(row, dict)
                        or not row.get("workload")
                        or not row.get("uid")
                        or (key == "exited" and (
                            not isinstance(row.get("finished_at"), (int, float))
                            or row["finished_at"] <= 0
                        ))
                    ):
                        raise RecoveryRequired("malformed drain process observation")
        if any(c["workload"] == "migrate" for c in left["containers"]):
            raise RecoveryRequired("active migration prevents clean drain")
        seen = any(
            c["workload"] == "submission-service" for c in left["containers"]
        ) or bool(right["containers"])
        if not seen:
            break
        if time.monotonic() >= deadline:
            raise RecoveryRequired("drain termination not confirmed")
        time.sleep(0.5)
    uid = status["submission_uid"]
    if uid and not any(
        c["workload"] == "submission-service"
        and c["uid"] == uid
        and c["finished_at"] > 0
        for c in left["exited"]
    ):
        raise RecoveryRequired("prior Submission UID exit not confirmed")
    broker = settings["kafka_ip"] + ":9092"
    probe = subprocess.check_output(
        ["/usr/local/libexec/astra/judge-rollout-probe", "retained-work", broker],
        timeout=15,
        stderr=subprocess.DEVNULL,
    )
    raw = subprocess.check_output(
        [
            "psql",
            "-XqAt",
            "-v",
            "ON_ERROR_STOP=1",
            "service=astra_drain_submission",
            "-c",
            "SELECT astra_control.retained_work()",
        ],
        timeout=10,
        stderr=subprocess.DEVNULL,
    )
    activation.call(
        "drained",
        generation=status["generation"],
        epoch=left["epoch"],
        uid=uid,
        ceased=True,
        retained=dict(json.loads(probe), **json.loads(raw)),
    )
