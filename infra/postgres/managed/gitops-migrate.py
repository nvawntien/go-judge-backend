"""Finite Argo migration Job: native quiescence plus the existing fenced Goose runner."""

from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import re
import signal
import ssl
import subprocess
import tempfile
import time
from urllib.parse import quote
from urllib.error import HTTPError
from urllib.request import Request, urlopen
import uuid

from coordinator import ControlTransportError, GateError, Session, reconcile
import release_profile as profiles

# Problem metadata is read by Submission admission and Judge testcase loading.
# Conservatively freeze both consumers while the owning schema changes.
OWNER_WORKLOADS = {
    "analytics": {"astracode-app": ("analytics-service",)},
    "discussion": {"astracode-app": ("discussion-service",)},
    "learning": {"astracode-app": ("learning-service",)},
    "auth": {"astracode-app": ("auth-service",)},
    "problem": {"astracode-app": ("problem-service", "submission-service"),
                "astracode-judge": ("judge-worker",)},
    "submission": {"astracode-app": ("submission-service",)},
    "contest": {"astracode-app": ("contest-service", "submission-service", "notification-service")},
    "notification": {"astracode-app": ("notification-service",)},
}


def ready_session(owner, lease):
    # Fresh Pods may start before the PostgreSQL path accepts connections.
    # Probe on the same verified session that will hold the advisory lock.
    # Once handed to the coordinator, never reconnect or replay its queries.
    for delay in (0, 1, 2, 4):
        if delay:
            lease()
            time.sleep(delay)
        lease()
        conn = Session(owner)
        try:
            if conn.query("SELECT 1") != "1":
                raise GateError("unexpected migration readiness result")
            lease()
        except ControlTransportError:
            conn.close()
            if delay == 4:
                raise
            print(f"{owner} control transport unavailable before preflight", flush=True)
        except BaseException:
            conn.close()
            raise
        else:
            return conn


def migration_owners(scope, profile):
    inventory = profiles.owners(profile)
    if scope == "all":
        return inventory
    if scope == "analytics" and "analytics" in inventory:
        return ("analytics",)
    if scope == "discussion" and "discussion" in inventory:
        return ("discussion",)
    if scope == "contest" and "contest" in inventory:
        return ("contest",)
    if scope == "learning" and "learning" in inventory:
        return ("problem", "submission", "learning")
    if scope == "core" and "learning" in inventory:
        return ("auth",)
    if scope == "core":
        return tuple(owner for owner in inventory if owner not in ("notification", "contest", "learning"))
    if scope == "notification" and "notification" in inventory:
        return ("notification",)
    raise GateError("invalid migration scope for release profile")


def api(path, body=None):
    credentials = Path("/run/astra/api")
    request = Request(
        "https://kubernetes.default.svc" + path,
        data=json.dumps(body).encode() if body is not None else None,
        method="PATCH" if body is not None else "GET",
        headers={"Authorization": "Bearer " + (credentials / "token").read_text().strip(),
                 "Content-Type": "application/merge-patch+json"},
    )
    with urlopen(request, context=ssl.create_default_context(cafile=str(credentials / "ca.crt")), timeout=10) as response:
        return json.load(response)


def ready_nodes(request=api):
    nodes = request("/api/v1/nodes")["items"]
    selected = [n for n in nodes if n["metadata"].get("labels", {}).get("astracode.io/node-role") in {"app", "judge"}]
    if (sorted(n["metadata"]["labels"]["astracode.io/node-role"] for n in selected) != ["app", "judge"]
            or not all(any(c["type"] == "Ready" and c["status"] == "True" for c in n.get("status", {}).get("conditions", [])) for n in selected)):
        raise GateError("both retained application and judge nodes must be Ready")


def verify_first_notification_install(package, system_id):
    # A missing Deployment is expected only before the first owning migration.
    # Established schema, retained fence, wrong target or uncertain DB access
    # must still prevent migration, even when the Deployment was deleted.
    connection = Session("notification")
    try:
        connection.preflight(system_id)
        prefixes = {"0": (package / "notification.0.catalog").read_text().strip()}
        if connection.inspect(prefixes) != 0:
            raise GateError("missing established Notification Deployment")
        connection.verify_files({}, 0)
    finally:
        connection.close()


def quiesce(request=api, *, timeout=120, pause=time.sleep, notification=False,
            first_notification_install=None, owners=None):
    if owners is None:
        owners = profiles.owners(3 if notification else 1)
    if len(set(owners)) != len(owners) or not set(owners) <= set(OWNER_WORKLOADS):
        raise GateError("invalid quiescence owner selection")
    applications = {}
    for owner in owners:
        for namespace, names in OWNER_WORKLOADS[owner].items():
            selected = applications.setdefault(namespace, [])
            selected.extend(name for name in names if name not in selected)
    if not applications:
        return
    ready_nodes(request)
    for namespace, names in applications.items():
        for name in names:
            if name == "notification-service":
                try:
                    request(f"/apis/apps/v1/namespaces/{namespace}/deployments/{name}/scale")
                except HTTPError as error:
                    if error.code != 404:
                        error.close()
                        raise
                    try:
                        status = json.load(error)
                    except (ValueError, OSError):
                        raise GateError("uncertain Notification Deployment absence") from error
                    finally:
                        error.close()
                    if (status.get("reason") != "NotFound" or
                            status.get("details") != {"name": name, "group": "apps", "kind": "deployments"}):
                        raise GateError("unverified Notification Deployment absence") from error
                    if first_notification_install is None:
                        raise GateError("unverified missing Notification Deployment") from error
                    first_notification_install()
                    continue
            request(f"/apis/apps/v1/namespaces/{namespace}/deployments/{name}/scale", {"spec": {"replicas": 0}})
    until = time.monotonic() + timeout
    while True:
        remaining = []
        for namespace, names in applications.items():
            selector = quote("app.kubernetes.io/name in (" + ",".join(names) + ")", safe="")
            remaining.extend(request(f"/api/v1/namespaces/{namespace}/pods?labelSelector={selector}")["items"])
        if not remaining:
            ready_nodes(request)
            return
        if time.monotonic() >= until:
            raise GateError("previous application Pods have not terminated; migration remains closed")
        pause(1)


# Same pinned Goose, claim and role boundary as astra-migrate, with only the
# coordinator's selected one-use logins. No credential is passed in argv.
SCOPED_GOOSE = r"""
export PGHOST=postgres.astracode-app.svc PGPORT=5432 PGCONNECT_TIMEOUT=5
export PGSSLMODE=verify-full PGSSLROOTCERT=/run/astra/pg-ca/ca.crt
case "$(cat /migrations/release.version)" in 3|4|5|6|7|8|9|10|11|12|13|14) ;; *) exit 1 ;; esac
[ -r "$PGSSLROOTCERT" ]
cd /migrations
sha256sum -c sha256sums
test "$(goose -version 2>&1)" = 'goose version: v3.30.0'
credentials=$ASTRA_MIGRATION_CREDENTIAL_DIR
attempt=$(cat "$credentials/operation")
printf '%s\n' "$attempt" | grep -Eq '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$'
for owner do
    export PGDATABASE="${owner}_db"
    export PGUSER="${owner}_m_$(printf %s "$attempt" | tr -d '-')"
    PGPASSWORD=$(cat "$credentials/$owner")
    export PGPASSWORD
    unset PGOPTIONS
    psql -Xq --set ON_ERROR_STOP=1 -v attempt="$attempt" <<'SQL'
SELECT astra_control.claim(:'attempt'::uuid);
SQL
    export PGOPTIONS="-c role=${owner}_owner -c search_path=public -c lock_timeout=3s -c statement_timeout=60s"
    if [ "$owner" = submission ] && [ "$(cat release.version)" = 5 ]; then
        current=$(psql -XqAt -v ON_ERROR_STOP=1 -c 'SELECT version_id FROM public.goose_db_version ORDER BY id DESC LIMIT 1')
        case "$current" in
            2) goose -dir /migrations/submission postgres "dbname=$PGDATABASE" up-to 3 ;;
            3) ;; # interrupted after Goose, still needs the fenced transition
            *) exit 1 ;;
        esac
        /usr/local/bin/practice-upgrade
    else
        goose -dir "/migrations/$owner" postgres "dbname=$PGDATABASE" up-to "$(cat "/migrations/$owner.version")"
    fi
done
"""


def run_goose(attempt, passwords, renew):
    selected = tuple(passwords)
    if not selected or not set(selected) <= set(OWNER_WORKLOADS):
        raise GateError("invalid Goose owner selection")
    with tempfile.TemporaryDirectory(prefix="astra-migrate-") as directory:
        root = Path(directory)
        for name, value in dict(passwords, operation=attempt).items():
            path = root / name
            path.write_text(value)
            path.chmod(0o600)
        # Keep the native runner self-contained: the legacy astra-migrate entrypoint
        # intentionally still runs every owner for historical host callers.
        process = subprocess.Popen(["sh", "-ec", SCOPED_GOOSE, "astra-scoped-goose", *selected],
            env=dict(os.environ, ASTRA_MIGRATION_CREDENTIAL_DIR=directory), start_new_session=True)
        try:
            while True:
                renew()
                try:
                    code = process.wait(timeout=2)
                    break
                except subprocess.TimeoutExpired:
                    continue
            if code:
                raise GateError("Goose migration failed; durable fence retained")
        finally:
            if process.poll() is None:
                os.killpg(process.pid, signal.SIGTERM)
                try:
                    process.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    os.killpg(process.pid, signal.SIGKILL)
                    process.wait()


def main():
    deadline = datetime.now(timezone.utc) + timedelta(seconds=540)
    source = os.environ["ASTRA_RELEASE_SOURCE"]
    if not re.fullmatch("[0-9a-f]{40}", source):
        raise GateError("verified release source required")
    package = Path("/migrations")
    profile = profiles.version({"release_format": os.environ["ASTRA_RELEASE_FORMAT"]})
    if int((package / "release.version").read_text()) != profile:
        raise GateError("migration image and verified release formats differ")
    files = {}
    for line in (package / "sha256sums").read_text().splitlines():
        digest, name = line.split(maxsplit=1)
        files[name] = digest
    versions = {owner: int((package / (owner + ".version")).read_text()) for owner in profiles.owners(profile)}
    owners = migration_owners(os.environ.get("ASTRA_MIGRATION_SCOPE", "all"), profile)
    system_id = Path("/run/astra/control/system_id").read_text().strip()

    def lease():
        if datetime.now(timezone.utc) >= deadline:
            raise GateError("migration Job deadline reached")
        return deadline

    def terminated(*_):
        raise GateError("migration Job terminated; durable fence retained")

    signal.signal(signal.SIGTERM, terminated)

    def before_migrate(changed, before, targets):
        print("Verified schema plan:", json.dumps({owner: {"before": before[owner],
              "target": targets[owner]} for owner in before}, sort_keys=True), flush=True)
        print("Quiescing schema upgrade dependencies:", ",".join(changed), flush=True)

        def first_notification_install():
            # The coordinator already checked this exact catalog/history/hash
            # under the same still-held owner lock; never open a competing session.
            if before.get("notification") != 0:
                raise GateError("missing established Notification Deployment")

        if "learning" in owners and set(changed).intersection(("problem", "submission", "learning")):
            # Hold the entire participant set even if only one ledger moves.
            changed = tuple(dict.fromkeys((*changed, "problem", "submission", "learning", "contest")))
        quiesce(owners=changed, first_notification_install=first_notification_install)

    operation = dict(id=str(uuid.UUID(os.environ["ASTRA_POD_UID"])), action="deploy",
        contract_version=profile,
        deadline=deadline.isoformat(), recovery_point=source, system_id=system_id,
        migration_files=files, target_versions=versions, rollback_versions=versions)
    print("Verifying and migrating owning schemas with fenced Goose.", flush=True)
    result = reconcile(operation, package, run_goose, lease,
                       session=lambda owner: ready_session(owner, lease),
                       owners=owners, before_migrate=before_migrate)
    print("Owning schemas verified:", json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    try:
        main()
    except GateError as error:
        raise SystemExit(str(error))
    except Exception:
        # Never print credentials, connection details, SQL or application data.
        raise SystemExit("Managed migration stopped; inspect Job status and retained database fence before retry.")
