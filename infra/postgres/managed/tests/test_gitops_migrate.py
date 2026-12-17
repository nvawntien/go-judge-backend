"""Finite Job safety: quiescence, node uncertainty and private writer cleanup."""

import os
import io
import json
import hashlib
from datetime import datetime, timedelta, timezone
import uuid
from pathlib import Path
import runpy
import signal
import subprocess
import sys
import tempfile
from urllib.error import HTTPError, URLError
import unittest
from unittest.mock import Mock, patch



sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
module = runpy.run_path(Path(__file__).resolve().parents[1] / "gitops-migrate.py")
quiesce, run_goose, GateError = (module[n] for n in ("quiesce", "run_goose", "GateError"))


def nodes(ready=True):
    return {"items": [{"metadata": {"labels": {"astracode.io/node-role": role}},
        "status": {"conditions": [{"type": "Ready", "status": "True" if ready else "False"}]}}
        for role in ("app", "judge")]}


class ControlSessionDiagnostics(unittest.TestCase):
    def session(self, program):
        from coordinator import Session
        popen = subprocess.Popen
        def child(argv, **kwargs):
            self.assertEqual(argv[0], "psql")
            return popen([sys.executable, "-c", program], **kwargs)
        with patch("coordinator.subprocess.Popen", side_effect=child):
            session = Session("auth")
        self.addCleanup(session.close)
        return session

    def test_failure_reports_only_fixed_class(self):
        for marker, expected in (
            ("service file", "service-file"), ("could not translate host name", "dns"),
            ("root certificate", "tls"), ("password authentication failed", "authentication"),
            ("permission denied", "authorization"), ("Connection refused", "transport"),
            ("could not look up local user", "identity"), ("ERROR: syntax error", "sql"),
            ("unrecognized", "unknown"),
        ):
            with self.subTest(expected=expected):
                session = self.session(
                    "import sys; sys.stdin.readline(); "
                    f"sys.stderr.write('psql: error: {marker} PRIVATE_MARKER')"
                    if expected != "unknown" else
                    "import sys; sys.stdin.readline(); sys.stderr.write('PRIVATE_MARKER')"
                )
                with self.assertRaises(GateError) as error:
                    session.query("SELECT 1")
                self.assertEqual(str(error.exception), f"auth control session failed ({expected})")
                self.assertEqual(isinstance(error.exception, module["ControlTransportError"]),
                                 expected == "transport")
                self.assertFalse(session._reader.is_alive())

    def test_drain_large_non_utf8_diagnostic_and_preserve_query_protocol(self):
        session = self.session(
            "import sys; sys.stdin.readline(); "
            "sys.stderr.buffer.write(bytes([255]) * 262144); "
            "print('ok'); print(sys.stdin.readline().split()[1], flush=True)"
        )
        self.assertEqual(session.query("SELECT 1"), "ok")

    def test_child_exit_before_write_stays_sanitized(self):
        session = self.session("import sys; sys.stderr.write('PRIVATE_MARKER')")
        session.child.wait(timeout=5)
        with self.assertRaisesRegex(GateError, r"^auth control session failed \(unknown\)$"):
            session.query("SELECT 1")


class NativeTransportReadiness(unittest.TestCase):
    def setUp(self):
        self.ready = module["ready_session"]
        self.factory = Mock()
        self.sleep = Mock()
        self.lease = Mock()
        self.transport = module["ControlTransportError"]
        self.enterContext(patch.dict(self.ready.__globals__, Session=self.factory))
        self.enterContext(patch("time.sleep", self.sleep))

    def test_transport_then_success_returns_same_open_session(self):
        first, second = Mock(), Mock()
        first.query.side_effect = self.transport("transport")
        second.query.return_value = "1"
        self.factory.side_effect = [first, second]
        self.sleep.side_effect = lambda _: first.close.assert_called_once()
        self.assertIs(self.ready("auth", self.lease), second)
        self.sleep.assert_called_once_with(1)
        for conn in (first, second):
            conn.query.assert_called_once_with("SELECT 1")
            conn.preflight.assert_not_called()
        second.close.assert_not_called()
        second.preflight.side_effect = self.transport("lost after readiness")
        with self.assertRaises(self.transport):
            second.preflight("12345")
        self.assertEqual(self.factory.call_count, 2)

    def test_transport_exhaustion_closes_every_attempt(self):
        conns = [Mock() for _ in range(4)]
        for conn in conns:
            conn.query.side_effect = self.transport("transport")
        self.factory.side_effect = conns
        with self.assertRaises(self.transport):
            self.ready("notification", self.lease)
        self.assertEqual([c.args[0] for c in self.sleep.call_args_list], [1, 2, 4])
        for conn in conns:
            conn.close.assert_called_once()
            conn.query.assert_called_once_with("SELECT 1")

    def test_other_errors_and_unexpected_rows_fail_closed(self):
        for outcome in (GateError("tls"), GateError("authentication"), GateError("sql"), "0"):
            conn = Mock()
            conn.query.side_effect = [outcome]
            self.factory.return_value = conn
            with self.assertRaises(GateError):
                self.ready("auth", self.lease)
            conn.close.assert_called_once()
        self.sleep.assert_not_called()

    def test_expired_lease_prevents_reconnect_or_handoff(self):
        for result, checks in ((self.transport("transport"), [None, None]), ("1", [None])):
            conn = Mock()
            conn.query.side_effect = [result]
            self.factory.reset_mock()
            self.factory.return_value = conn
            self.lease.side_effect = checks + [GateError("expired")]
            with self.assertRaisesRegex(GateError, "expired"):
                self.ready("auth", self.lease)
            conn.close.assert_called_once()
            self.factory.assert_called_once_with("auth")


class NativeMigration(unittest.TestCase):
    def test_first_v3_rollout_requires_verified_zero_schema_and_no_pods(self):
        for fault in (None, "established", "pods", "permission", "transport", "node-loss", "missing-core", "uncertain-404"):
            with self.subTest(fault=fault), tempfile.TemporaryDirectory() as temporary:
                package = Path(temporary)
                (package / "notification.0.catalog").write_text("a" * 64)
                connection = Mock()
                connection.inspect.return_value = 3 if fault == "established" else 0
                calls = []
                node_reads = [0]
                def request(path, body=None):
                    calls.append((path, body))
                    if path == "/api/v1/nodes":
                        node_reads[0] += 1
                        return nodes(not (fault == "node-loss" and node_reads[0] > 1))
                    if fault == "missing-core" and "/auth-service/scale" in path:
                        raise HTTPError(path, 404, "Not Found", {}, io.BytesIO(b'{}'))
                    if "/notification-service/scale" in path:
                        self.assertIsNone(body, "Missing first-install Deployment must not be scaled")
                        if fault == "transport":
                            raise URLError("fixture uncertainty")
                        status = {"reason": "NotFound", "details": {"name": "notification-service", "group": "apps", "kind": "deployments"}}
                        raw = b'{}' if fault == "uncertain-404" else json.dumps(status).encode()
                        raise HTTPError(path, 403 if fault == "permission" else 404, "fixture", {}, io.BytesIO(raw))
                    return {} if body else {"items": [{}] if fault == "pods" else []}
                verify = module["verify_first_notification_install"]
                with patch.dict(verify.__globals__, Session=Mock(return_value=connection)):
                    run = lambda: quiesce(request, notification=True, timeout=0,
                        first_notification_install=lambda: verify(package, "12345"))
                    if fault is None:
                        run()
                        connection.preflight.assert_called_once_with("12345")
                        connection.verify_files.assert_called_once_with({}, 0)
                        connection.close.assert_called_once()
                        self.assertEqual(node_reads[0], 2)
                    else:
                        with self.assertRaises((GateError, HTTPError, URLError)) as raised:
                            run()
                        if isinstance(raised.exception, HTTPError):
                            raised.exception.close()

    def test_v3_quiesces_notification_before_four_owner_migration(self):
        def request(path, body=None):
            return nodes() if path == "/api/v1/nodes" else ({} if body else {"items": []})
        observed = Mock(side_effect=request)
        quiesce(observed, notification=True)
        scales = [(call.args[0], call.args[1]) for call in observed.call_args_list if len(call.args) == 2]
        self.assertEqual(len(scales), 5)
        self.assertIn(("/apis/apps/v1/namespaces/astracode-app/deployments/notification-service/scale",
                       {"spec": {"replicas": 0}}), scales)

    def test_unready_nodes_prevent_any_scale_or_migration(self):
        request = Mock(return_value=nodes(False))
        with self.assertRaises(GateError):
            quiesce(request)
        self.assertEqual(request.call_count, 1)

    def test_all_old_pods_are_gone_before_returning(self):
        calls = []
        remaining = [True]
        def request(path, body=None):
            calls.append((path, body))
            if path == "/api/v1/nodes":
                return nodes()
            if body is not None:
                return {}
            return {"items": [{"metadata": {"name": "old-submission"}}] if remaining[0] else []}
        def stopped(_):
            remaining[0] = False
        quiesce(request, pause=stopped)
        writes = [(p, b) for p, b in calls if b is not None]
        self.assertEqual(len(writes), 4)
        self.assertTrue(all(p.endswith("/scale") and b == {"spec": {"replicas": 0}} for p, b in writes))
        self.assertEqual(calls[-1], ("/api/v1/nodes", None))
        self.assertFalse(remaining[0])

    def test_remaining_pod_blocks_migration_on_timeout(self):
        def request(path, body=None):
            if path == "/api/v1/nodes":
                return nodes()
            return {} if body is not None else {"items": [{}]}
        with self.assertRaisesRegex(GateError, "have not terminated"):
            quiesce(request, timeout=0)

    def test_node_loss_after_quiescence_still_blocks_migration(self):
        reads = [0]
        def request(path, body=None):
            if path == "/api/v1/nodes":
                reads[0] += 1
                return nodes(reads[0] == 1)
            return {} if body is not None else {"items": []}
        with self.assertRaises(GateError):
            quiesce(request)

    def test_scoped_quiescence_and_dependency_union(self):
        for owners, expected in [
            (("auth",), {"auth-service"}),
            (("problem",), {"problem-service", "submission-service", "judge-worker"}),
            (("submission",), {"submission-service"}),
            (("notification",), {"notification-service"}),
            (("problem", "submission"), {"problem-service", "submission-service", "judge-worker"}),
            ((), set()),
        ]:
            with self.subTest(owners=owners):
                request = Mock(side_effect=lambda path, body=None:
                    nodes() if path == "/api/v1/nodes" else {"items": []})
                quiesce(request, owners=owners)
                scaled = [c.args[0].split("/")[-2] for c in request.call_args_list if len(c.args) == 2]
                self.assertEqual(set(scaled), expected)
                self.assertEqual(len(scaled), len(expected))
                if not owners:
                    request.assert_not_called()
                selectors = [c.args[0] for c in request.call_args_list if "/pods?" in c.args[0]]
                from urllib.parse import unquote
                for name in expected:
                    self.assertTrue(any(name in unquote(path) for path in selectors))

    def test_learning_adds_one_owner_without_reselecting_prior_images(self):
        profiles = module["profiles"]
        select = module["migration_owners"]
        self.assertEqual(select("all", 5), (*select("all", 4), "learning"))
        self.assertEqual(select("learning", 5), ("problem", "submission", "learning"))
        self.assertEqual(select("core", 5), ("auth",))
        self.assertEqual(profiles.images(5) - profiles.images(4), {"learning-service"})
        self.assertEqual(profiles.app_workloads(5, "s3"), profiles.app_workloads(4, "s3"))
        self.assertIn("learning-service", profiles.app_workloads(5, "s2"))
        self.assertIn("/usr/local/bin/practice-upgrade", module["SCOPED_GOOSE"])
        for profile in range(1, 5):
            with self.assertRaises(GateError):
                select("learning", profile)

    def test_contest_available_from_v4(self):
        profiles = module["profiles"]
        select = module["migration_owners"]
        self.assertEqual(select("all", 4), (*select("all", 3), "contest"))
        self.assertEqual(select("contest", 4), ("contest",))
        self.assertEqual(select("core", 4), select("core", 3))
        self.assertEqual(profiles.app_workloads(4, "s3"), profiles.app_workloads(3, "s3"))
        self.assertIn("contest-service", profiles.app_workloads(4, "s2"))
        for version in (1, 2, 3):
            self.assertNotIn("contest-service", profiles.images(version))
            with self.assertRaises(GateError):
                select("contest", version)

    def test_validated_scope_is_independent_of_profile_inventory(self):
        select = module["migration_owners"]
        self.assertEqual(select("core", 3), ("auth", "problem", "submission"))
        self.assertEqual(select("notification", 3), ("notification",))
        self.assertEqual(select("all", 3), ("auth", "problem", "submission", "notification"))
        for scope, profile in [("notification", 1), ("notification", 2), ("", 3), ("auth", 3)]:
            with self.assertRaises(GateError):
                select(scope, profile)

    def test_one_use_credentials_are_private_and_removed(self):
        process = Mock()
        process.wait.return_value = 0
        process.poll.return_value = 0
        paths = []
        def create(*args, **kwargs):
            root = Path(kwargs["env"]["ASTRA_MIGRATION_CREDENTIAL_DIR"])
            paths.append(root)
            self.assertEqual(root.stat().st_mode & 0o777, 0o700)
            self.assertEqual((root / "operation").read_text(), "fixture-attempt")
            self.assertEqual((root / "auth").stat().st_mode & 0o777, 0o600)
            return process
        renew = Mock()
        with patch.object(subprocess, "Popen", side_effect=create):
            run_goose("fixture-attempt", {"auth": "synthetic-writer"}, renew)
        self.assertFalse(paths[0].exists())
        renew.assert_called_once()

    def test_lost_fence_stops_child_before_credentials_disappear(self):
        process = Mock(pid=12345)
        process.wait.side_effect = [subprocess.TimeoutExpired("fixture", 2), 0]
        process.poll.return_value = None
        renew = Mock(side_effect=[None, GateError("fence lost")])
        with patch.object(subprocess, "Popen", return_value=process), patch.object(os, "killpg") as kill:
            with self.assertRaisesRegex(GateError, "fence lost"):
                run_goose("fixture-attempt", {"auth": "synthetic-writer"}, renew)
            kill.assert_called_once_with(12345, signal.SIGTERM)


class ScopedGooseProcess(unittest.TestCase):
    def test_real_child_claims_and_migrates_only_selected_owner(self):
        # Run the actual shell child with local executables, never a database.
        for owner in ("auth", "problem", "submission", "notification"):
            with self.subTest(owner=owner), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                (root / "release.version").write_text("3")
                (root / (owner + ".version")).write_text("4")
                payload = root / "fixture.sql"
                payload.write_text("-- fixture")
                digest = hashlib.sha256(payload.read_bytes()).hexdigest()
                (root / "sha256sums").write_text(digest + "  fixture.sql\n")
                ca = root / "ca.crt"
                ca.touch()
                log = root / "calls"
                binary = root / "bin"
                binary.mkdir()
                (binary / "psql").write_text("#!/bin/sh\nset -eu\n"
                    'test "$PGPASSWORD" = synthetic-private\n'
                    'test -z "${PGOPTIONS:-}"\n'
                    'read -r claim\n'
                    'test "$claim" = "SELECT astra_control.claim(:\'attempt\'::uuid);"\n'
                    'printf "claim %s %s\\n" "$PGDATABASE" "$PGUSER" >> "$FIXTURE_LOG"\n')
                (binary / "goose").write_text("#!/bin/sh\nset -eu\n"
                    'if [ "$1" = -version ]; then echo "goose version: v3.30.0"; exit; fi\n'
                    'test "$PGPASSWORD" = synthetic-private\n'
                    'printf "goose %s %s %s\\n" "$PGDATABASE" "$PGOPTIONS" "$*" >> "$FIXTURE_LOG"\n')
                for path in binary.iterdir():
                    path.chmod(0o700)
                script = module["SCOPED_GOOSE"].replace("/migrations", str(root)).replace(
                    "/run/astra/pg-ca/ca.crt", str(ca))
                attempt = str(uuid.uuid4())
                with patch.dict(os.environ, PATH=str(binary) + ":" + os.environ["PATH"],
                                FIXTURE_LOG=str(log)), patch.dict(run_goose.__globals__, SCOPED_GOOSE=script):
                    run_goose(attempt, {owner: "synthetic-private"}, Mock())
                lines = log.read_text().splitlines()
                self.assertEqual(len(lines), 2)
                self.assertEqual(lines[0], f"claim {owner}_db {owner}_m_{attempt.replace('-', '')}")
                self.assertIn(f"role={owner}_owner", lines[1])
                self.assertIn("lock_timeout=3s -c statement_timeout=60s", lines[1])
                self.assertTrue(lines[1].endswith(f"postgres dbname={owner}_db up-to 4"))

    def test_invalid_owner_never_creates_credentials_or_child(self):
        with patch.object(subprocess, "Popen") as process:
            for passwords in ({}, {"../escape": "fixture"}):
                with self.assertRaises(GateError):
                    run_goose("fixture", passwords, Mock())
            process.assert_not_called()


class ScopedCoordinator(unittest.TestCase):
    def setUp(self):
        from coordinator import reconcile
        self.reconcile = reconcile
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.package = Path(self.temporary.name)
        self.owners = ("auth", "problem", "submission", "notification")
        self.files = {}
        for owner in self.owners:
            (self.package / owner).mkdir()
            (self.package / (owner + ".version")).write_text("1")
            for version in (0, 1):
                (self.package / f"{owner}.{version}.catalog").write_text("a" * 64)
            path = self.package / owner / "00001_fixture.sql"
            path.write_text("-- fixture\n")
            self.files[str(path.relative_to(self.package))] = hashlib.sha256(path.read_bytes()).hexdigest()
        self.targets = dict.fromkeys(self.owners, 1)
        self.operation = dict(id=str(uuid.uuid4()), contract_version=3, action="deploy",
            deadline=(datetime.now(timezone.utc) + timedelta(minutes=5)).isoformat(),
            recovery_point="fixture", system_id="12345", migration_files=self.files,
            target_versions=self.targets, rollback_versions=self.targets)
        self.events = []
        self.connections = {}
        self.versions = dict(self.targets)
        self.fault = None

    def session(self, owner):
        self.events.append(("open", owner))
        connection = Mock()
        def preflight(*_):
            self.events.append(("preflight", owner))
            if self.fault == ("preflight", owner):
                raise GateError("fixture lock/target/fence refusal")
        def inspect(*_):
            self.events.append(("inspect", owner))
            if self.fault == ("inspect", owner):
                raise GateError("fixture history/catalog/owner refusal")
            return self.versions[owner]
        def verify_files(*_):
            self.events.append(("hash", owner))
            if self.fault == ("hash", owner):
                raise GateError("fixture hash refusal")
        def query(sql):
            self.events.append(("sql", owner, sql))
            if sql == "SELECT astra_control.practice_status()":
                self.assertEqual(owner, "submission")
                return next(self.practice_states)
        connection.preflight.side_effect = preflight
        connection.inspect.side_effect = inspect
        connection.verify_files.side_effect = verify_files
        connection.query.side_effect = query
        self.connections[owner] = connection
        return connection

    def before(self, changed, before, targets):
        self.events.append(("quiesce", changed))
        for owner in before:
            self.assertIn(("hash", owner), self.events)
            self.connections[owner].close.assert_not_called()
        self.assertEqual(targets, {owner: self.targets[owner] for owner in before})

    def goose(self, attempt, passwords, renew):
        # Copy before the coordinator erases the credential dictionary.
        self.events.append(("goose", tuple(passwords)))
        renew()
        self.versions.update({owner: self.targets[owner] for owner in passwords})

    def invoke(self, owners, **kwargs):
        return self.reconcile(self.operation, self.package, self.goose,
            lambda: datetime.now(timezone.utc) + timedelta(seconds=20),
            session=self.session, owners=owners, before_migrate=self.before, **kwargs)

    def learning_fixture(self, version, *statuses, premium=False, activity=False):
        self.operation["contract_version"] = 5
        self.practice_states = iter(statuses)
        inventory = {"contest": 2, "learning": 2, "submission": 3}
        if premium:
            self.operation["contract_version"] = 6
            inventory.update(problem=12, submission=4)
        if activity:
            self.operation["contract_version"] = 7
            inventory.update(problem=13, submission=4, learning=3)
        self.package_fixture(inventory)
        self.versions["submission"] = version

    def package_fixture(self, inventory):
        for owner, target in inventory.items():
            self.targets[owner] = self.versions[owner] = target
            (self.package / owner).mkdir(exist_ok=True)
            (self.package / (owner + ".version")).write_text(str(target))
            for v in range(target + 1):
                (self.package / f"{owner}.{v}.catalog").write_text("a" * 64)
                if v:
                    path = self.package / owner / f"{v:05d}_fixture.sql"
                    path.write_text("-- fixture\n")
                    self.files[str(path.relative_to(self.package))] = hashlib.sha256(path.read_bytes()).hexdigest()

    def social_fixture(self):
        self.learning_fixture(4, "ready", "ready", "ready", activity=True)
        self.operation["contract_version"] = 8
        self.package_fixture(dict(auth=5, notification=7, contest=3))

    def community_fixture(self):
        self.social_fixture()
        self.operation["contract_version"] = 9
        self.package_fixture(dict(notification=8, discussion=1))

    def reference_fixture(self):
        self.community_fixture()
        self.operation["contract_version"] = 10
        self.package_fixture(dict(problem=14))

    def test_design_upgrades_only_retained_owners(self):
        self.reference_fixture()
        self.operation["contract_version"] = 14
        self.package_fixture(dict(problem=15, auth=8, notification=11, analytics=1, learning=4))
        self.versions.update(notification=9, learning=3)
        self.practice_states = iter(["ready"] * 8)
        for owners, changed in ((("notification",), "notification"),
                                (("problem", "submission", "learning"), "learning")):
            self.events.clear()
            self.invoke(owners)
            self.assertEqual([e for e in self.events if e[0] == "goose"], [("goose", (changed,))])
            self.events.clear()
            self.invoke(owners)
            self.assertFalse(any(e[0] == "goose" for e in self.events))

    def test_bootstrap_requires_exact_empty_s1_inventory(self):
        self.reference_fixture()
        self.operation.update(contract_version=14, action="bootstrap", slot="s1")
        self.package_fixture(dict(problem=15, auth=8, notification=11, analytics=1, learning=4))
        owners = tuple(self.targets)
        self.versions = dict.fromkeys(owners, 0)
        with self.assertRaises(GateError):
            self.invoke(("notification",))
        self.operation["slot"] = "s2"
        with self.assertRaises(GateError):
            self.invoke(owners)
        self.operation["slot"] = "s1"
        self.versions["auth"] = 1
        with self.assertRaises(GateError):
            self.invoke(owners)
        self.versions["auth"] = 0
        self.assertFalse(any(e[0] == "goose" for e in self.events))
        self.practice_states = iter(["ready"])
        self.invoke(owners)
        self.assertEqual(self.versions, self.targets)
        with self.assertRaises(GateError):
            self.invoke(owners)

    def test_design_refuses_legacy_and_synthetic_heads(self):
        self.reference_fixture()
        self.operation["contract_version"] = 14
        self.package_fixture(dict(problem=15, auth=8, notification=11, analytics=1, learning=4))
        for version in (8, 10, 12):
            self.versions["notification"] = version
            with self.assertRaises(GateError):
                self.invoke(("notification",))
        self.assertFalse(any(e[0] in ("goose", "quiesce") for e in self.events))

    def test_analytics_scope_and_retry(self):
        self.reference_fixture()
        self.operation["contract_version"] = 13
        self.package_fixture(dict(problem=15, auth=8, notification=9, analytics=1))
        for version in (5, 6, 7):
            self.versions["auth"] = version
            self.invoke(("auth",))
            self.assertEqual(self.versions["auth"], 8)
        self.events.clear()
        self.versions["analytics"] = 0
        self.invoke(("analytics",))
        self.assertEqual([e for e in self.events if e[0] == "goose"], [("goose", ("analytics",))])
        self.events.clear()
        self.invoke(("analytics",))
        self.assertFalse(any(e[0] == "goose" for e in self.events))

    def test_notices_scoped_upgrade_and_retry(self):
        self.reference_fixture()
        self.operation["contract_version"] = 12
        self.package_fixture(dict(problem=15, auth=7, notification=9))
        for owner, version in (("notification", 8), ("auth", 5), ("auth", 6)):
            self.versions[owner] = version
            self.events.clear()
            self.invoke((owner,))
            self.assertEqual([e for e in self.events if e[0] == "goose"], [("goose", (owner,))])
            self.events.clear()
            self.invoke((owner,))
            self.assertFalse(any(e[0] == "goose" for e in self.events))

    def test_template_scoped_upgrade_and_retry(self):
        self.reference_fixture()
        self.operation["contract_version"] = 11
        self.package_fixture(dict(problem=15))
        owners = ("problem", "submission", "learning")
        self.versions["problem"] = 14
        self.practice_states = iter(["ready"] * 6)
        self.invoke(owners)
        self.assertEqual([e for e in self.events if e[0] == "goose"], [("goose", ("problem",))])
        self.events.clear()
        self.invoke(owners)
        self.assertFalse(any(e[0] == "goose" for e in self.events))

    def test_reference_scoped_upgrade_and_retry(self):
        self.reference_fixture()
        owners = ("problem", "submission", "learning")
        self.versions["problem"] = 13
        self.practice_states = iter(["ready"] * 6)
        self.invoke(owners)
        self.assertEqual([e for e in self.events if e[0] == "goose"], [("goose", ("problem",))])
        self.events.clear()
        self.invoke(owners)
        self.assertFalse(any(e[0] == "goose" for e in self.events))

    def test_reference_requires_community_and_practice_scope(self):
        self.reference_fixture()
        self.versions.update(problem=12, notification=7, discussion=0)
        for owners in (("problem",), ("problem", "submission", "learning"), ("notification",), ("discussion",)):
            with self.assertRaises(GateError):
                self.invoke(owners)
        self.assertFalse(any(e[0] in ("goose", "quiesce") for e in self.events))

    def test_community_scoped_upgrade_and_retry(self):
        self.community_fixture()
        for owner in ("notification", "discussion"):
            self.versions[owner] -= 1
            self.invoke((owner,))
            self.assertIn(("quiesce", (owner,)), self.events)
            self.assertIn(("goose", (owner,)), self.events)
            self.events.clear()
            self.invoke((owner,))
            self.assertFalse(any(e[0] == "goose" for e in self.events))

    def test_community_refuses_older_or_combined_targets(self):
        self.community_fixture()
        self.versions.update(notification=6, discussion=0)
        for owners in (("notification",), ("notification", "discussion")):
            with self.assertRaises(GateError):
                self.invoke(owners)
        self.assertFalse(any(e[0] in ("goose", "quiesce") for e in self.events))

    def test_social_scoped_upgrade_and_retry(self):
        self.social_fixture()
        for owner in ("auth", "notification", "contest"):
            self.versions[owner] -= 1
            self.invoke((owner,))
            self.assertIn(("goose", (owner,)), self.events)
            self.events.clear()
            self.invoke((owner,))
            self.assertNotIn(("goose", (owner,)), self.events)

    def test_social_rejects_pre_activity_prefix(self):
        self.social_fixture()
        self.versions["problem"] = 12
        with self.assertRaisesRegex(GateError, "v7 activity"):
            self.invoke(("problem", "submission", "learning"))

    def test_activity_scoped_upgrade(self):
        self.learning_fixture(4, "ready", "ready", "ready", activity=True)
        self.versions.update(problem=12, learning=2)
        self.invoke(("problem", "submission", "learning"))
        self.assertIn(("goose", ("problem", "learning")), self.events)

    def test_activity_requires_premium_storage(self):
        self.learning_fixture(3, "ready", activity=True)
        with self.assertRaisesRegex(GateError, "v6 Premium"):
            self.invoke(("problem", "submission", "learning"))

    def test_activity_requires_drain(self):
        self.learning_fixture(4, "ready", "busy", activity=True)
        self.versions.update(problem=12, learning=2)
        with self.assertRaisesRegex(GateError, "drain"):
            self.invoke(("problem", "submission", "learning"))

    def test_premium_upgrade_from_adopted_registry(self):
        self.learning_fixture(3, "ready", "ready", "ready", premium=True)
        self.versions["problem"] = 10
        self.invoke(("problem", "submission", "learning"))
        self.assertIn(("goose", ("problem", "submission")), self.events)

    def test_premium_legacy_before_quiescence_rejected(self):
        self.learning_fixture(3, "legacy", premium=True)
        with self.assertRaisesRegex(GateError, "v5 Practice"):
            self.invoke(("problem", "submission", "learning"))
        self.assertFalse(any(e[0] in ("quiesce", "goose") for e in self.events))

    def test_premium_rechecks_after_quiescence(self):
        for status in ("legacy", "busy"):
            with self.subTest(status=status):
                self.learning_fixture(3, "ready", status, premium=True)
                with self.assertRaisesRegex(GateError, "drain"):
                    self.invoke(("problem", "submission", "learning"))
                self.assertFalse(any(e[0] == "goose" or "prepare(" in str(e) for e in self.events))

    def test_premium_restart_without_schema_change(self):
        self.learning_fixture(4, "busy", premium=True)
        self.invoke(("problem", "submission", "learning"))
        self.assertFalse(any(e[0] in ("quiesce", "goose") for e in self.events))

    def test_learning_restart_after_goose_before_registry(self):
        self.learning_fixture(3, "legacy", "legacy", "ready")
        self.invoke(("problem", "submission", "learning"))
        self.assertIn(("quiesce", ("submission",)), self.events)
        self.assertIn(("goose", ("submission",)), self.events)

    def test_learning_refuses_busy_verdicts_before_any_writer(self):
        self.learning_fixture(2, "busy")
        self.versions["learning"] = 0
        with self.assertRaisesRegex(GateError, "drain"):
            self.invoke(("problem", "submission", "learning"))
        self.assertFalse(any(e[0] == "goose" or "prepare(" in str(e) for e in self.events))

    def test_learning_refuses_incomplete_postcondition(self):
        self.learning_fixture(2, "legacy", "legacy")
        with self.assertRaisesRegex(GateError, "incomplete practice"):
            self.invoke(("problem", "submission", "learning"))
        self.assertFalse(any("allow_runtime" in str(e) for e in self.events))

    def test_learning_healthy_restart_during_v2_traffic(self):
        self.learning_fixture(3, "busy")
        self.invoke(("problem", "submission", "learning"))
        self.assertFalse(any(e[0] in ("quiesce", "goose") for e in self.events))

    def test_notification_failure_cannot_block_core_and_only_upgrade_gets_writer(self):
        self.versions["problem"] = 0
        self.fault = ("preflight", "notification")
        self.assertEqual(self.invoke(self.owners[:3]), {owner: 1 for owner in self.owners[:3]})
        self.assertEqual(set(self.connections), set(self.owners[:3]))
        self.assertIn(("quiesce", ("problem",)), self.events)
        self.assertIn(("goose", ("problem",)), self.events)
        for owner, conn in self.connections.items():
            conn.close.assert_called_once()
            sql = [c.args[0] for c in conn.query.call_args_list]
            self.assertTrue(any("allow_runtime()" in statement for statement in sql))
            self.assertEqual(any("prepare(" in statement for statement in sql), owner == "problem")
            self.assertEqual(any("record_file(" in statement for statement in sql), owner == "problem")
            self.assertEqual(any("finish(" in statement for statement in sql), owner == "problem")
            self.assertEqual(conn.verify_files.call_count, 2)

    def test_unchanged_schemas_reconcile_grants_without_quiescence_or_writers(self):
        self.invoke(self.owners)
        self.assertFalse(any(event[0] in ("quiesce", "goose") for event in self.events))
        for conn in self.connections.values():
            conn.query.assert_called_once_with("SELECT astra_control.allow_runtime()")
            conn.preflight.assert_called_once_with("12345", None)
            conn.verify_files.assert_called_once()
            conn.close.assert_called_once()

    def test_optional_notification_does_not_open_core_sessions(self):
        self.versions["notification"] = 0
        self.fault = ("preflight", "auth")
        self.assertEqual(self.invoke(("notification",)), {"notification": 1})
        self.assertEqual(set(self.connections), {"notification"})
        self.assertIn(("goose", ("notification",)), self.events)

    def test_all_preflight_invariants_must_pass_before_quiesce(self):
        for stage in ("preflight", "inspect", "hash"):
            with self.subTest(stage=stage):
                self.events.clear()
                self.connections.clear()
                self.versions["auth"] = 0
                self.fault = (stage, "submission")
                with self.assertRaises(GateError):
                    self.invoke(self.owners[:3])
                self.assertFalse(any(e[0] in ("quiesce", "goose", "sql") for e in self.events))
                for conn in self.connections.values():
                    conn.close.assert_called_once()

    def test_quiescence_failure_never_prepares_writer(self):
        self.versions["notification"] = 0
        self.before = Mock(side_effect=GateError("Pods remain"))
        with self.assertRaisesRegex(GateError, "Pods remain"):
            self.invoke(("notification",))
        self.assertFalse(any(e[0] in ("sql", "goose") for e in self.events))

    def test_invalid_subset_and_old_target_fail_before_any_session(self):
        for owners in ((), ("unknown",), ("auth", "auth")):
            with self.assertRaises(GateError):
                self.invoke(owners)
        self.assertEqual(self.connections, {})
        self.operation["target_versions"] = dict(self.targets, auth=0)
        with self.assertRaises(GateError):
            self.invoke(("auth",))
        self.assertEqual(self.connections, {})

    def test_scoped_full_package_hash_validation_still_precedes_sessions(self):
        (self.package / "notification/00001_fixture.sql").write_text("-- tampered")
        with self.assertRaisesRegex(GateError, "approved bundle"):
            self.invoke(self.owners[:3])
        self.assertEqual(self.connections, {})

    def test_actual_history_ahead_of_image_is_refused_before_quiescence(self):
        from coordinator import Session
        conn = Session.__new__(Session)
        conn.owner = "notification"
        conn.preflight = Mock()
        conn.close = Mock()
        conn.verify_files = Mock()
        conn.query = Mock(return_value=json.dumps([[0, True], [1, True], [2, True]]))
        before = Mock()
        with self.assertRaisesRegex(GateError, "unexpected migration history"):
            self.reconcile(self.operation, self.package, self.goose,
                lambda: datetime.now(timezone.utc) + timedelta(seconds=20),
                session=lambda _: conn, owners=("notification",), before_migrate=before)
        before.assert_not_called()
        conn.verify_files.assert_not_called()
        conn.close.assert_called_once()
        self.assertFalse(self.events)

    def test_writer_failure_seals_only_prepared_owner_and_retains_fence(self):
        self.versions["notification"] = 0
        self.goose = Mock(side_effect=GateError("Goose failed"))
        with self.assertRaisesRegex(GateError, "Goose failed"):
            self.invoke(("notification",))
        sql = [c.args[0] for c in self.connections["notification"].query.call_args_list]
        self.assertTrue(any("prepare(" in statement for statement in sql))
        self.assertTrue(any("seal(" in statement for statement in sql))
        self.assertFalse(any("finish(" in statement or "allow_runtime()" in statement for statement in sql))

    def test_main_passes_validated_scope_and_locked_plan_to_quiescence(self):
        (self.package / "release.version").write_text("3")
        (self.package / "sha256sums").write_text("\n".join(
            digest + "  " + name for name, digest in self.files.items()))
        system_id = self.package / "system_id"
        system_id.write_text("12345")
        main = module["main"]
        def path(value):
            return self.package if value == "/migrations" else system_id
        def reconcile(*args, **kwargs):
            self.assertEqual(kwargs["owners"], ("notification",))
            self.assertTrue(callable(kwargs.pop("session")))
            return self.reconcile(*args, session=self.session, **kwargs)
        self.versions["notification"] = 0
        def quiescence(**kwargs):
            self.assertEqual(kwargs["owners"], ("notification",))
            self.assertIn(("hash", "notification"), self.events)
            self.connections["notification"].close.assert_not_called()
            kwargs["first_notification_install"]()
            self.events.append(("quiesce", kwargs["owners"]))
        with patch.dict(main.__globals__, Path=path, reconcile=reconcile,
                        run_goose=self.goose, quiesce=quiescence), patch.dict(os.environ,
                        ASTRA_RELEASE_SOURCE="a" * 40, ASTRA_RELEASE_FORMAT=module["profiles"].artifact(3),
                        ASTRA_MIGRATION_SCOPE="notification", ASTRA_POD_UID=self.operation["id"]), \
                patch.object(signal, "signal"), patch("builtins.print"):
            main()
        self.assertIn(("goose", ("notification",)), self.events)
        self.assertLess(self.events.index(("quiesce", ("notification",))),
                        self.events.index(("goose", ("notification",))))

    def test_legacy_call_retains_all_owner_writer_contract(self):
        self.versions["auth"] = 0
        self.reconcile(self.operation, self.package, self.goose,
            lambda: datetime.now(timezone.utc) + timedelta(seconds=20), session=self.session)
        self.assertIn(("goose", self.owners), self.events)



if __name__ == "__main__":
    unittest.main()
