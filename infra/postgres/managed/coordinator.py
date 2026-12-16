"""App-host PostgreSQL gate for a verified release. Each lock uses a dedicated session."""

import base64
from contextlib import ExitStack
from datetime import datetime, timedelta, timezone
import hashlib
import hmac
import json
from pathlib import Path
import re
import secrets
import subprocess
import threading
import uuid
import sys
_profile_path=Path(__file__).resolve().parent.parent.parent/"azure/lifecycle"
if _profile_path.is_dir():sys.path.insert(0,str(_profile_path))
import release_profile as profiles


OWNERS = ("auth", "problem", "submission")
CATALOG = Path(__file__).with_name("catalog.sql").read_text()
NOTIFICATION_CATALOG=Path(__file__).with_name("notification-catalog.sql").read_text()


class GateError(RuntimeError):
    pass


class ControlTransportError(GateError):
    """Connection transport failed. Never replay a coordinator operation."""


class ForwardRequired(GateError):
    def __init__(self, versions):
        super().__init__("writers reconciled; separate forward deployment required")
        self.versions = versions


def password_verifier(password):
    # Run-specific passwords are random ASCII. Send only the verifier to SQL.
    encode = lambda value: base64.b64encode(value).decode("ascii")
    salt = secrets.token_bytes(16)
    salted = hashlib.pbkdf2_hmac("sha256", password.encode("ascii"), salt, 4096)
    stored = hashlib.sha256(hmac.digest(salted, b"Client Key", "sha256")).digest()
    server = hmac.digest(salted, b"Server Key", "sha256")
    return f"SCRAM-SHA-256$4096:{encode(salt)}${encode(stored)}:{encode(server)}"


def control_error_class(line):
    # Never return libpq text. It can contain credentials, SQL and addresses.
    for category, markers in (
        ("service-file", (b"service file", b"service definition", b"service configuration", b"definition of service")),
        ("dns", (b"could not translate host name", b"could not resolve host")),
        ("tls", (b"certificate", b"ssl error", b"ssl connection", b"private key")),
        ("authentication", (b"authentication failed", b"no password supplied", b"pg_hba.conf")),
        ("authorization", (b"permission denied", b"must be owner")),
        ("transport", (b"connection refused", b"timeout expired", b"unreachable", b"connection reset")),
        ("identity", (b"could not look up local user", b"could not get user name")),
        ("sql", (b"fatal:", b"syntax error")),
    ):
        if any(marker in line for marker in markers):
            return category
    return "sql" if line.startswith(b"error:") else "unknown"


class Session:
    _reader = None
    _failure = "unknown"

    def __init__(self, owner):
        # libpq service definitions are installed by the protected secret loader.
        self.child = subprocess.Popen(
            ["psql", "-XqAt", "-v", "ON_ERROR_STOP=1", f"service=astra_fence_{owner}"+(" sslmode=verify-full sslrootcert=/etc/astracode/postgres-ca.crt" if owner in ("notification","contest","learning") else "")],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            bufsize=1,
        )
        self.owner = owner
        self._reader = threading.Thread(target=self._drain_errors, daemon=True)
        self._reader.start()

    def _drain_errors(self):
        # Drain concurrently so large diagnostics cannot block psql's stdout.
        # Bound each read even when the server emits no newline.
        with self.child.stderr as errors:
            while line := errors.buffer.readline(4096):
                if self._failure in ("unknown", "sql"):
                    category = control_error_class(line.lower())
                    if category != "unknown":
                        self._failure = category

    def _failed(self):
        if self._reader is not None:
            self._reader.join(timeout=1)
        error = ControlTransportError if self._failure == "transport" else GateError
        raise error(f"{self.owner} control session failed ({self._failure})")

    def close(self):
        try:
            self.child.stdin.close()
        except BrokenPipeError:
            pass
        try:
            self.child.wait(3)
        except subprocess.TimeoutExpired:
            self.child.kill()
            self.child.wait()
        self.child.stdout.close()
        if self._reader is not None:
            self._reader.join(timeout=1)

    def query(self, query):
        terminator = secrets.token_hex(20)
        try:
            self.child.stdin.write(
                query.rstrip().rstrip(";") + ";\n\\echo " + terminator + "\n"
            )
            self.child.stdin.flush()
        except BrokenPipeError:
            self._failed()
        rows = []
        for line in self.child.stdout:
            if line.rstrip() == terminator:
                return "\n".join(rows)
            rows.append(line.rstrip())
        self._failed()

    def preflight(self, cluster, prior=None):
        result = self.query(
            """SET statement_timeout='15s'; SET lock_timeout='3s';
            SELECT json_build_array(current_database(),astra_control.target_id(),
                pg_has_role(current_user,'astra_fencer','MEMBER'),
                pg_try_advisory_lock(17421,1),
                (SELECT operation::text FROM astra_control.migration_fence))"""
        )
        database, target, authorized, acquired, marker = json.loads(result)
        if [database, target, authorized, acquired] != [
            self.owner + "_db",
            cluster,
            True,
            True,
        ] or (marker is not None and marker != prior):
            raise GateError(
                f"{self.owner} target, authority, lock or operation marker mismatch"
            )
        return marker

    def verify_files(self, files, applied):
        rows = json.loads(
            self.query(
                "SELECT coalesce(json_object_agg(filename,sha256),'{}'::json) "
                "FROM astra_control.migration_files"
            )
        )
        if any(files.get(name) != value for name, value in rows.items()) or any(
            name not in rows for name in sorted(files)[:applied]
        ):
            raise GateError(
                f"{self.owner} release differs from recorded migration files"
            )

    def inspect(self, prefixes):
        ledger = json.loads(self.query("SELECT astra_control.history()"))
        version = len(ledger) - 1 if ledger else 0
        expected = [[i, True] for i in range(version + 1)] if ledger else []
        if (
            ledger != expected
            or (ledger and version == 0)
            or str(version) not in prefixes
        ):
            raise GateError(f"{self.owner} unexpected migration history")
        if self.query(NOTIFICATION_CATALOG if self.owner in ("notification", "contest", "learning", "discussion", "analytics") else CATALOG) != prefixes[str(version)]:
            raise GateError(f"{self.owner} schema drift at version {version}")
        expected_owner = self.owner + "_owner"
        if (
            self.query(
                f"""SELECT NOT EXISTS (SELECT FROM pg_class WHERE relnamespace='public'::regnamespace
                           AND pg_get_userbyid(relowner)<>'{expected_owner}')"""
            )
            != "t"
        ):
            raise GateError(f"{self.owner} has unexpected object owner")
        if self.owner in ("notification", "contest", "learning", "discussion", "analytics") and self.query(
            f"SELECT NOT EXISTS(SELECT FROM pg_proc WHERE pronamespace='public'::regnamespace AND pg_get_userbyid(proowner)<>'{expected_owner}')"
        ) != "t":
            raise GateError(f"{self.owner} function owner differs")
        return version


def inspect_package(root, expected_files, contract_version=1):
    """root is the verified immutable migration image's extracted /migrations."""
    owners=profiles.owners(contract_version)
    result = {}
    for owner in owners:
        target = int((root / (owner + ".version")).read_text())
        if target < 1:
            raise GateError("empty migration package")
        files = sorted((root / owner).glob("*.sql"))
        if len(files) != target:
            raise GateError("migration sequence differs from its target")
        for i, file in enumerate(files, 1):
            name = owner + "/" + file.name
            if not re.fullmatch(f"{i:05d}_[a-z0-9_]+[.]sql", file.name):
                raise GateError("unexpected migration name or sequence")
            if hashlib.sha256(file.read_bytes()).hexdigest() != expected_files.get(
                name
            ):
                raise GateError("migration file differs from approved bundle")
        prefixes = {
            str(i): (root / f"{owner}.{i}.catalog").read_text().strip()
            for i in range(target + 1)
        }
        if not all(re.fullmatch("[0-9a-f]{64}", value) for value in prefixes.values()):
            raise GateError("invalid packaged catalog fingerprint")
        result[owner] = prefixes
    if set(expected_files) != {
        str(path.relative_to(root))
        for owner in owners
        for path in (root / owner).glob("*.sql")
    }:
        raise GateError("incomplete or extra migration hashes")
    return result


def reconcile(
    operation, package, run_job, assert_lease, *, session=Session, erase_attempt=None,
    owners=None, before_migrate=None
):
    """run_job binds the one-use passwords to the guarded Job and waits for every child to exit.
    assert_lease revalidates the authorized operation, node epochs and deadline.
    Recovery of a retained marker is a separate protected action.
    owners selects sessions from the validated package inventory; omitted preserves
    the legacy all-owner writer contract. With owners, only upgrades get writers.
    before_migrate(changed, before, targets) runs after all selected preflights,
    while their locks remain held, before preparing any writer credentials.
    """
    inventory = profiles.owners(operation)
    scoped = owners is not None
    if scoped:
        owners = tuple(owners)
        if not owners or len(set(owners)) != len(owners) or not set(owners) <= set(inventory):
            raise GateError("invalid migration owner selection")
        owners = tuple(owner for owner in inventory if owner in owners)
    else:
        owners = inventory
    attempt = str(uuid.UUID(operation["id"]))
    deadline = datetime.fromisoformat(operation["deadline"])
    if deadline.tzinfo is None or not (
        0 < (deadline - datetime.now(timezone.utc)).total_seconds() <= 600
    ):
        raise GateError("missing or expired operation deadline")
    if not operation.get("recovery_point") or not re.fullmatch(
        "[0-9]+", operation["system_id"]
    ):
        raise GateError("missing target or reviewed recovery point")
    prefixes = inspect_package(Path(package), operation["migration_files"],profiles.version(operation))
    package_targets = {owner: len(prefixes[owner]) - 1 for owner in inventory}
    targets = {owner: package_targets[owner] for owner in owners}
    if (
        operation["rollback_versions"] != package_targets
        or operation["target_versions"] != package_targets
    ):
        raise GateError("release or verified rollback schema mismatch")
    with ExitStack() as cleanup:
        sessions = {}
        before = {}
        markers = {}
        recovery = operation.get("reconcile_attempt")
        if recovery is not None:
            recovery = str(uuid.UUID(recovery))
            if (
                operation["action"] != "recover"
                or recovery == attempt
                or not operation.get("prior_job_exit_verified")
            ):
                raise GateError(
                    "separate recovery approval and confirmed old Job termination required"
                )
        by_owner = {
            owner: {
                name.split("/")[1]: value
                for name, value in operation["migration_files"].items()
                if name.startswith(owner + "/")
            }
            for owner in owners
        }
        for owner in owners:
            assert_lease()
            conn = session(owner)
            cleanup.callback(conn.close)
            markers[owner] = conn.preflight(operation["system_id"], recovery)
            sessions[owner] = conn
            before[owner] = conn.inspect(prefixes[owner])
            conn.verify_files(by_owner[owner], before[owner])
        profile = profiles.version(operation)
        practice = profile in (5, 6, 7, 8, 9, 10, 11, 12, 13, 14) and "submission" in sessions
        def practice_status():
            status = sessions["submission"].query("SELECT astra_control.practice_status()")
            if status not in ("ready", "legacy", "busy"):
                raise GateError("incompatible or undrained retained verdict registry")
            return status

        # S1 provisioning is an explicit, all-owner operation before application
        # admission. Never infer it from an absent table or a partial upgrade.
        initial = operation["action"] == "bootstrap"
        if initial and (profile != 14 or operation.get("slot") != "s1" or not scoped
                        or set(owners) != set(inventory) or before_migrate is None
                        or recovery or any(markers.values()) or any(before.values())):
            raise GateError("bootstrap requires all pristine S1 owners under lock")
        if profile in (9, 10, 11, 12, 13, 14):
            baseline = {"auth": 5, "contest": 3, "notification": 7, "learning": 3, "problem": 13, "submission": 4, "discussion": 0}
            expected = dict(baseline, notification=8, discussion=1)
            if profile in (10, 11, 12, 13, 14):
                baseline = expected
                expected = dict(baseline, problem=14)
            if profile in (11, 12, 13, 14):
                baseline = expected
                expected = dict(baseline, problem=15)
            if profile in (12, 13, 14):
                baseline = expected
                expected = dict(baseline, auth=7, notification=9)
            groups = [{"auth"}, {"notification"}, {"contest"}, {"discussion"}, {"problem", "submission", "learning"}]
            if profile in (13, 14):
                # Auth and Notification can advance from v11 in the same coordinated release.
                groups.append({"analytics"})
                baseline["analytics"] = 0
                expected["analytics"] = 1
                expected["auth"] = 8
            if profile == 14:
                baseline = expected
                expected = dict(baseline, learning=4, notification=11)
            if initial and targets != expected:
                raise GateError("unexpected S1 bootstrap heads")
            if not initial and (not scoped or set(sessions) not in groups
                    or targets != {k: expected[k] for k in sessions}
                    or any(before[k] not in (baseline[k], expected[k])
                           and not (profile == 13 and k == "auth" and before[k] == 7)
                           and not (profile in (12, 13) and k == "auth" and before[k] == 6)
                           for k in sessions)
                    or (practice and practice_status() != "ready")):
                raise GateError("Invalid scoped Community or coding reference migration baseline")
        if profile == 8:
            baseline = {"auth": 4, "contest": 2, "notification": 6, "learning": 3, "problem": 13, "submission": 4}
            expected = dict(baseline, auth=5, contest=3, notification=7)
            if (not scoped or set(sessions) not in ({"auth"}, {"notification"}, {"contest"}, {"problem", "submission", "learning"})
                    or targets != {k: expected[k] for k in sessions}
                    or any(before[k] not in (baseline[k], expected[k]) for k in sessions)
                    or (practice and practice_status() == "legacy")):
                raise GateError("Social requires the scoped v7 activity baseline")
        if profile == 7 and practice:
            if (not scoped or set(sessions) != {"problem", "submission", "learning"}
                    or before["problem"] not in (12, 13) or before["submission"] != 4
                    or before["learning"] not in (2, 3)
                    or targets != {"problem": 13, "submission": 4, "learning": 3}
                    or practice_status() == "legacy"):
                raise GateError("Activity requires the scoped v6 Premium baseline")
        if profile == 6 and practice:
            if (not scoped or set(sessions) != {"problem", "submission", "learning"}
                    or before["problem"] not in (10, 11, 12) or before["submission"] not in (3, 4)
                    or before["learning"] != 2
                    or targets != {"problem": 12, "submission": 4, "learning": 2}
                    or practice_status() == "legacy"):
                raise GateError("Premium requires the scoped v5 Practice History baseline")

        # A process can die between the two durable owner transactions.
        # The ledger alone cannot prove registry adoption.
        transition = profile == 5 and practice and before["submission"] == 3 and practice_status() == "legacy"
        if recovery:
            # A protected recovery names the interrupted operation and the
            # expected live prefixes. Check all owners before clearing any.
            if before != operation.get("observed_versions"):
                raise GateError("observed histories differ from the recovery approval")
            for owner, marker in markers.items():
                if marker:
                    assert_lease()
                    sessions[owner].query(f"SELECT astra_control.seal('{marker}')")
            for owner, marker in markers.items():
                if marker:
                    assert_lease()
                    sessions[owner].query(f"SELECT astra_control.finish('{marker}')")
            # Only clear retained credentials after every owner is fenced and
            # its marker reconciled. The loader conditionally clears this exact
            # attempt, so an old recovery cannot erase a newer Job's Secret.
            assert_lease()
            if erase_attempt is not None:
                erase_attempt(recovery)
            if before != targets or transition:
                raise ForwardRequired(before)
        if before == targets and not transition:
            # No Goose is needed, but source-correct managed grants still are.
            for conn in sessions.values():
                assert_lease()
                conn.query("SELECT astra_control.allow_runtime()")
            return before
        if operation["action"] != "deploy" and not initial:
            raise GateError("rollback or restart would require schema changes")
        changed = tuple(owner for owner in owners if before[owner] < targets[owner]
                        or (transition and owner == "submission"))
        if practice and not initial and (not scoped or before["submission"] < 2 or before_migrate is None):
            raise GateError("Learning requires the scoped, retained Contest upgrade")
        if before_migrate is not None:
            assert_lease()
            before_migrate(changed, dict(before), dict(targets))
            assert_lease()
        if practice and not initial and practice_status() not in (("ready",) if profile in (6, 7, 8, 9, 10, 11, 12, 13, 14) else ("ready", "legacy")):
            raise GateError("drain attempts, jobs and verdicts before migration")
        passwords = {}
        prepared = []
        try:
            for owner, conn in sessions.items():
                if scoped and owner not in changed:
                    continue
                assert_lease()
                passwords[owner] = secrets.token_hex(32)
                conn.query(
                    f"SELECT astra_control.prepare('{attempt}','{deadline.isoformat()}','{password_verifier(passwords[owner])}')"
                )
                prepared.append(conn)
                for name, value in by_owner[owner].items():
                    conn.query(
                        f"SELECT astra_control.record_file('{attempt}','{name}','{value}')"
                    )

            def renew():
                lease_expires = assert_lease()
                now = datetime.now(timezone.utc)
                if lease_expires is None or lease_expires <= now:
                    raise GateError("protected operation lease expired")
                until = min(lease_expires, deadline, now + timedelta(seconds=15))
                for conn in prepared:
                    conn.query(
                        f"SELECT astra_control.renew('{attempt}','{until.isoformat()}')"
                    )

            renew()
            run_job(attempt, passwords, renew)
            for conn in prepared:
                conn.query(f"SELECT astra_control.seal('{attempt}')")
            for owner, conn in sessions.items():
                assert_lease()
                if conn.inspect(prefixes[owner]) != targets[owner]:
                    raise GateError(f"{owner} failed the post-migration verification")
                conn.verify_files(by_owner[owner], targets[owner])
                if practice and owner == "submission" and practice_status() != "ready":
                    raise GateError("incomplete practice registry upgrade")
            for conn in sessions.values():
                if conn not in prepared:
                    assert_lease()
                    conn.query("SELECT astra_control.allow_runtime()")
            for conn in prepared:
                assert_lease()
                conn.query(
                    f"BEGIN; SELECT astra_control.allow_runtime(); SELECT astra_control.finish('{attempt}'); COMMIT"
                )
        except BaseException:
            # Retain each durable marker on uncertainty. Sealing is idempotent.
            # The DB-side holder check and deadline also survive loss of this process.
            for conn in prepared:
                try:
                    conn.query(f"SELECT astra_control.seal('{attempt}')")
                except (GateError, OSError):
                    pass
            raise
        finally:
            passwords.clear()
        return targets
