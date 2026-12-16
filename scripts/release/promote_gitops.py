"""Protected eligibility job. Read Git and the canonical receipt, never run candidate code."""
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import subprocess

from policy import SHA, canonical, digest
from production import FILES, SNAPSHOT, render, require, validate_evidence, verify_selection
from promotion import check_run, github, review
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
    review(run, github(run["url"].removeprefix("https://api.github.com/") + "/approvals"),
           "promotion-eligibility", env["PROMOTION_REVIEWER_IDS"].split(), tag=tag)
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
    publication = github(f"{BASE}/actions/runs/{payload['ci']['run']}")
    require(publication["repository"]["full_name"] == publication["head_repository"]["full_name"] == REPO
            and publication["head_sha"] == source and publication["conclusion"] == "success"
            and publication["head_branch"] == "develop" and publication["event"] == "push"
            and publication["run_attempt"] == int(payload["ci"]["attempt"])
            and publication["path"] == ".github/workflows/publish-canonical.yml", "publication failed")
    artifacts = render(snapshots, selected)
    artifacts["release.json"] = snapshots["release.json"]
    artifacts["promotion.json"] = canonical(dict(
        tag=tag, base=run["head_sha"], source=source, bundle=record["bundle"],
        receipt=digest(canonical(record)), migrations=digest(canonical(payload["migration_package"])),
        selection=selection, observed=observed, acceptance=digest(canonical(evidence)),
        verified_at=evidence["verified_at"], publication=payload["ci"]["run"],
        desired={k: digest(v) for k, v in artifacts.items()}))
    output = Path("candidate")
    output.mkdir()
    for name, content in artifacts.items():
        (output/name).write_bytes(content)
    print("Eligible", tag, source, record["bundle"], selection, observed, len(selected["images"]), "images")


if __name__ == "__main__":
    prepare()
