"""Build and verify a portable protected snapshot from an explicit file inventory."""
import argparse
import io
import json
import os
import tarfile
import tempfile
from pathlib import Path, PurePosixPath

from pack import ROOT, digest, require


def name_ok(name):
    path = PurePosixPath(name)
    return (not path.is_absolute() and str(path) == name and ".." not in path.parts
            and not any(s.startswith(".") for s in path.parts)
            and path.name not in {"profile.json", "ledger.json", "classified.json", "accounts.json",
                                  "decision-pointers.json"}
            and path.suffix in {".py", ".cpp", ".json", ".md", ".zip", ".txt"})


def verify(path, expected):
    return inspect_archive(path.read_bytes(), expected)


def inspect_archive(data, expected, destination=None):
    require(digest(data) == expected, "outer digest mismatch")
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:") as archive:
        members = archive.getmembers()
        require(members and members[0].name == "SHA256SUMS" and all(
            m.isreg() and m.mode == 0o600 for m in members), "unexpected member")
        checks = json.loads(archive.extractfile(members[0]).read())
        require(checks and sorted(checks) == [m.name for m in members[1:]], "inventory mismatch")
        for m in members[1:]:
            require(name_ok(m.name) and digest(archive.extractfile(m).read()) == checks[m.name],
                    "unsafe or changed member")
        if destination is not None:
            archive.extractall(destination, filter="data")
        return len(checks)


def restore(path, expected, destination):
    """Restore once, without reading target profiles or executing packaged code."""
    from release_check import check

    parent = destination.parent.resolve(strict=True)
    require(not parent.is_relative_to(ROOT) and parent.stat().st_mode & 0o077 == 0
            and destination.name not in ("", ".", ".."), "private parent outside checkout required")
    target = parent / destination.name
    # Reserve the path exclusively. A previous import may contain a live ledger.
    target.mkdir(mode=0o700)
    try:
        with tempfile.TemporaryDirectory(dir=target) as scratch:
            payload = Path(scratch)
            count = inspect_archive(path.read_bytes(), expected, payload)
            # Restoration is offline. S1 still recomputes eligibility before login.
            manifest = payload / "content/astracode-v1/manifest.json"
            if manifest.exists() and json.loads(manifest.read_bytes())["publication"] == "approved":
                data = json.loads(manifest.read_bytes())
                check(payload, approved=dict(application=data["application"], version=data["version"],
                                             manifest="sha256:" + digest(manifest.read_bytes())))
            else:
                check(payload)
            payload.rename(target / "payload")
    except BaseException:
        if not any(target.iterdir()):
            target.rmdir()
        raise
    return count


def build(folder, target, files):
    require(not folder.is_relative_to(ROOT) and not target.is_relative_to(ROOT)
            and all(d.stat().st_mode & 0o077 == 0 for d in (folder, target.parent)),
            "use private directories outside the checkout")
    require(files and all(name_ok(n) and (folder/n).resolve() == folder/n for n in files),
            "invalid inventory")
    tmp = target.with_suffix(".partial")
    with tmp.open("xb") as raw:
        os.fchmod(raw.fileno(), 0o600)
        with tarfile.open(fileobj=raw, mode="w") as archive:
            for name in ["SHA256SUMS"] + sorted(files):
                if name == "SHA256SUMS":
                    data = json.dumps(files, sort_keys=True).encode()
                else:
                    data = (folder/name).read_bytes()
                    require(digest(data) == files[name], "changed input " + name)
                info = tarfile.TarInfo(name)
                info.size, info.mode = len(data), 0o600
                archive.addfile(info, io.BytesIO(data))
        raw.flush()
        os.fsync(raw.fileno())
    checksum = digest(tmp.read_bytes())
    verify(tmp, checksum)
    os.link(tmp, target)
    tmp.unlink()
    return checksum


if __name__ == "__main__":
    os.umask(0o077)
    p = argparse.ArgumentParser()
    p.add_argument("archive", type=Path)
    options = p.add_mutually_exclusive_group(required=True)
    options.add_argument("--inventory", type=Path)
    options.add_argument("--verify")
    p.add_argument("--restore", type=Path, help="new private directory for a verified candidate")
    args = p.parse_args()
    if args.restore is not None:
        if not args.verify:
            p.error("--restore requires --verify")
        print("restored files", restore(args.archive, args.verify, args.restore))
        raise SystemExit(0)
    if args.verify:
        print("verified files", verify(args.archive, args.verify))
    else:
        print(build(args.inventory.resolve().parent, args.archive.resolve(),
                    json.loads(args.inventory.read_bytes())))
