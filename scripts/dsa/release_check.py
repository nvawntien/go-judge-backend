"""Offline check of the complete restored content candidate. Never connects to a target."""
import argparse
import io
import sys
import tarfile
from collections import Counter
import json
import re
from pathlib import Path

from coursework import summarize
from manifest import inventory
from pack import PACK, ROOT, digest, index, package, require, reviewed_catalog, validate


def valid_proof(proof):
    return (type(proof["version"]) is int and proof["version"] > 0
            and type(proof["cases"]) is int and proof["cases"] > 0
            and isinstance(proof["attempt_sha256"], str)
            and bool(re.fullmatch("[0-9a-f]{64}", proof["attempt_sha256"])))


def validate_attempts(receipts):
    attempts = set()
    for group in receipts.values():
        require(group and group.keys() <= {"local", "premium-local", "staging"}, "unknown target")
        for proof in group.values():
            require(valid_proof(proof) and proof["attempt_sha256"] not in attempts,
                    "invalid or repeated Judge attempt")
            attempts.add(proof["attempt_sha256"])


def receipt_matches(receipts, row, cases):
    expected = dict(definition=digest(row), dataset=row["tests_sha256"],
                    source=row["reference_sha256"], cases=cases)
    # Versions and attempt identities belong to each target. The exercised
    # definition, test corpus and source must agree across all of them.
    return bool({"local", "premium-local"} & receipts.keys()) and all(
        valid_proof(proof) and proof == dict(expected, version=proof["version"],
                                             attempt_sha256=proof["attempt_sha256"])
        for proof in receipts.values())


def check_review(review, batches, programs):
    require(review == dict(
        primary=reviewed_catalog(), batches=batches, programs=digest(programs),
        application_moderation="pending", release="held",
        status="Independent educational source checks only. Application moderation pending."),
        "wrong candidate review scope or publication status")


def production_proofs(folder, pin):
    """Recompute the existing S1 preflight before opening any HTTP session."""
    sys.path.insert(0, str(ROOT / "scripts/release"))
    from s1_preflight import blockers, build, content
    from policy import DIGEST, canonical, digest as release_digest
    from promote_gitops import git
    from production import SNAPSHOT

    require(pin and DIGEST.fullmatch(pin), "reviewed S1 plan required")
    profile = folder / "profile.json"
    require(not profile.is_symlink() and not profile.stat().st_mode & 0o077, "private S1 profile required")
    cfg = json.loads(profile.read_bytes())
    require(cfg["target"] == "production" and cfg["origin"] == "https://astracode.app"
            and cfg["expected_plan"] == pin, "wrong production target or plan")
    archive = Path(cfg["archive"]).resolve(strict=True)
    require(not archive.is_relative_to(ROOT) and not archive.stat().st_mode & 0o077, "private S1 archive required")
    pack = content(archive, cfg["artifact_sha256"], cfg.get("scope"))
    require(pack["release"] == pack["review"] == "approved", "held content cannot be imported")
    plan = build(cfg["selection"], json.loads((folder / "release.json").read_bytes()),
                 pack, cfg["version"], json.loads((folder / "acceptance.json").read_bytes()))
    require(not blockers(plan) and release_digest(canonical(plan)) == pin, "unverified S1 plan")
    location = "origin/main:" + str(SNAPSHOT / "production") + "/"
    promotion = json.loads(git("show", location + "promotion.json"))
    require(promotion["tag"] == plan["version"] and all(promotion[k] == plan[k] for k in
            ("receipt", "migrations", "selection", "observed", "acceptance"))
            and json.loads(git("show", location + "release.json")) == plan["release"]
            and all(release_digest(git("show", location + k)) == v for k, v in plan["desired"].items()),
            "different protected application selection")
    raw = archive.read_bytes()
    require(release_digest(raw) == pack["artifact"], "archive changed during validation")
    with tarfile.open(fileobj=io.BytesIO(raw), mode="r:") as source:
        sums = json.load(source.extractfile("SHA256SUMS"))
    root = folder.parent
    from bundle import name_ok
    require(all(name_ok(name) for name in sums), "unsafe archive inventory")
    for name, checksum in sums.items():
        path = root / name
        require(path.resolve() == path and not path.is_relative_to(folder)
                and digest(path.read_bytes()) == checksum, "restored payload drift")
    if "scope" in pack:
        return dsa_catalog(root, pack, check(root))
    return check(root, approved=pack), None


def dsa_catalog(root, scope, verified):
    from pack import supplemental

    tags, primary = validate(root)
    rows = {key: row for key, row in primary.items() if row["body"]["track"] == "dsa"}
    for name, meta in json.loads((PACK / "batches.json").read_bytes()).items():
        if meta["track"] == "dsa":
            batch, _ = supplemental(root, name, tags, rows)
            rows.update(batch)
    selected = {slug: tags[slug] for row in rows.values() for slug in row["tags"]}
    receipts = json.loads((root / "verification/judge.json").read_bytes())
    require(len(rows) == 250 and len(selected) == 59 and digest(rows) == scope["definitions"]
            and digest(selected) == scope["tags"], "catalog outside approved DSA scope")
    require(all("staging" in receipts[k] and receipt_matches(receipts[k], row, verified[k]["cases"])
                for k, row in rows.items())
            and sum(verified[k]["cases"] for k in rows) == 8420, "missing S2 DSA proof")
    return {k: verified[k] for k in rows}, selected


def check(folder, *, approved=False):
    require(not folder.is_relative_to(ROOT) and folder.stat().st_mode & 0o077 == 0,
            "private payload outside checkout required")
    manifest = inventory()
    require(manifest == json.loads((PACK / "manifest.json").read_bytes()), "manifest drift")
    if approved:
        # Only the application binding, approval and edition version may
        # differ from the checked-in curriculum. Never trust packaged code.
        manifest = dict(manifest, application=approved["application"], version=approved["version"],
                        publication="approved")
        supplied = (folder / "content/astracode-v1/manifest.json").read_bytes()
        require("sha256:" + digest(supplied) == approved["manifest"]
                and json.loads(supplied) == manifest, "different approved curriculum")
    for name, checksum in manifest["files"].items():
        require(digest((folder / name).read_bytes()) == checksum, "payload source mismatch")
    programs = (PACK / "programs.json").read_bytes()
    require(summarize(folder) == json.loads(programs), "coursework drift")
    tags, initial = validate(folder)
    batches = json.loads((PACK / "batches.json").read_bytes())
    review = json.loads((folder / "verification/review.json").read_bytes())
    if approved:
        require(review["application_moderation"] == review["release"] == "approved"
                and review["primary"] == reviewed_catalog() and review["batches"] == batches
                and review["programs"] == digest(programs)
                and manifest["publication"] == "approved", "unapproved inventory")
    else:
        check_review(review, batches, programs)
    receipts = json.loads((folder / "verification/judge.json").read_bytes())
    validate_attempts(receipts)
    portable = {}
    seen, titles, packs = set(), set(), set()
    totals, levels = Counter(), Counter()
    cases = 0
    for group, meta in [("", None), *batches.items()]:
        base = folder / group
        rows = initial
        if meta:
            raw = (base / "rows.json").read_bytes()
            require(digest(raw) == meta["sha256"], "batch drift")
            rows = index(json.loads(raw), "key")
            require(len(rows) == meta["count"], "batch count")
        if meta and meta["track"] == "reserved":
            contests = json.loads((base / "packs.json").read_bytes())
            require(len(contests) == 4 and all(c["duration_minutes"] == 90 and len(c["order"]) == 4
                    for c in contests) and sorted(k for c in contests for k in c["order"]) == sorted(rows),
                    "invalid reserve allocation")
            packs.update(c["title"] for c in contests)
        count = 0
        for key, row in rows.items():
            title = row["body"]["title"].casefold()
            require(key not in seen and title not in titles and set(row["tags"]) <= tags.keys(),
                    "duplicate or unclassified exercise")
            seen.add(key)
            titles.add(title)
            track = meta["track"] if meta else row["body"]["track"]
            require(track == "reserved" or track == row["body"]["track"], "wrong track")
            totals[track] += 1
            if track == "dsa":
                levels[row["body"]["difficulty"]] += 1
            archive = (base / key / "tests.zip").read_bytes()
            size = package(archive)
            require(digest(archive) == row["tests_sha256"]
                    and digest((base / key / "solution.cpp").read_bytes()) == row["reference_sha256"]
                    and receipt_matches(receipts[key], row, size), "missing local receipt or conflicting target evidence")
            if track != "reserved":
                portable[key] = receipts[key].get("local") or receipts[key]["premium-local"]
            count += size
        require(not meta or count == meta["cases"], "case count drift")
        cases += count
    require(seen == receipts.keys() and len(packs) == 12 and
            totals == {"dsa": 250, "beyond-leetcode": 80, "reserved": 48}
            and levels == {"easy": 100, "medium": 110, "hard": 40}, "inventory mismatch")
    print("Local Judge receipts matched", len(seen), "unique exercises and", cases, "testcases")
    print("Independent target moderation and live publication remain separate.")
    return portable


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("payload", type=Path)
    check(parser.parse_args().payload.resolve())
