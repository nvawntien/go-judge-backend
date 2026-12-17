"""Inspect a paired release without issuing a tag, dispatching CI or writing cloud data."""
import argparse
import base64
import io
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile

from policy import DIGEST, SHA, canonical, digest
from production import render, require, validate_evidence, verify_selection
from promote_gitops import TAG, check_lineage, snapshot


# The owner approved this catalog only. The parent archive remains held.
DSA_SCOPE = "v1.0.1-dsa-250"
DSA_ARCHIVE = "sha256:fa6a21a2117e26ce08b6e0a635c475f31c9cd3a65b748cf45b792c3619bf3911"
DSA_APPLICATION = "742406f9a03c04866b24b34c1b6c2b66e680e8fc"
DSA_ROWS = "bebdf4c073cbd1a17e97f1db1bf0b805cfb6d4d3d401335e49d43c6b2c5a2ac6"
DSA_TAGS = "d7475e8bc6acf1c19dfeb93efd876ea5a00c74d62eedff1d5a1f548e378bd9d3"


def content(path, expected, scope=None):
    raw_archive = path.read_bytes()
    require(DIGEST.fullmatch(expected) and digest(raw_archive) == expected,
            "protected artifact digest mismatch")
    # Only read inert records. Never run the importer supplied by an archive.
    with tarfile.open(fileobj=io.BytesIO(raw_archive), mode="r:") as archive:
        members = archive.getmembers()
        require(members and members[0].name == "SHA256SUMS"
                and all(m.isreg() and m.mode == 0o600 and not m.name.startswith("/")
                        and ".." not in Path(m.name).parts for m in members), "unsafe pack")
        checks = json.load(archive.extractfile(members[0]))
        require(sorted(checks) == [m.name for m in members[1:]], "duplicate or missing files")
        for member in members[1:]:
            require(digest(archive.extractfile(member).read()) == "sha256:" + checks[member.name],
                    "content member digest mismatch")
        raw = archive.extractfile("content/astracode-v1/manifest.json").read()
        manifest = json.loads(raw)
        require(all(checks.get(k) == v for k, v in manifest["files"].items()), "stale manifest")
        review = json.load(archive.extractfile("verification/review.json"))
        if scope is not None:
            require(scope == DSA_SCOPE and expected == DSA_ARCHIVE, "unrecognized catalog approval")
            return dict(version=scope, scope=scope, manifest=digest(raw), artifact=expected,
                        application=DSA_APPLICATION, inventory=dict(dsa=250, tags=59, cases=8420),
                        definitions=DSA_ROWS, tags=DSA_TAGS, review="approved", release="approved")
        return dict(version=manifest["version"], manifest=digest(raw), artifact=expected,
                    application=manifest["application"], inventory=manifest["expected"],
                    review=review["application_moderation"], release=review["release"])


def build(selection, record, pack, version, acceptance=None):
    require(SHA.fullmatch(selection) and TAG.fullmatch(version), "exact selection and version required")
    if "scope" in pack:
        require(pack["scope"] == DSA_SCOPE and version == "v1.0.1", "wrong scoped release")
    files = snapshot(selection)
    release = json.loads(files["release.json"])
    payload = verify_selection(record, release)
    observed = acceptance["observed"] if acceptance is not None else selection
    require(SHA.fullmatch(observed), "invalid observed SHA")
    check_lineage(release["source"], selection, observed, "origin/develop")
    require(snapshot(observed) == files, "observed deployment changed")
    if acceptance is not None:
        validate_evidence(acceptance, selection, files, observed, datetime.now(timezone.utc))
    projected = render(files, release)
    return dict(target="s1", version=version, selection=selection, observed=observed,
                release=release, contract=payload["contract_version"],
                receipt=digest(canonical(record)), migrations=digest(canonical(payload["migration_package"])),
                desired={k: digest(v) for k, v in projected.items()}, content=pack,
                acceptance=digest(canonical(acceptance)) if acceptance is not None else None,
                recovery="verified-drained-s1-consistency-set-required",
                public_admission=False)


def blockers(plan):
    pack = plan["content"]
    result = []
    if not plan["acceptance"]:
        result.append("fresh S2 acceptance missing")
    if pack["application"] != plan["release"]["source"]:
        result.append("content not bound to selected application")
    if pack["release"] != "approved" or pack["review"] != "approved":
        result.append("content release or moderation outstanding")
    return result


def migration_files(package, contract):
    hashes = {name: digest(base64.b64decode(encoded, validate=True))[7:]
              for name, encoded in package.items()}
    hashes["release.version"] = digest(f"{contract}\n".encode())[7:]
    return hashes


def check_image(plan, receipt):
    payload = verify_selection(receipt, plan["release"])
    expected = migration_files(payload["migration_package"], plan["contract"])
    output = subprocess.check_output([
        "docker", "run", "--rm", "--network", "none", "--read-only", "--cap-drop", "ALL",
        "--security-opt", "no-new-privileges", "--user", "70:70", "--entrypoint", "sh",
        plan["release"]["images"]["migrate"], "-ec",
        "cd /migrations; sha256sum -c sha256sums >/dev/null; find . -type f -exec sha256sum {} +"
    ], text=True, timeout=120)
    actual = {}
    for line in output.splitlines():
        checksum, name = line.split("  ./", 1)
        require(name not in actual, "duplicate migration path")
        actual[name] = checksum
    require(actual.pop("sha256sums", None) and actual == expected, "migration image differs from receipt")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=["plan", "verify", "rehearse"])
    parser.add_argument("version")
    parser.add_argument("selection")
    parser.add_argument("receipt", type=Path)
    parser.add_argument("archive", type=Path)
    parser.add_argument("artifact_sha256")
    parser.add_argument("--scope", choices=[DSA_SCOPE])
    parser.add_argument("--acceptance", type=Path)
    parser.add_argument("--expected-plan")
    args = parser.parse_args()
    os.umask(0o077)
    pack = content(args.archive, args.artifact_sha256, args.scope)
    evidence = json.loads(args.acceptance.read_bytes()) if args.acceptance else None
    receipt = json.loads(args.receipt.read_bytes())
    plan = build(args.selection, receipt, pack, args.version, evidence)
    pin = digest(canonical(plan))
    if args.mode != "plan":
        require(args.expected_plan == pin, "inputs changed or missing plan digest")
    if args.mode == "rehearse":
        check_image(plan, receipt)
        with tempfile.TemporaryDirectory() as work:
            release = Path(work) / "release.json"
            release.write_bytes(canonical(plan["release"]))
            for mode in ("0", "1", "partial"):
                subprocess.run(["bash", "scripts/release/fresh-production.sh", release],
                               env=dict(os.environ, TEST_INTERRUPTION=mode), check=True,
                               stdout=subprocess.DEVNULL)
            subprocess.run(["bash", "infra/azure/recovery/test-seal.sh"], check=True,
                           stdout=subprocess.DEVNULL)
    print(json.dumps(dict(plan=plan, digest=pin, blockers=blockers(plan),
                          rehearsal="isolated database and encryption only" if args.mode == "rehearse" else None),
                     indent=2, sort_keys=True))
    if args.mode == "verify" and blockers(plan):
        raise SystemExit(1)


if __name__ == "__main__":
    main()
