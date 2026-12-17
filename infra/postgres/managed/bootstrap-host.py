"""Provision managed SQL permissions from operator-delivered, private credential files."""

import argparse
from pathlib import Path
import re
import subprocess

from coordinator import OWNERS, password_verifier, profiles


def bootstrap(system_id, secrets, contract_version=1, auth_private=False, submission_private=False, review_only=False, contest_private=None):
    owners=profiles.owners(contract_version)
    if not re.fullmatch(r"[0-9]+", system_id):
        raise ValueError("expected PostgreSQL system identifier")
    root = Path(__file__).resolve().parent

    fresh = contract_version == 14
    bundle = {}
    if fresh:
        if auth_private or submission_private or review_only or contest_private:
            raise ValueError("v14 first install only")
        if secrets.is_symlink() or not secrets.is_dir() or secrets.stat().st_mode & 0o077:
            raise ValueError("private operator directory required")
        for name in (*owners, "drain", "fencer", "auth-review-account",
                     "auth-email-recipient", "auth-rating", "submission-review-solve"):
            path = secrets / name
            if path.is_symlink() or not path.is_file() or path.stat().st_mode & 0o077:
                raise ValueError("private operator credential required")
            value = path.read_text().rstrip("\n")
            if not re.fullmatch("[a-f0-9]{64}", value) or value in bundle.values():
                raise ValueError("distinct generated credentials required")
            bundle[name] = value

    def psql(service, script, variables, credential=None):
        args = [
            "psql",
            "-Xq",
            "-v",
            "ON_ERROR_STOP=1",
            "service=" + service,
            "-v",
            "expected_system_id=" + system_id,
        ]
        for name, value in variables.items():
            args.extend(["-v", name + "=" + value])
        prefix = ""
        if fresh and credential is not None:
            prefix = "\\set verifier '" + password_verifier(bundle[credential]) + "'\n"
        elif credential is not None:
            private = secrets / credential
            if private.is_symlink() or private.stat().st_mode & 0o077:
                raise ValueError("private operator credential file required")
            raw = private.read_text().rstrip("\n")
            if not re.fullmatch("[a-f0-9]{64}", raw):
                raise ValueError("expected a distinct generated managed password")
            prefix = "\\set verifier '" + password_verifier(raw) + "'\n"
        subprocess.run(
            args,
            cwd=root,
            input=prefix + "\\i " + script + "\n",
            text=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            check=True,
            timeout=180,
        )

    if auth_private or submission_private or review_only or contest_private:
        if sum((auth_private, submission_private, review_only, bool(contest_private))) != 1:
            raise ValueError("select one owning private provisioning mode")
        owner = "submission" if submission_private else "auth"
        if contest_private:
            if contract_version != 4 or contest_private not in ("auth","notification"):
                raise ValueError("Contest private logins require v4 and explicit owner")
            owner = contest_private
            credentials = ({"auth_rating_reader":"auth-rating"} if owner=="auth"
                           else {"notification_admission_service":"notification-admission"})
        elif submission_private:
            credentials = {"submission_review_solve_service": "submission-review-solve"}
        else:
            credentials = {"auth_review_account_service": "auth-review-account"}
            if auth_private:
                credentials.update(auth_directory_service="auth-directory",
                                   auth_email_recipient_service="auth-email-recipient")
        # Preflight the entire bundle before starting any SQL. The public login is
        # an input to the distinctness check only and is not rotated here.
        values = []
        for name in (owner, *credentials.values()):
            private = secrets / name
            if private.is_symlink() or private.stat().st_mode & 0o077:
                raise ValueError("private operator credential file required")
            value = private.read_text().rstrip("\n")
            if not re.fullmatch(r"[a-f0-9]{64}", value):
                raise ValueError("expected generated managed password")
            values.append(value)
        if len(set(values)) != len(values):
            raise ValueError("private credentials must be distinct")
        for login, credential in credentials.items():
            psql("astra_bootstrap_" + owner, "runtime-login.sql",
                 {"private_login": login}, credential)
        return

    if fresh:
        psql("astra_bootstrap", "pristine.sql", {})
    psql("astra_bootstrap", "bootstrap.sql", {})
    psql("astra_bootstrap", "fencer-login.sql", {}, "fencer")
    if contract_version>=3:psql("astra_bootstrap", "notification-bootstrap.sql", {})
    if contract_version>=4:psql("astra_bootstrap", "contest-bootstrap.sql", {})
    if contract_version in (5, 14):
        psql("astra_bootstrap", "learning-bootstrap.sql", {})
    if fresh:
        for owner in ("discussion", "analytics"):
            psql("astra_bootstrap", owner + "-bootstrap.sql", {})
    for owner in owners:
        psql("astra_bootstrap_" + owner, "runtime-login.sql", {"owner": owner, **({"is_notification":"true"} if owner=="notification" else {})}, owner)

    psql("astra_bootstrap_submission", "drain-login.sql", {}, "drain")
    if fresh:
        for login, name in (
            ("auth_review_account_service", "auth-review-account"),
            ("auth_email_recipient_service", "auth-email-recipient"),
            ("auth_rating_reader", "auth-rating"),
            ("submission_review_solve_service", "submission-review-solve")):
            psql("astra_bootstrap_" + login.split("_")[0], "runtime-login.sql",
                 {"private_login": login}, name)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--contract-version",type=int,choices=(1,2,3,4,5,14),default=1)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--review-only", action="store_true")
    mode.add_argument("--auth-private", action="store_true")
    mode.add_argument("--contest-private", choices=("auth","notification"))
    mode.add_argument("--submission-private", action="store_true")
    parser.add_argument("--system-id", required=True)
    parser.add_argument("--credential-directory", required=True, type=Path)
    args = parser.parse_args()
    bootstrap(args.system_id, args.credential_directory, args.contract_version, args.auth_private, args.submission_private, args.review_only, args.contest_private)
