"""Publish attributed, original readings only in the local synthetic pilot."""
import argparse
import json
from pathlib import Path

from beyond.pilot import PILOT
from beyond.sources import PINS, blob, sha
from learning_fixture import accounts, api, premium, root, session

SOURCES = {
    "ods": "Pat Morin, Open Data Structures, Array-Based Lists",
    "cp-algorithms": "CP-Algorithms contributors, Binary search",
    "ostep": "Operating Systems: Three Easy Pieces, scheduling exercises",
    "networking": "Beej’s Guide to Networking Concepts, IP routing",
}


def request(method, path, data=None, allowed=(200, 201)):
    r = session.request(method, api + path, json=data, timeout=15, allow_redirects=False)
    if r.status_code not in allowed:
        raise RuntimeError(f"{method} {path.split('/')[1]} HTTP {r.status_code}")
    return r.json()["data"] if r.ok else None


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("sources", type=Path)
    parser.add_argument("manifest", type=Path)
    args = parser.parse_args()
    if not premium or api != "http://127.0.0.1:8280/api/v1":
        raise SystemExit("Premium fixture required")
    refs = json.loads(args.manifest.read_text())["references"]
    links = {}
    for key, title in SOURCES.items():
        repo, commit, path = PINS[key]
        url = f"https://github.com/{repo}/blob/{commit}/{path}"
        if refs[key] != dict(url=url, sha256=sha(blob(args.sources, key, path))):
            raise ValueError("unverified reading source")
        links[key] = dict(title=title, url=url)
    request("POST", "/auth/login", dict(identifier="lesson_staff",
                                      password=json.loads(accounts.read_text())["lesson_staff"]))
    base = "/admin/learning/roadmaps"
    dsa = dict(id="array-search", title="Searching sorted arrays", track="dsa", published=True,
               nodes=[dict(id="indices", title="Indexing an array", prerequisites=[], practice=[],
                           resources=[links["ods"]], reading=(
                               "An array stores equal-sized elements side by side. At eight bytes per element, "
                               "index 3 starts 24 bytes after the base. Reading a known index takes constant time. "
                               "Inserting at index 3 in a packed list of ten elements shifts seven elements.")),
                      dict(id="boundary", title="Finding the first match", prerequisites=["indices"],
                           resources=[links["cp-algorithms"]], practice=[], reading=(
                               "Keep a half-open search interval [lo, hi). To find the first element at least x, "
                               "discard through mid if a[mid] is smaller than x. Otherwise move hi to mid. "
                               "When lo equals hi, the boundary is known. In [2, 5, 5, 9], x = 5 returns index 1. "
                               "A target above 9 returns 4, the position just past the last element."))])
    existing = request("GET", base + "/" + dsa["id"], allowed=(200, 404))
    if existing is None:
        request("POST", base, dsa)
    if request("GET", base + "/" + dsa["id"]) != dsa:
        raise ValueError("unrelated DSA lesson or conflicting content")
    rows = json.loads((root / "beyond.json").read_text())
    for item, key in zip(PILOT[:2], ("ostep", "networking")):
        row = rows[item.key]
        path = base + "/" + item.key
        current = request("GET", path)
        expected = dict(id=item.key, title=item.topic, track="beyond-leetcode", published=True,
                        nodes=[dict(id="practice", title=item.title, prerequisites=[], resources=[],
                                    reading=item.reading, practice=[dict(kind="quiz", id=row["quiz"]),
                                                                  dict(kind="problem", id=str(row["id"]))])])
        unchanged = current == expected
        expected["nodes"][0]["resources"] = [links[key]]
        if unchanged:
            request("PUT", path, expected)
        if request("GET", path) != expected:
            raise ValueError("conflicting topic content")
    print("Pinned reading references verified through staff API")


if __name__ == "__main__":
    main()
