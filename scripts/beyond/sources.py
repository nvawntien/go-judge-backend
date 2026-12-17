"""Offline source inventory. Read pinned Git blobs, never extract or execute dataset files."""
import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import zipfile

PINS = {
    "cses": ("ntanthedev/CSES-Problems-set", "dbc77ad8d2f7438379c46975f9ecc9dcb069c251", "README.MD"),
    "ods": ("patmorin/ods", "9d22c44906dda2017b2ef0c762025bee644b58aa", "latex/arrays.tex"),
    "cp-algorithms": ("cp-algorithms/cp-algorithms", "8aa4f0091d8289f5de08ba13668c1873be2694f8", "src/num_methods/binary_search.md"),
    "ostep": ("remzi-arpacidusseau/ostep-homework", "afb36ca8ddbf81d847d18f6bd18a87f0a18667f2", "cpu-sched/README.md"),
    "networking": ("beejjorgensen/bgnet0", "9ce26dc8b0261a225dec27dd79aeaa7646e76999", "src/bgnet0_part_1800_routing.md"),
}


def validate_zip(data):
    if len(data) > 50 << 20:
        raise ValueError("oversized ZIP")
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        entries = archive.infolist()
        if not 2 <= len(entries) <= 2000 or sum(f.file_size for f in entries) > 100 << 20:
            raise ValueError("invalid package size")
        expected = {f"{n}.{suffix}" for n in range(1, len(entries)//2+1) for suffix in ("in", "out")}
        if len(entries) != len(expected) or set(archive.namelist()) != expected:
            raise ValueError("require unique contiguous pairs")
        for item in entries:
            if (stat.S_IFMT(item.external_attr >> 16) not in (0, stat.S_IFREG)
                    or item.flag_bits & 1 or item.compress_type not in (zipfile.ZIP_STORED, zipfile.ZIP_DEFLATED)):
                raise ValueError("unsupported ZIP member")
            with archive.open(item) as stream:
                total = 0
                while chunk := stream.read(1 << 16):
                    total += len(chunk)
                if total != item.file_size or total == 0:
                    raise ValueError("empty or truncated testcase")
        return len(entries)//2


def git(directory, *args):
    return subprocess.check_output(["git", "--no-replace-objects", "-C", directory, *args],
                                   env={**os.environ, "GIT_NO_LAZY_FETCH": "1"})


def blob(root, key, path):
    commit = PINS[key][1]
    data = git(root/key, "cat-file", "blob", f"{commit}:{path}")
    if not data:
        raise ValueError("empty source file")
    return data


def sha(data):
    return hashlib.sha256(data).hexdigest()


def exclusions(readme, checker):
    listed = set(re.findall(rb"^\| ([0-9]{4}) ", readme, re.M))
    listed = {v.decode() for v in listed}
    marked = {x for x in json.loads(checker) if x.isdigit()}
    if len(listed) != 86 or len(marked) != 80 or not marked <= listed:
        raise ValueError("unexpected checker inventory")
    return listed


def inventory(root):
    refs = {}
    for key, (repo, commit, path) in PINS.items():
        if git(root/key, "rev-parse", "HEAD").decode().strip() != commit:
            raise ValueError("wrong revision for " + key)
        refs[key] = dict(url=f"https://github.com/{repo}/blob/{commit}/{path}",
                         sha256=sha(blob(root, key, path)))
    skip = exclusions(blob(root, "cses", "README.MD"), blob(root, "cses", "CHECKER_MANIFEST.json"))
    paths = git(root/"cses", "ls-tree", "-rz", "--name-only", PINS["cses"][1]).decode().split("\0")
    jobs = {}
    for path in paths:
        match = re.fullmatch(r"([^/]+)/([0-9]{4})_[^/]+/tests_\2\.zip", path)
        if not match:
            continue
        group, number = match.groups()
        if number in jobs:
            raise ValueError("duplicate task identity")
        jobs[number] = (group, path)
    if len(jobs) != 400 or not skip <= jobs.keys():
        raise ValueError("incomplete source inventory")
    items, held = {}, {}
    for number, (group, path) in sorted(jobs.items()):
        if number in skip or "interactive" in group.lower():
            continue
        tests = blob(root, "cses", path)
        try:
            pairs = validate_zip(tests)
        except (ValueError, zipfile.BadZipFile):
            held[number] = "verify package integrity and output requirements"
            continue
        statement = path.rsplit("/", 1)[0] + "/statement_en.md"
        items[number] = dict(source=f"https://cses.fi/problemset/task/{number}/",
                             statement=statement, statement_sha256=sha(blob(root, "cses", statement)),
                             tests=path, tests_sha256=sha(tests), pairs=pairs)
    return dict(references=refs, excluded=sorted(skip), held=held, candidates=items)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("sources", type=Path)
    parser.add_argument("destination", type=Path)
    args = parser.parse_args()
    manifest = inventory(args.sources)
    with args.destination.open("x") as out:
        json.dump(manifest, out, sort_keys=True, indent=2)
        out.write("\n")
    print("Standard candidates", len(manifest["candidates"]), "excluded", len(manifest["excluded"]),
          "held", len(manifest["held"]), "pairs", sum(x["pairs"] for x in manifest["candidates"].values()))
