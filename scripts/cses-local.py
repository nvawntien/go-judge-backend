"""One CSES pilot, exclusively in the isolated local fixture. No external writes."""
import argparse
import json
import os
from pathlib import Path
import time

from beyond.sources import PINS, blob, exclusions, sha, validate_zip
from learning_fixture import accounts, api, premium, root, session

os.umask(0o077)
NUMBER = "1068"
SOURCE = "https://cses.fi/problemset/task/1068/"
REFERENCE = """package main
import "fmt"
func main(){
 var n int64
 fmt.Scan(&n)
 for {
  fmt.Print(n)
  if n==1 {break}
  fmt.Print(" ")
  if n%2==0 {n/=2} else {n=n*3+1}
 }
 fmt.Println()
}
"""


def request(method, path, data=None, **kwargs):
    r = session.request(method, api + path, json=data, timeout=60, allow_redirects=False, **kwargs)
    if r.status_code not in (200, 201):
        raise RuntimeError(f"{method} {path.split('/')[1]} HTTP {r.status_code}")
    return r.json().get("data") if r.content else None


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("sources", type=Path)
    parser.add_argument("manifest", type=Path)
    args = parser.parse_args()
    if not premium or api != "http://127.0.0.1:8280/api/v1":
        raise SystemExit("local Premium fixture required")
    manifest = json.loads(args.manifest.read_text())
    skip = exclusions(blob(args.sources, "cses", "README.MD"),
                      blob(args.sources, "cses", "CHECKER_MANIFEST.json"))
    row = manifest["candidates"][NUMBER]
    folder = "Introductory Problems/1068_Weird Algorithm/"
    package = blob(args.sources, "cses", folder + "tests_1068.zip")
    statement = blob(args.sources, "cses", folder + "statement_en.md")
    if (NUMBER in skip or row["source"] != SOURCE or row["tests_sha256"] != sha(package)
            or row["statement_sha256"] != sha(statement) or row["pairs"] != validate_zip(package)):
        raise SystemExit("source mismatch")
    state = root / "cses-1068.json"
    saved = json.loads(state.read_text()) if state.exists() else {"revision": PINS["cses"][1]}
    if saved["revision"] != PINS["cses"][1]:
        raise SystemExit("revision conflict")

    def save():
        tmp = state.with_suffix(".tmp")
        tmp.write_text(json.dumps(saved))
        tmp.replace(state)

    def login(name):
        session.cookies.clear()
        request("POST", "/auth/login", dict(identifier=name, password=json.loads(accounts.read_text())[name]))

    login("lesson_staff")
    if "id" not in saved:
        data = request("POST", "/admin/problems", dict(
            title="CSES 1068 Weird Algorithm", track="dsa", difficulty="easy",
            description="Starting at n, halve even values and replace odd values with three times "
                        "the value plus one. Stop on reaching 1. Include both endpoints.\n\n"
                        "Adapted from CSES Problem Set, Weird Algorithm, CC BY-SA 4.0. " + SOURCE,
            input_format="Read a positive integer n.", output_format="Print the sequence separated by spaces.",
            examples=[dict(input="2", expected_output="2 1")], constraints=["1 <= n <= 1000000"],
            hints=[], time_limit=1000, memory_limit=512))
        saved["id"] = data["id"]
        save()
    path = f"/admin/problems/{saved['id']}"
    if not saved.get("uploaded"):
        request("POST", path + "/testcases", files={"file": ("tests.zip", package, "application/zip")})
        saved["uploaded"] = True
        save()
    if not saved.get("published"):
        request("PATCH", path + "/publish")
        saved["published"] = True
        save()
    login("lesson_user")
    if not saved.get("submission"):
        if saved.get("started"):
            raise RuntimeError("reconcile submission history before resuming")
        saved["started"] = True
        save()
        result = request("POST", "/submissions", dict(problem_id=saved["id"], language="GO",
                                                     source_code=REFERENCE))
        saved["submission"] = result["id"]
        save()
    for _ in range(30):
        status = request("GET", f"/submissions/{saved['submission']}")["status"]
        if status not in ("PENDING", "JUDGING"):
            break
        time.sleep(1)
    if status != "ACCEPTED":
        raise RuntimeError("pilot verdict " + status)
    print("CSES 1068", status, "verified package pairs", row["pairs"])


if __name__ == "__main__":
    main()
