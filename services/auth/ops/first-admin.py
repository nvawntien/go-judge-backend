"""Consume only a reviewed Auth first-install approval, never executable input."""
from datetime import datetime
import json
import os
from pathlib import Path
import re
import stat
import subprocess
from uuid import UUID


def require(ok):
    if not ok:
        raise ValueError("invalid approval")


def unique(items):
    record = dict(items)
    require(len(record) == len(items))
    return record


def prepare(raw, system):
    require(0 < len(raw) <= 1024)
    data = json.loads(raw, object_pairs_hook=unique)
    require(set(data) == {"slot", "operation", "system_id", "account_id", "email_sha256",
                          "observed_at", "expires_at"})
    require(data["slot"] == "s1" and data["operation"] == "first-admin")
    require(data["system_id"] == system and re.fullmatch("[1-9][0-9]{0,19}", system))
    require(str(UUID(data["account_id"])) == data["account_id"])
    require(re.fullmatch("[a-f0-9]{64}", data["email_sha256"]))
    for name in ("observed_at", "expires_at"):
        require(re.fullmatch(r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,6})?Z", data[name]))
        datetime.fromisoformat(data[name].replace("Z", "+00:00"))
    return "".join(f"\\set {key} '{value}'\n" for key, value in data.items())


def main():
    approval = Path("/run/astra/provision/first-admin.json")
    info = approval.lstat()
    require(stat.S_ISREG(info.st_mode) and not info.st_mode & 0o377
            and info.st_uid in (0, os.geteuid()) and info.st_size <= 1024)
    raw = approval.read_bytes()
    system = Path("/run/astra/control/system_id").read_text().strip()
    script = prepare(raw, system) + Path(__file__).with_suffix(".sql").read_text()
    require(approval.read_bytes() == raw)
    result = subprocess.run(["psql", "-XqAtw", "-v", "ON_ERROR_STOP=1",
                             "service=astra_bootstrap_auth sslmode=verify-full sslrootcert=/run/astra/pg-ca/ca.crt"],
                            capture_output=True, text=True, input=script, check=True, timeout=20,
                            env={"PATH": "/usr/local/bin:/usr/bin:/bin",
                                 "PGSERVICEFILE": "/run/astra/control/pg_service.conf"})
    require(result.stdout.strip() == "auth-first-admin-committed")
    print("auth-first-admin-committed")


if __name__ == "__main__":
    try:
        main()
    except Exception:
        raise SystemExit("Stop. Reconcile first administrator status through Auth before proceeding.") from None
