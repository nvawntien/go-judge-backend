"""Protected eligibility job. Read Git and the canonical receipt, never run candidate code."""
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import subprocess

from policy import SHA, canonical, digest
from production import FILES, SNAPSHOT, render, require, validate_evidence, verify_selection
from promotion import check_run, github
from transport import Blob, azure_token

REPO = "nvawntien/astracode"
BASE = "repos/" + REPO
TAG = re.compile(r"v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")


def git(*args):
    return subprocess.check_output(["git", *args], timeout=60)


def snapshot(revision):
    require(SHA.fullmatch(revision), "expected an exact Git revision")
    return {name: git("show", f"{revision}:{SNAPSHOT}/staging/{name}")
            for name in (*FILES, "release.json")}


def check_lineage(source, selection, observed, head):
    for ancestor, child in ((source, selection), (selection, observed), (observed, head)):
        git("merge-base", "--is-ancestor", ancestor, child)
    # Fail closed until a release containing production identities and first boot support is tested.
    require(b'spiffe://astracode/s1/analytics-gateway' in git(
        "show", source + ":services/analytics/internal/container/runtime.go"),
        "staged Analytics reader does not admit S1")
    require(b'bootstrap requires all pristine S1 owners' in git(
        "show", source + ":infra/postgres/managed/coordinator.py"), "staged migration reader lacks S1")


def publication_attempt(ci, source):
    original = int(ci["attempt"])
    url = f"{BASE}/actions/runs/{ci['run']}"
    latest = github(url)
    current = latest["run_attempt"]

    def verify(run, number):
        require(run["repository"]["full_name"] == run["head_repository"]["full_name"] == REPO
                and str(run["id"]) == ci["run"] and run["head_sha"] == source
                and run["head_branch"] == "develop" and run["event"] == "push"
                and run["run_attempt"] == number
                and run["path"] == ".github/workflows/publish-canonical.yml", "untrusted publication")

    verify(latest, current)
    require(current >= original and latest["conclusion"] == "success", "publication failed")
    if current != original:
        verify(github(f"{url}/attempts/{original}"), original)
        # A later green attempt is evidence only if it actually adopted the
        # immutable receipt. Skipped jobs or another publish do not qualify.
        for number in (original, current):
            result = github(f"{url}/attempts/{number}/jobs?per_page=100")
            jobs = [job for job in result["jobs"] if job["name"] == "candidate / Publish verified revision"]
            require(result["total_count"] == len(result["jobs"]) and len(jobs) == 1,
                    "missing or ambiguous publication job")
            steps = {s["name"]: s["conclusion"] for s in jobs[0]["steps"]}
            publish = steps.get("Publish OCI bundle then conditionally write the canonical receipt")
            if number == original:
                require(publish in ("success", "failure"), "original receipt write not established")
            else:
                require(jobs[0]["conclusion"] == "success" and publish == "skipped"
                        and steps.get("Adopt a verified existing receipt or resolve merge provenance") == "success",
                        "verified receipt adoption required")
    return current


def production_approval(run, decisions, designated, owner_id):
    """Accept a native decision for this dispatch only. Legacy and S2 gates are separate."""
    environment = "promotion-eligibility"
    owner = run["repository"]["owner"]
    identity = (owner_id, REPO.split("/")[0], "User")

    def is_owner(user):
        return (str(user.get("id")), user.get("login"), user.get("type")) == identity

    require(owner_id.isdecimal() and is_owner(owner), "unexpected repository owner")
    matching = [row for row in decisions
                if any(e["name"] == environment for e in row["environments"])]
    require(matching and all(row["state"] == "approved" for row in matching),
            "missing or conflicting production approval")
    for row in matching:
        user = row["user"]
        if str(user["id"]) not in designated:
            continue
        if user["id"] == owner["id"]:
            require(is_owner(user), "owner identity mismatch")
            mode = "owner-self" if user["id"] == run["actor"]["id"] else "owner"
        elif user["id"] != run["actor"]["id"] and user.get("type") == "User":
            mode = "independent"
        else:
            continue
        return dict(run=run["id"], environment=environment, reviewer=user["id"], mode=mode)
    require(False, "designated production approval missing")


def prepare():
    env = os.environ
    tag = env["TAG"]
    require(TAG.fullmatch(tag), "stable semantic release tag required")
    run = github(f"{BASE}/actions/runs/{env['GITHUB_RUN_ID']}")
    check_run(run, REPO, "promotion-eligibility.yml", False)
    require(run["head_sha"] == env["GITHUB_SHA"] == github(BASE + "/branches/main")["commit"]["sha"],
            "main changed during review")
    require(str(run["actor"]["id"]) in env["STAGING_REVIEWER_IDS"].split(),
            "a designated staging verifier must submit the evidence")
    require(str(run["id"]) == env["GITHUB_RUN_ID"], "wrong approval run")
    decisions = github(f"{BASE}/actions/runs/{run['id']}/approvals")
    approval = production_approval(run, decisions, env["PROMOTION_REVIEWER_IDS"].split(),
                                   env["GITHUB_REPOSITORY_OWNER_ID"])
    now = datetime.now(timezone.utc)
    for window in json.loads(env["CONTEST_WINDOWS"]):
        require(not (datetime.fromisoformat(window["start"]) <= now < datetime.fromisoformat(window["end"])),
                "Contest freeze")
    evidence = json.loads(env["ACCEPTANCE"])
    selection, observed = evidence["selection"], evidence["observed"]
    head = github(BASE + "/branches/develop")["commit"]["sha"]
    snapshots = snapshot(selection)
    require(snapshots == snapshot(observed) == snapshot(head), "staging moved after acceptance")
    validate_evidence(evidence, selection, snapshots, observed, now)
    selected = json.loads(snapshots["release.json"])
    source = selected["source"]
    require(SHA.fullmatch(source), "invalid application source")
    require(git("rev-parse", "--verify", f"refs/tags/{tag}^{{commit}}").decode().strip() == source,
            "release tag must identify the exact staged source")
    check_lineage(source, selection, observed, head)
    require(b"/first-install.py" in git("show", source + ":infra/postgres/managed/Dockerfile"),
            "staged migration image lacks protected initial installer")
    records = Blob(env["RELEASE_RECORDS_ACCOUNT"], "canonical-releases", azure_token)
    record = json.loads(records.read(source + ".json"))
    payload = verify_selection(record, selected)
    attempt = publication_attempt(payload["ci"], source)
    artifacts = render(snapshots, selected)
    artifacts["release.json"] = snapshots["release.json"]
    artifacts["promotion.json"] = canonical(dict(
        tag=tag, approval=approval, base=run["head_sha"], source=source, bundle=record["bundle"],
        receipt=digest(canonical(record)), migrations=digest(canonical(payload["migration_package"])),
        selection=selection, observed=observed, acceptance=digest(canonical(evidence)),
        verified_at=evidence["verified_at"], publication=payload["ci"]["run"],
        receipt_attempt=payload["ci"]["attempt"], verified_attempt=attempt,
        desired={k: digest(v) for k, v in artifacts.items()}))
    output = Path("candidate")
    output.mkdir()
    for name, content in artifacts.items():
        (output/name).write_bytes(content)
    print("Eligible", tag, source, record["bundle"], selection, observed, len(selected["images"]), "images")


if __name__ == "__main__":
    prepare()
