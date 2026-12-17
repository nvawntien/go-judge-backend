"""Recover an authenticated consistency set into a fresh offline private directory."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tarfile
import tempfile

PARTS = {"postgres", "objects", "redis", "kafka", "k3s", "runtime", "release"}


def require(ok):
    if not ok:
        raise ValueError("recovery integrity check failed")


def checksum(stream):
    return hashlib.file_digest(stream, "sha256").hexdigest()


def unpack(stream, root):
    hashes = {}
    seen = set()
    with tarfile.open(fileobj=stream, mode="r|") as archive:
        for member in archive:
            path = Path(member.name)
            require(not path.is_absolute() and ".." not in path.parts and path.parts
                    and member.name == str(path) and path not in seen
                    and (path.parts[0] in PARTS or member.name == "SHA256SUMS")
                    and (member.isdir() or member.isreg()))
            seen.add(path)
            target = root / path
            if member.isdir():
                target.mkdir(mode=0o700, parents=True, exist_ok=True)
                continue
            target.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
            source = archive.extractfile(member)
            sha = hashlib.sha256()
            with target.open("xb") as out:
                while chunk := source.read(1024 * 1024):
                    out.write(chunk)
                    sha.update(chunk)
            hashes[member.name] = sha.hexdigest()
    hashes.pop("SHA256SUMS")
    expected = {}
    for line in (root / "SHA256SUMS").read_text().splitlines():
        digest, name = line.split("  ", 1)
        require(name not in expected)
        expected[name] = digest
    require(expected == hashes and {Path(n).parts[0] for n in hashes} == PARTS)
    release = json.loads((root / "release/release.json").read_bytes())
    promotion = json.loads((root / "release/promotion.json").read_bytes())
    point = json.loads((root / "release/consistency.json").read_bytes())
    require(point["slot"] == "s1" and point["drained"] is True and point["sealed"] is True
            and release["bundle"] == promotion["bundle"]
            and promotion["desired"]["release.json"] == "sha256:" + hashes["release/release.json"])


def restore(ciphertext, expected, target):
    require(re.fullmatch("[a-f0-9]{64}", expected) and target.parent.stat().st_mode & 0o077 == 0)
    with ciphertext.open("rb") as source:
        require(checksum(source) == expected)
        source.seek(0)
        target.mkdir(mode=0o700)
        with tempfile.TemporaryDirectory(dir=target) as temp:
            root = Path(temp)
            with subprocess.Popen(["gpg", "--batch", "--no-auto-key-retrieve", "--decrypt"],
                                  stdin=source, stdout=subprocess.PIPE) as process:
                unpack(process.stdout, root)
                # Consume the remaining tar record padding before waiting on GPG.
                while chunk := process.stdout.read(65536):
                    require(not any(chunk))
                require(process.wait() == 0)
            with ciphertext.open("rb") as current:
                require(checksum(current) == expected)
            root.rename(target / "verified")


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("ciphertext", type=Path)
    parser.add_argument("sha256")
    parser.add_argument("destination", type=Path)
    args = parser.parse_args()
    restore(args.ciphertext, args.sha256, args.destination)
    print("Recovered files verified. Database verification and isolated startup still required.")
