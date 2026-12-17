#!/usr/bin/env python3
"""Offline, read-only release prerequisite. Never connects to a service database.

The expected provenance digest must come from independent owner review, not from
this tool. The title digest only groups stored title snapshots; it is not
evidence of content classification. SHA256 binds the exact exported bytes.
"""
import argparse
import hashlib
import json
import re
import sys
from pathlib import Path


class InventoryStop(ValueError):
    pass


def require(condition, reason):
    if not condition:
        raise InventoryStop(reason)


def load(path):
    raw = Path(path).read_bytes()
    # Reject duplicate keys rather than silently replacing an assertion.
    def unique(pairs):
        result = {}
        for key, value in pairs:
            require(key not in result, "duplicate inventory/provenance key")
            result[key] = value
        return result
    return json.loads(raw, object_pairs_hook=unique), hashlib.sha256(raw).hexdigest()


def verify(problem_path, submission_path, provenance_path, expected_digest):
    problems, problem_digest = load(problem_path)
    submissions, submission_digest = load(submission_path)
    provenance, provenance_digest = load(provenance_path)
    require(re.fullmatch(r"[0-9a-f]{64}", expected_digest) is not None and
            expected_digest == provenance_digest, "missing or unverified owner provenance digest")
    require(provenance["format"] == 1 and bool(provenance["review_reference"].strip()),
            "independent owner review reference required")
    require(provenance["problem_snapshot_sha256"] == problem_digest and
            provenance["submission_snapshot_sha256"] == submission_digest,
            "stale or mismatched reviewed snapshots")
    require(problems["schema_version"] == 2 and problems["checks_valid"] is True,
            "Problem schema/CHECK prerequisite failed")
    require(submissions["schema_version"] == 1, "Submission owning schema version mismatch")
    require(type(problems["problems"]) is list and type(submissions["associations"]) is list and
            type(provenance["problems"]) is dict and type(provenance["associations"]) is list,
            "invalid inventory/provenance shape")
    ids = set()
    for row in problems["problems"]:
        pid = row["id"]
        require(isinstance(pid, str) and re.fullmatch(r"[1-9][0-9]*", pid) is not None and pid not in ids,
                "invalid or duplicate Problem identity")
        ids.add(pid)
        require(type(row["soft_deleted"]) is bool, "incomplete soft-deleted inventory")
        require(row["track"] == "dsa", "non-DSA or unknown Problem classification")
        assertion = provenance["problems"][pid]
        require(assertion["track"] == "dsa" and bool(assertion["evidence"].strip()),
                "Problem provenance is premium, unknown or unverified")
    require(set(provenance["problems"]) == ids, "Problem provenance coverage mismatch")
    reviewed = {}
    for assertion in provenance["associations"]:
        key = (assertion["problem_id"], assertion["title_sha256"])
        require(key not in reviewed, "duplicate historical provenance")
        require(assertion["track"] == "dsa" and bool(assertion["evidence"].strip()),
                "historical association is premium, unknown or unverified")
        reviewed[key] = assertion
    seen, count = set(), 0
    for row in submissions["associations"]:
        key = (row["problem_id"], row["title_sha256"])
        require(key[0] in ids and key not in seen and
                isinstance(key[1], str) and re.fullmatch(r"[0-9a-f]{64}", key[1]) is not None,
                "unresolved or invalid historical association")
        require(type(row["count"]) is int and row["count"] > 0, "invalid historical count")
        require(key in reviewed, "historical association lacks reviewed DSA provenance")
        seen.add(key)
        count += row["count"]
    require(seen == set(reviewed) and type(submissions["submission_count"]) is int and
            count == submissions["submission_count"], "historical inventory coverage mismatch")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--problem", required=True)
    parser.add_argument("--submission", required=True)
    parser.add_argument("--provenance", required=True)
    parser.add_argument("--expected-provenance-sha256", required=True)
    args = parser.parse_args()
    try:
        verify(args.problem, args.submission, args.provenance, args.expected_provenance_sha256)
    except (InventoryStop, ValueError, KeyError, TypeError, AttributeError, OSError):
        print("STOP: incompatible or unverified owning inventory; keep ingress closed and escalate to Orchestrator.", file=sys.stderr)
        return 1
    print("PASS: owning snapshots and independently reviewed DSA provenance agree; inventory prerequisite only, not deployment approval.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
