"""First-party practice goes through the existing independent reference review."""
import json
import uuid

from pack import PACK, digest, drafts, index, package, require, taxonomy
from proposals import commands

ATTRIBUTION = dict(name="AstraCode Originals", slug="company-astracode-originals",
                   description="Interview-style exercises authored for AstraCode. No claim of use in hiring. "
                               "https://github.com/nvawntien/astracode/pull/323", is_active=True)
GROUPS = {"os": "work-os-code", "networking": "work-net-code",
          "architecture": "work-arch-code", "lld": "work-lld-code"}


def exercises(folder, course, tags):
    group = GROUPS[course]
    meta = json.loads((PACK / "batches.json").read_bytes())[group]
    path = folder / group
    data = (path / "rows.json").read_bytes()
    require(path.resolve() == path and meta["track"] == "beyond-leetcode"
            and digest(data) == meta["sha256"], "wrong coding batch")
    rows = index(json.loads(data), "key")
    require(len(rows) == meta["count"], "wrong interview inventory")
    for key, row in rows.items():
        require(row["body"]["track"] == meta["track"] and set(row["tags"]) <= tags.keys()
                and 2 <= len(set(row["tags"])) == len(row["tags"]) <= 4, "invalid interview metadata")
        row["tags"].append(ATTRIBUTION["slug"])
    return path, rows, meta["sha256"]


def submit(call, ledger, key, row, path):
    source = (path / key / "solution.cpp").read_bytes()
    require(digest(source) == row["reference_sha256"], "wrong reference")
    target = ledger.rows["problem/" + key]
    tests = ledger.rows["tests/" + key]
    require(target["state"] == tests["state"] == "confirmed" and target["digest"] == digest(row)
            and tests["digest"] == row["tests_sha256"], "unconfirmed interview draft")
    entry = commands(ledger, "interview/" + key, row, ["command_id"])
    if entry.get("review_id"):
        return
    pid = target["id"]
    result = call("POST", f"/admin/problems/{pid}/reviews",
                  dict(command_id=entry["ids"]["command_id"], language="CPP", source=source.decode()))
    rid = result["review_id"]
    require(str(uuid.UUID(rid)) == rid, "invalid review identity")
    entry["review_id"] = rid
    ledger.save()


def run(call, ledger, folder, course, tags, action, limit, reviewed):
    path, rows, sha = exercises(folder, course, tags)
    if action == "interview-confirm":
        reconcile(call, ledger, path, rows, min(limit, 3))
        return
    write = action in ("interview-submit", "interview-drafts")
    require(not write or reviewed == sha, "reviewed batch required")
    wanted = {t: tags[t] for r in rows.values() for t in r["tags"] if t != ATTRIBUTION["slug"]}
    wanted[ATTRIBUTION["slug"]] = ATTRIBUTION
    actual = taxonomy(call, wanted, ledger, write, 1)
    pending = {}
    remaining = min(3, limit)
    for key, row in rows.items():
        data = (path / key / "tests.zip").read_bytes()
        require(digest(data) == row["tests_sha256"] and package(data)
                and digest((path / key / "solution.cpp").read_bytes()) == row["reference_sha256"],
                "interview artifact drift")
        entry = ledger.rows.get("interview/" + key, {})
        if entry.get("review_id"):
            require(entry["digest"] == digest(row), "reviewed content drift")
            continue
        if action == "interview-drafts":
            if len(pending) < limit:
                pending[key] = row
            continue
        if write:
            require(wanted.keys() <= actual.keys(), "missing tags")
            drafts(call, {key: row}, actual, ledger, path, True)
            submit(call, ledger, key, row, path)
            remaining -= 1
            if not remaining:
                break
    if pending:
        require(wanted.keys() <= actual.keys(), "missing tags")
        drafts(call, pending, actual, ledger, path, True)
    print("submitted", sum(bool(ledger.rows.get("interview/" + k, {}).get("review_id"))
                           for k in rows), "of", len(rows), "batch", sha)


def decisions(call, reviews, pointers=None):
    """Inbox supplies pointers only. The Problem owner must confirm each decision."""
    found = dict(pointers or {})
    require(found.keys() <= reviews.keys(), "unrelated pointer")
    for page in range(1, 101) if pointers is None else ():
        if found.keys() == reviews.keys():
            break
        result = call("GET", f"/notifications?page={page}&limit=20")
        for item in result["items"]:
            ref = item.get("reference") or {}
            rid, did = ref.get("review_id"), ref.get("decision_id")
            if rid not in reviews or not did:
                continue
            require(str(uuid.UUID(did)) == did and str(uuid.UUID(rid)) == rid, "invalid pointer")
            require(rid not in found or found[rid] == did, "conflicting decisions")
            found[rid] = did
        if page >= result["total_pages"] or found.keys() == reviews.keys():
            break
    for rid, did in found.items():
        require(str(uuid.UUID(did)) == did and str(uuid.UUID(rid)) == rid, "invalid pointer")
        response = call("GET", f"/content-reviews/{rid}/decisions/{did}")
        require(response["review_id"] == rid and response["decision_id"] == did
                and response["content_kind"] == "problem" and response["subject"] == str(reviews[rid]),
                "unrelated decision")
        if response["decision"] == "approved":
            yield rid, did


def reconcile(call, ledger, path, rows, limit):
    from pack import judge, match
    selected = {k: r for k, r in rows.items() if ledger.rows.get("interview/" + k, {}).get("review_id")}
    ids = {ledger.rows["interview/" + k]["review_id"]: k for k in selected}
    require(len(ids) == len(selected), "duplicate interview review")
    reviews = {rid: ledger.rows["problem/" + k]["id"] for rid, k in ids.items()}
    if not reviews:
        return
    exported = ledger.path.parent / "decision-pointers.json"
    pointers = None
    if exported.exists():
        data = json.loads(exported.read_bytes())
        pointers = {k: data[k] for k in reviews if k in data}
    for rid, did in decisions(call, reviews, pointers):
        key = ids[rid]
        row = selected[key]
        pid = reviews[rid]
        current = call("GET", "/me/problems/" + key)
        require(current["id"] == pid and current["slug"] == key and match(current, row["body"])
                and not current.get("is_hidden") and sorted(t["slug"] for t in current["tags"]) == sorted(row["tags"])
                and ledger.rows["interview/" + key]["digest"] == digest(row)
                and ledger.rows["problem/" + key]["digest"] == digest(row), "changed published interview")
        tests = ledger.rows["tests/" + key]
        meta = call("GET", f"/admin/problems/{pid}/testcases")
        require(meta["id"] == tests["id"] and meta["version"] == tests.get("version", 1)
                and meta["problem_id"] == pid and tests["digest"] == row["tests_sha256"]
                == digest((path / key / "tests.zip").read_bytes()), "changed interview tests")
        evidence = dict(digest=digest(row), id=pid, state="confirmed", review_id=rid, decision_id=did)
        token = "publish/" + key
        require(ledger.rows.get(token, evidence) == evidence, "changed interview decision")
        fresh = token not in ledger.rows
        ledger.rows[token] = evidence
        production = ledger.data["target"][0] == "production"
        if production:
            from pack import production_proof
            proof = production_proof(ledger, key, row)
            require(meta["test_count"] == proof["passed_test_count"], "interview corpus drift")
        ledger.save()
        if not production:
            fresh = "judge/" + key not in ledger.rows
            judge(call, {key: row}, ledger, path, fresh)
        limit -= int(fresh)
        if not limit:
            break
