"""Protected App rollout participant. The local activation service issues workload permits."""

from datetime import datetime, timezone
import json
import ipaddress
import os
from pathlib import Path
import stat
import subprocess
import time

import release_profile as profiles
from activation import activate
from kube_rollout import APP, Cluster
from smoke import smoke
from node_state import RecoveryRequired

BOOTSTRAP_FIXTURE = Path("/etc/astracode/smoke-fixture.json")


class Rollout:
    def __init__(self, activation, authority, settings):
        self.activation = activation
        self.authority = authority
        self.settings = settings
        self.sides = {
            r: Cluster(r, Path("/etc/astracode/rollout.kubeconfig"))
            for r in ("app", "judge")
        }
        self.request = self.release = None

    def run(self, ticket):
        # The command accepts only a ticket ID. Read the operation and bundle
        # from the authenticated services, never from workflow CLI parameters.
        self.request = self.activation.approved_operation(ticket)
        self.release = self.authority.release(self.request["release"])
        activate(
            self.activation.activation_state(), self.request, self.release, self
        )
        # Core verification is durable before telemetry. Its failure never
        # revokes core permits or changes the authoritative drain record.
        from telemetry_runtime import activate as activate_monitoring, V2
        def check_monitoring():
            now = datetime.now(timezone.utc)
            if (now >= self.request["deadline"] or not self.lease_current(self.request, now)
                    or not self.epochs_match(self.request) or self.contest_frozen()):
                raise RecoveryRequired("monitoring activation window unavailable")
        status = activate_monitoring(self.request, self.release, self.sides["app"],
                                     self.authority, check_monitoring)
        if profiles.monitoring(self.release.get("release_format")):
            self.activation.call("monitoring", operation=self.request["id"], status=status)
            if status != "ready":
                raise RecoveryRequired("monitoring unavailable; verified core state retained")

    def lease_current(self, request, now):
        return self.activation.lease(request) > now

    def epochs_match(self, request):
        return self.authority.current_epochs() == {
            r: request[r + "_epoch"] for r in self.sides
        }

    def contest_frozen(self):
        return self.activation.contest_frozen()

    def verify_release(self, request, release):
        return self.authority.verify_release(request, release)

    def verified_rollback(self, release):
        return self.activation.was_verified(release["digest"], release["versions"])

    def begin(self, request, release):
        self.activation.begin_if_current(request, release["digest"])

    def close_edge(self):
        self.activation.close_edge(self.request)
        # Drop telemetry renewal immediately, without telemetry API I/O on the
        # core path. Old signed grants expire in at most five seconds.
        try:
            self.authority.retire_monitoring(self.request)
        except Exception:
            pass

    def quiesce_worker(self):
        self.authority.begin(self.request)
        self.authority.close_workload(self.request, "judge-worker")
        self.sides["judge"].scale("judge-worker", 0)

    def group_empty(self):
        # An empty Kafka group alone cannot attest to interactive gRPC work.
        # Wait for a fresh CRI observation of both guarded Judge processes.
        check_until = time.monotonic() + 45
        broker = self.settings["kafka_ip"]
        ipaddress.ip_address(broker)
        while True:
            if (
                time.monotonic() >= check_until
                or not self.epochs_match(self.request)
                or self.activation.lease(self.request) <= datetime.now(timezone.utc)
            ):
                return False
            if not self.authority.running_digests(self.request, "judge"):
                remaining = check_until - time.monotonic()
                if remaining <= 0:
                    return False
                result = subprocess.run(
                    [
                        "/usr/local/libexec/astra/judge-rollout-probe",
                        "kafka-empty",
                        broker + ":9092",
                        "judge-worker-v1",
                        "judge.submission.jobs",
                    ],
                    timeout=min(12, remaining),
                    capture_output=True,
                )
                if result.returncode == 0:
                    return True
                # CRI termination can precede Kafka's session expiry. Wait
                # inside the existing drain deadline, without accepting a
                # live member or retrying unrelated broker failures.
                if result.stderr.strip() not in {
                    b"Worker group status ambiguous", b"Worker group is not empty"
                }:
                    return False
            time.sleep(0.25)

    def prior_submission(self, uid):
        return self.authority.prior_submission(uid)

    def stop_submission(self):
        self.authority.close_workload(self.request, "submission-service")
        self.sides["app"].scale("submission-service", 0)

    def stopped(self, prior):
        return self.authority.submission_stopped(prior)

    def verified_empty_or_clean_stop(self, state):
        return self.authority.verify_termination_history(self.request, state)

    def reconcile_databases(self, request, release, check):
        # Retire the current controllers while their old reference templates
        # still admit scale-down. The next image allowlist is installed only
        # after all prior application containers have exited.
        for name in profiles.app_order(release,self.request["environment"]):
            self.authority.close_workload(request, name)
            self.sides["app"].scale(name, 0)
        while self.authority.running_digests(request, "app"):
            check()
            time.sleep(0.25)
        check()
        return self.authority.migrate_or_verify(request, release)

    def activate_role(self, role, release):
        for name in (profiles.app_order(release,self.request["environment"]) if role == "app" else ("judge-worker",)):
            self.sides[role].install_config(
                name, release["environments"][self.request["environment"]]
            )
            self.authority.admit(self.request, name)
            self.sides[role].replace_images(
                name,
                release["images"],
                release["environments"][self.request["environment"]]["configmaps"],
            )

    def wait_ready(self, role, release, check):
        names = profiles.app_order(release,self.request["environment"]) if role == "app" else ("judge-worker",)
        while True:
            check()
            self.authority.refresh_permits(self.request, role)
            ready = True
            for n in names:
                obj = self.sides[role].call("get", "deployment/" + n)
                spec, status = obj["spec"], obj.get("status", {})
                ready &= (
                    spec["replicas"] == 1
                    and status.get("observedGeneration")
                    == obj["metadata"]["generation"]
                    and status.get("updatedReplicas") == 1
                    and status.get("readyReplicas") == 1
                    and status.get("availableReplicas") == 1
                )
            if ready and self.authority.running_digests(self.request, role) == {
                n: release["images"][n]
                for n in (names if role == "app" else ("judge-worker", "go-judge"))
            }:
                return
            time.sleep(1)

    def problem_contract(self, release):
        self.bind_bootstrap_fixture()
        ip = ipaddress.ip_address(self.settings["problem_ip"])
        probe = self.settings["problem_probe"]
        subprocess.run(
            [
                "/usr/local/libexec/astra/judge-rollout-probe",
                "metadata",
                f"{ip}:9092",
                *(str(probe[k]) for k in ("id", "time_ms", "memory_kib")),
            ],
            timeout=10,
            check=True,
        )

    def bind_bootstrap_fixture(self):
        # Initial staging fixtures are installed by the protected operator after the
        # approved migrations and application startup. The poller gets no DML
        # privilege and never provisions data to make a smoke check pass.
        if self.settings.get("bootstrap_fixture") is not True:
            return
        if self.request["environment"] not in {"s2", "s3"}:
            raise RecoveryRequired("operator fixture binding is staging-only")
        until = time.monotonic() + 120
        while True:
            now = datetime.now(timezone.utc)
            if (now >= self.request["deadline"] or not self.lease_current(self.request, now)
                    or not self.epochs_match(self.request) or self.contest_frozen()):
                raise RecoveryRequired("fixture binding lost current activation authority")
            for role in self.sides:
                self.authority.refresh_permits(self.request, role)
            try:
                fd = os.open(BOOTSTRAP_FIXTURE, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
            except FileNotFoundError:
                if time.monotonic() >= until:
                    raise RecoveryRequired("operator fixture binding timed out")
                time.sleep(1)
                continue
            with os.fdopen(fd, "rb") as source:
                info = os.fstat(source.fileno())
                if (not stat.S_ISREG(info.st_mode) or info.st_uid != 0
                        or info.st_mode & 0o027):
                    raise RecoveryRequired("fixture binding must be protected and root-owned")
                raw = source.read(65537)
            if len(raw) > 65536:
                raise RecoveryRequired("oversized fixture binding")
            fixture = json.loads(raw)
            expected = json.loads(json.dumps(self.settings["smoke_fixture"]))
            selected = json.loads(json.dumps(fixture))
            ident = selected["submission"]["problem_id"]
            if (type(ident) is not int or ident <= 0
                    or expected["submission"]["problem_id"] not in (None, ident)):
                raise RecoveryRequired("observed positive fixture problem ID required")
            selected["submission"]["problem_id"] = None
            expected["submission"]["problem_id"] = None
            if selected != expected:
                raise RecoveryRequired("fixture binding differs from approved synthetic inputs")
            self.settings["smoke_fixture"] = fixture
            self.settings["problem_probe"]["id"] = ident
            return

    def smoke(self, release, check):
        # CI smoke mTLS is a separate identity available while tester access is closed.
        smoke(
            self.settings["origin"],
            self.settings["smoke_tls"],
            self.settings["smoke_fixture"],
            check,
        )
        if profiles.version(release)==3 and self.request["environment"]=="s2":
            from notification_smoke import run
            self.notification_evidence=run(self,release,check)

    def record_verified(self, request, release, versions):
        observed=self.authority.observed_release(release)
        if profiles.version(release)==3 and request['environment']=='s2':
            observed['notification_foundation']=self.notification_evidence
        self.activation.complete_if_current(request,observed,versions)

    def open_edge(self, request):
        self.activation.open_verified_edge(request)

    def revoke_permits(self):
        self.authority.revoke(self.request)

    def recovery_required(self, request):
        self.activation.require_recovery(request)
