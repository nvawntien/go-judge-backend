"""Provisioning only. Never referenced by the application Sync hooks."""
from datetime import datetime, timezone
import json
from pathlib import Path
import runpy

from coordinator import GateError, reconcile
import release_profile as profiles


def first_install(operation, package, expected_system, runner, closed):
    if (operation.get("action") != "bootstrap" or operation.get("slot") != "s1"
            or operation.get("contract_version") != 14 or operation.get("system_id") != expected_system
            or (package / "release.version").read_text().strip() != "14"):
        raise GateError("wrong provisioning target or package")
    owners = profiles.owners(14)
    deadline = datetime.fromisoformat(operation["deadline"])

    def renew():
        if datetime.now(timezone.utc) >= deadline or not closed():
            raise GateError("first installation authority withdrawn")
        return deadline

    def verify(changed, before, targets):
        renew()
        if set(changed) != set(owners) or any(before.values()):
            raise GateError("pristine installation required")

    renew()
    return reconcile(operation, package, runner, renew, owners=owners, before_migrate=verify)


if __name__ == "__main__":
    # One-use read-only operator mount on the isolated database network.
    # Ordinary migration jobs never receive this mount.
    control = Path("/run/astra/control")
    approval = Path("/run/astra/provision/s1-first-install.json")
    try:
        raw = approval.read_bytes()
        operation = json.loads(raw)
        runner = runpy.run_path("/platform/gitops-migrate.py")["run_goose"]
        first_install(operation, Path("/migrations"), (control/"system_id").read_text().strip(),
                      runner, lambda: approval.read_bytes() == raw)
    except Exception:
        raise SystemExit("Initial installation stopped. Retain all fences and verify the recovery point.") from None
    print("All initial owner ledgers verified.")
