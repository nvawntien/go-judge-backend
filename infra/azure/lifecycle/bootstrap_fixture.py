"""One-shot protected staging fixture provisioning; not part of smoke verification."""

import argparse
from datetime import datetime, timezone
import hashlib
import http.client
import json
import os
from pathlib import Path
import pwd
import re
import ssl
import stat
import subprocess
import tempfile
import time
import traceback
from urllib.parse import urlsplit

from node_state import RecoveryRequired

CONFIG = Path("/etc/astracode")
JOURNAL = Path("/srv/astracode/data/activation/deployment.json")


def protected(path):
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK), "rb") as source:
        info = os.fstat(source.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_uid != 0 or info.st_mode & 0o027:
            raise RecoveryRequired("protected operator fixture input required")
        raw = source.read(1024 * 1024 + 1)
    if len(raw) > 1024 * 1024:
        raise RecoveryRequired("oversized fixture input")
    return raw


def current(config, run, slot="s3"):
    if slot not in {"s2", "s3"}:
        raise RecoveryRequired("staging slot required")
    state = json.loads(JOURNAL.read_text())
    op = state["operation"]
    now = datetime.now(timezone.utc)
    if (state.get("tester_open") is not False
            or state["phase"] not in {"starting", "ready"}
            or now >= datetime.fromisoformat(state["expires"])):
        raise RecoveryRequired("fixture bootstrap requires an open staging owner window")
    if not op or op["run"] != run:
        if state["in_flight"]:
            raise RecoveryRequired("another operation owns the environment")
        return False
    if op["phase"] == "approved" and state["in_flight"] is None:
        return False
    if (op["request"]["environment"] != slot or op["phase"] != "running"
            or op["request"]["release"] != config["release"]
            or op["sources"].get(config["release"]) != config["source"]
            or state["in_flight"] != op["request"]["id"]
            or now >= datetime.fromisoformat(op["request"]["deadline"])):
        raise RecoveryRequired("fixture bootstrap requires its current approved staging operation")
    return True


class APIStatus(RecoveryRequired):
    def __init__(self, code):
        super().__init__("fixture API refused HTTP " + str(code))
        self.code = code


class Client:
    def __init__(self, origin, tls, check, slot="s3"):
        url = urlsplit(origin)
        if (url.scheme != "https" or url.hostname != {"s3": "smoke.testing.invalid", "s2": "smoke.staging.invalid"}.get(slot)
                or url.username or url.password or url.path not in {"", "/"}
                or url.query or url.fragment or url.port not in (None, 443)):
            raise RecoveryRequired("existing private staging smoke origin required")
        self.host, self.check = url.hostname, check
        self.context = ssl.create_default_context(cafile=tls["ca"])
        self.context.load_cert_chain(tls["cert"], tls["key"])

    def request(self, method, path, body=None, token=None, *, content_type="application/json", expected=(200, 201)):
        self.check()
        headers = {"Content-Type": content_type}
        if token:
            headers["Authorization"] = "Bearer " + token
        payload = body if isinstance(body, bytes) else json.dumps(body).encode() if body is not None else None
        conn = http.client.HTTPSConnection(self.host, context=self.context, timeout=10)
        try:
            conn.request(method, path, payload, headers)
            response = conn.getresponse()
            raw = response.read(1024 * 1024 + 1)
            # Record the actual fixture step without bodies, credentials, query
            # strings or authorization headers, including rejected responses.
            print(f"Protected fixture API {method} {urlsplit(path).path}: HTTP {response.status}", flush=True)
            if len(raw) > 1024 * 1024:
                raise RecoveryRequired("oversized fixture API response")
            if response.status not in expected:
                # Classify known public authentication failures without logging
                # response bodies or values returned by the application.
                lower = raw.lower()
                print("Protected fixture rejection: " + json.dumps({
                    "json_response": raw.lstrip().startswith(b"{"),
                    "invalid_credentials": (b"invalid credentials" in lower or b"invalid username or password" in lower),
                    "jwt_rejected": b"jwt" in lower,
                    "missing_identity": b"missing identity" in lower,
                }), flush=True)
                raise APIStatus(response.status)
            return json.loads(raw)["data"]
        finally:
            conn.close()


def bind_fixture(config, fixture, admin, public):
    ident = admin["id"]
    tests = admin["testcase"]
    if (type(ident) is not int or ident <= 0 or type(public["id"]) is not int or public["id"] != ident
            or admin["slug"] != public["slug"] or admin["slug"] != fixture["slug"]
            or admin["author_id"] != config["moderator_id"]
            or admin["title"] != config["problem"]["title"] or admin["is_hidden"] is not False
            or admin["time_limit"] != config["problem"]["time_limit"]
            or admin["memory_limit"] != config["problem"]["memory_limit"]
            or tests["has_testcase"] is not True or type(tests["problem_id"]) is not int or tests["problem_id"] != ident
            or tests["test_count"] != 4 or type(tests["version"]) is not int or tests["version"] < 1):
        raise RecoveryRequired("observed fixture differs from approved synthetic inputs")
    result = json.loads(json.dumps(fixture))
    result["submission"]["problem_id"] = ident
    return result


def wait_for_operation(run):
    # Arm the one-shot helper before native approval frees the App Run Command
    # slot. A retained failed operation is expected until recovery takes over.
    # This read-only wait grants no authority; current() still gates every write.
    until = time.monotonic() + 90
    while time.monotonic() < until:
        state = json.loads(JOURNAL.read_text())
        operation = state.get("operation")
        if (operation and operation.get("run") == run
                and operation.get("phase") == "running"
                and state.get("in_flight") == operation.get("request", {}).get("id")):
            return
        time.sleep(1)
    raise RecoveryRequired("requested delivery run did not arrive before fixture deadline")


def provision(config, run, *, wait_for_run=False):
    slot = (CONFIG / "slot").read_text().strip()
    if (os.geteuid() != 0 or slot not in {"s2", "s3"}
            or (CONFIG / "node-role").read_text().strip() != "app"
            or not re.fullmatch(r"[1-9][0-9]{0,19}", run)):
        raise RecoveryRequired("protected staging App operator required")
    root = CONFIG / (slot + "-fixture")
    sql = protected(root / "auth-fixtures.sql")
    archive = protected(root / "testcases.zip")
    fixture = json.loads(protected(root / "smoke-fixture.pending-binding.json"))
    if (hashlib.sha256(sql).hexdigest() != config["auth_sql_sha256"]
            or hashlib.sha256(archive).hexdigest() != config["testcases_sha256"]
            or not re.fullmatch(r"[0-9]+", config["system_id"])
            or type(config["auth_version"]) is not int or config["auth_version"] < 1):
        raise RecoveryRequired("fixture provenance or observed database binding differs")
    until = time.monotonic() + 300
    if wait_for_run:
        wait_for_operation(run)
    def pending():
        if time.monotonic() >= until:
            raise RecoveryRequired("fixture bootstrap deadline exceeded")
        return current(config, run, slot)
    while not pending():
        time.sleep(1)
    def check():
        if not pending():
            raise RecoveryRequired("fixture bootstrap lost its running operation")
    # These are existing operator libpq services. No bootstrap credential or
    # superuser capability is granted to the poller or application containers.
    env = dict(os.environ, PGSERVICEFILE=str(CONFIG / "bootstrap-pg-service.conf"))
    psql = ["psql", "-XqtA", "-v", "ON_ERROR_STOP=1", "service=astra_bootstrap_auth"]
    while True:
        check()
        observed = subprocess.run(psql + ["-c", "SELECT max(version_id) FROM goose_db_version WHERE is_applied"],
                                  env=env, capture_output=True, text=True, timeout=8)
        if observed.returncode == 0 and observed.stdout.strip() == str(config["auth_version"]):
            break
        time.sleep(1)
    subprocess.run(psql + ["-v", "expected_system_id=" + config["system_id"], "-f", str(root / "auth-fixtures.sql")],
                   env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True, timeout=65)
    client = Client(config["origin"], config["tls"], check, slot)
    while True:
        check()
        try:
            token = client.request("POST", "/api/v1/auth/login", fixture["moderator"])["access_token"]
            client.request("GET", "/api/v1/admin/problems?limit=1&page=1", token=token)
            break
        except ssl.SSLError:
            raise
        except APIStatus as error:
            if error.code < 500:
                raise
            time.sleep(1)
        except (OSError, http.client.HTTPException):
            time.sleep(1)
    record = root / "created-problem.json"
    if record.exists():
        created = json.loads(protected(record))
    else:
        created = client.request("POST", "/api/v1/admin/problems", config["problem"], token)
        with tempfile.NamedTemporaryFile(dir=root, delete=False) as target:
            temporary = Path(target.name)
            try:
                target.write(json.dumps(created).encode())
                target.flush()
                os.fsync(target.fileno())
                os.fchmod(target.fileno(), 0o600)
                os.replace(temporary, record)
            finally:
                temporary.unlink(missing_ok=True)
    ident = created["id"]
    if type(ident) is not int or ident <= 0 or created["slug"] != fixture["slug"]:
        raise RecoveryRequired("unexpected created fixture identity")
    path = "/api/v1/admin/problems/" + str(ident)
    admin = client.request("GET", path, token=token)
    if admin["author_id"] != config["moderator_id"] or admin["title"] != config["problem"]["title"]:
        raise RecoveryRequired("existing fixture identity differs")
    if admin["testcase"]["has_testcase"] is not True:
        boundary = "astra-s3-fixture-boundary"
        body = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="synthetic.zip"\r\n'
                'Content-Type: application/zip\r\n\r\n').encode() + archive + f"\r\n--{boundary}--\r\n".encode()
        client.request("POST", path + "/testcases", body, token,
                       content_type="multipart/form-data; boundary=" + boundary)
    if admin["is_hidden"]:
        client.request("PATCH", path + "/publish", {}, token)
    admin = client.request("GET", path, token=token)
    public = client.request("GET", "/api/v1/problems/" + fixture["slug"], token=token)
    bound = bind_fixture(config, fixture, admin, public)
    check()
    with tempfile.NamedTemporaryFile(dir=CONFIG, delete=False) as target:
        temporary = Path(target.name)
        try:
            target.write(json.dumps(bound).encode())
            target.flush()
            os.fsync(target.fileno())
            os.fchown(target.fileno(), 0, pwd.getpwnam("astra-poller").pw_gid)
            os.fchmod(target.fileno(), 0o640)
            os.replace(temporary, CONFIG / "smoke-fixture.json")
        finally:
            temporary.unlink(missing_ok=True)
    print("Synthetic staging fixture bound to observed API results; application smoke remains pending")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", required=True)
    parser.add_argument("--wait-for-run", action="store_true",
                        help="wait up to 90 seconds for this exact native run to own the running operation")
    args = parser.parse_args()
    try:
        slot = (CONFIG / "slot").read_text().strip()
        if slot not in {"s2", "s3"}:
            raise RecoveryRequired("staging slot required")
        provision(json.loads(protected(CONFIG / (slot + "-fixture") / "config.json")), args.run,
                  wait_for_run=args.wait_for_run)
    except (OSError, ValueError, TypeError, KeyError, RuntimeError, subprocess.SubprocessError) as error:
        site = traceback.extract_tb(error.__traceback__)[-1]
        status = f" HTTP {error.code}" if isinstance(error, APIStatus) else ""
        # Match the host poller's non-disclosing diagnostics: never log values,
        # SQL, command arguments, API bodies or credentials.
        parser.exit(1, f"Protected staging fixture refused: {type(error).__name__}{status} "
                    f"at {Path(site.filename).name}:{site.lineno}\n")
