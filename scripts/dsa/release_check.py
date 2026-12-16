"""Offline check of the complete restored content candidate. Never connects to a target."""
import argparse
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


def check(folder):
    require(not folder.is_relative_to(ROOT) and folder.stat().st_mode & 0o077 == 0,
            "private payload outside checkout required")
    manifest = inventory()
    require(manifest == json.loads((PACK / "manifest.json").read_bytes()), "manifest drift")
    for name, checksum in manifest["files"].items():
        require(digest((folder / name).read_bytes()) == checksum, "payload source mismatch")
    programs = (PACK / "programs.json").read_bytes()
    require(summarize(folder) == json.loads(programs), "coursework drift")
    tags, initial = validate(folder)
    batches = json.loads((PACK / "batches.json").read_bytes())
    check_review(json.loads((folder / "verification/review.json").read_bytes()), batches, programs)
    receipts = json.loads((folder / "verification/judge.json").read_bytes())
    validate_attempts(receipts)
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
            count += size
        require(not meta or count == meta["cases"], "case count drift")
        cases += count
    require(seen == receipts.keys() and len(packs) == 12 and
            totals == {"dsa": 250, "beyond-leetcode": 80, "reserved": 48}
            and levels == {"easy": 100, "medium": 110, "hard": 40}, "inventory mismatch")
    print("Local Judge receipts matched", len(seen), "unique exercises and", cases, "testcases")
    print("Independent target moderation and live publication remain separate.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("payload", type=Path)
    check(parser.parse_args().payload.resolve())
