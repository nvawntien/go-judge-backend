"""AstraCode v1 authoring. No direct database access or automatic publication."""
import argparse
import fcntl
import hashlib
import io
import json
import os
import re
import time
import zipfile
from pathlib import Path
from urllib.parse import urlsplit

import requests

from import_local import SOURCE, prepare

ROOT = SOURCE.parents[2]
PACK = ROOT / "content/astracode-v1"


def require(ok, message):
    if not ok:
        raise ValueError(message)


def digest(data):
    if not isinstance(data, bytes):
        data = json.dumps(data, sort_keys=True, separators=(",", ":")).encode()
    return hashlib.sha256(data).hexdigest()


def index(rows, key):
    result = {r[key]: r for r in rows}
    require(len(result) == len(rows), "duplicate identity")
    return result


def protected(folder, name, expected):
    data = (folder / ("full-" + name + ".json")).read_bytes()
    require(digest(data) == expected, "protected content drift")
    return json.loads(data)


def validate(folder=None):
    tags = index(json.loads((PACK / "tags.json").read_text()), "slug")
    index(list(tags.values()), "name")
    for slug, row in tags.items():
        require(re.fullmatch("[a-z0-9]+(-[a-z0-9]+)*", slug) and len(slug) <= 64
                and not slug.startswith("company-") and row["is_active"] is True
                and 0 < len(row["name"].strip()) <= 64 and 0 < len(row["description"].strip()) <= 255, slug)
    nodes = index(prepare(json.loads(SOURCE.read_text()), None)["nodes"], "id")
    quizzes = json.loads(SOURCE.with_name("quiz-drafts.json").read_text())
    for key, q in quizzes.items():
        require(key in nodes and q["track"] == "dsa" and q["question"].strip() and q["explanation"].strip()
                and type(q["correct_option"]) is int and 1 <= q["correct_option"] <= 4
                and len({x.strip().casefold() for x in q["options"] if x.strip()}) == len(q["options"]) == 4, key)
    problems = index(json.loads((PACK / "problems.json").read_text()), "key")
    for key, stub in list(problems.items()):
        if "protected_sha256" in stub:
            require(stub["body"]["track"] == "beyond-leetcode" and re.fullmatch(
                "[a-f0-9]{64}", stub["protected_sha256"]), "invalid protected pointer")
            if folder is not None:
                full = index(protected(folder, "problems", stub["protected_sha256"]), "key")
                require(full.keys() == problems.keys(), "private catalog mismatch")
                for slug, record in problems.items():
                    if "protected_sha256" not in record:
                        require(full[slug] == record, "unreviewed public draft")
                require(match(full[key]["body"], stub["body"]) and
                        match(full[key], {k:v for k,v in stub.items() if k not in ("body", "protected_sha256")}),
                        "protected metadata mismatch")
                problems[key] = full[key]
    index([r["body"] for r in problems.values() if "protected_sha256" not in r], "description")
    for key, row in problems.items():
        body = row["body"]
        require(re.sub("[^a-z0-9]+", "-", body["title"].lower()).strip("-") == key
                and body["difficulty"] in {"easy", "medium", "hard"}
                and ((row["node"] in nodes and body["track"] == "dsa") or
                     (row["node"] == "os-fairness" and body["track"] == "beyond-leetcode"))
                and 2 <= len(set(row["tags"])) == len(row["tags"]) <= 5
                and set(row["tags"]) <= tags.keys() and ("protected_sha256" in row or (body["constraints"] and body["hints"]))
                and ("protected_sha256" in row or all(body[f].strip() for f in ("description", "input_format", "output_format"))
                and body["examples"] and all(e[k].strip() for e in body["examples"]
                                             for k in ("input", "expected_output", "explanation"))), key)
    return tags, problems


def package(data):
    require(0 < len(data) <= 50 << 20, "archive size")
    with zipfile.ZipFile(io.BytesIO(data)) as z:
        count = len(z.infolist()) // 2
        expected = {f"{i}.{ext}" for i in range(1, count + 1) for ext in ("in", "out")}
        require(0 < count <= 1000 and len(z.infolist()) == len(expected)
                and set(z.namelist()) == expected and all(f.file_size for f in z.infolist())
                and sum(f.file_size for f in z.infolist()) <= 100 << 20 and z.testzip() is None, "invalid pairs")
        return count


class Ledger:
    def __init__(self, folder, target):
        self.path = folder / "ledger.json"
        self.lock = (folder / "import.lock").open("a")
        fcntl.flock(self.lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        self.data = json.loads(self.path.read_text()) if self.path.exists() else {"target": target, "rows": {}}
        require(self.data["target"] == target, "wrong target")
        self.rows = self.data["rows"]

    def save(self):
        tmp = self.path.with_suffix(".tmp")
        with tmp.open("w") as f:
            json.dump(self.data, f)
            f.flush()
            os.fsync(f.fileno())
        tmp.replace(self.path)
        fd = os.open(self.path.parent, os.O_DIRECTORY)
        try:
            os.fsync(fd)
        finally:
            os.close(fd)

    def once(self, key, content, write):
        require(key not in self.rows, key + " needs reconciliation")
        row = self.rows[key] = dict(digest=digest(content), state="pending")
        self.save()
        result = write()
        row.update(state="confirmed", id=result["id"])
        self.save()
        return result


class Client:
    def __init__(self, profile, target, production_pin=None):
        self.base = profile["origin"]
        url = urlsplit(self.base)
        require(profile["target"] == target and not (url.path or url.query or url.fragment or url.username)
                and ((target == "local" and url.scheme == "http" and url.hostname == "127.0.0.1")
                     or (target == "production" and self.base == "https://astracode.app"
                         and production_pin and re.fullmatch(r"sha256:[a-f0-9]{64}", production_pin)
                         and production_pin == profile.get("expected_plan"))
                     or (target == "staging" and url.scheme == "https" and url.netloc == "staging.astracode.app")),
                "target mismatch")
        self.local = target == "local"
        self.session = requests.Session()
        self.session.trust_env = False
        self.call("POST", "/auth/login", profile["login"])

    def call(self, method, path, body=None, expected=(200, 201), **kw):
        # Reads may retry transient gateway errors. A mutation always runs once.
        for attempt in range(3):
            time.sleep((0.08 if self.local else 0.5) if not attempt else 2 ** attempt)
            try:
                r = self.session.request(method, self.base + "/api/v1" + path, json=body, timeout=30,
                                         allow_redirects=False, **kw)
            except (requests.Timeout, requests.ConnectionError):
                if method != "GET" or attempt == 2:
                    raise
                continue
            if method != "GET" or r.status_code not in (502, 503, 504):
                break
        if r.status_code not in expected:
            raise RuntimeError(f"{method} {path} HTTP {r.status_code}")
        return r.json()["data"] if r.status_code != 404 else None


def match(row, wanted):
    return all(row.get(k) == v for k, v in wanted.items())


def taxonomy(call, tags, ledger, write, maximum):
    existing = index(call("GET", "/admin/tags")["items"], "slug")
    names = {x["name"].casefold() for x in existing.values()}
    missing = []
    for key, body in tags.items():
        if key in existing:
            require(match(existing[key], body), "tag conflict " + key)
        else:
            require(body["name"].casefold() not in names and "tag/"+key not in ledger.rows,
                    "tag conflict or uncertain create " + key)
            missing.append(key)
    print("tags matched", len(tags)-len(missing), "missing", len(missing), flush=True)
    if write and missing:
        for key in missing[:maximum]:
            body = tags[key]
            ledger.once("tag/"+key, body, lambda: call("POST", "/admin/tags", body))
        return taxonomy(call, tags, ledger, False, maximum)
    return existing


def drafts(call, rows, tags, ledger, folder, write):
    existing = []
    for page in range(1, 201):
        batch = call("GET", f"/admin/problems?page={page}&limit=50")
        existing.extend(batch["items"])
        if len(existing) >= batch["total"]:
            break
    require(len(existing) == batch["total"], "incomplete inventory")
    found = index(existing, "slug")
    for key, row in rows.items():
        data = (folder / key / "tests.zip").read_bytes()
        count = package(data)
        require(digest(data) == row["tests_sha256"], "archive drift")
        ident = "problem/" + key
        target = found.get(key)
        if not target:
            require(ident not in ledger.rows, "missing or uncertain draft")
            print(key, "create hidden")
            if not write:
                continue
            body = dict(row["body"], tag_ids=[tags[t]["id"] for t in row["tags"]])
            target = ledger.once(ident, row, lambda: call("POST", "/admin/problems", body))
        receipt = ledger.rows.get(ident, {})
        require(receipt.get("id") == target["id"] and receipt.get("digest") == digest(row), "unowned or changed draft")
        path = "/admin/problems/" + str(target["id"])
        current = call("GET", path)
        require(current["slug"] == key and match(current, row["body"])
                and sorted(x["slug"] for x in current["tags"]) == sorted(row["tags"]), "problem drift "+key)
        meta = call("GET", path+"/testcases", expected=(200, 404))
        token = "tests/" + key
        if not meta:
            require(current.get("is_hidden") and token not in ledger.rows, "unsafe upload")
            if not write:
                print(key, "needs package")
                continue
            ledger.once(token, data, lambda: call("POST", path+"/testcases",
                                                 files={"file": ("tests.zip", data, "application/zip")}))
            meta = call("GET", path+"/testcases")
        saved = ledger.rows.get(token, {})
        require(meta["test_count"] == count and meta["version"] == saved.get("version", 1) and meta["problem_id"] == current["id"]
                and meta["id"] == saved.get("id") and saved["digest"] == digest(data), "unconfirmed testcase version")
        print(key, "verified metadata", count, "hidden", bool(current.get("is_hidden")), flush=True)



def isolated_practice(target):
    """Only pre-activity local fixtures may verify hidden drafts via ordinary submissions."""
    import subprocess
    from urllib.parse import urlsplit
    if not target or target[0] != "local":
        return False
    url = urlsplit(target[1])
    if url.hostname != "127.0.0.1" or url.scheme != "http":
        return False

    def field(name, template):
        return subprocess.check_output(["docker", "inspect", "-f", template, name],
                                       timeout=10, text=True).strip()

    project = "learning-premium"
    gateway = project + "-envoy-1"
    service = project + "-learning-service-1"
    ports = json.loads(field(gateway, '{{json (index .NetworkSettings.Ports "8080/tcp")}}'))
    version = field(service, '{{range .Config.Env}}{{if eq . "LEARNING_SCHEMA_VERSION=2"}}yes{{end}}{{end}}')
    return (ports == [{"HostIp": "127.0.0.1", "HostPort": str(url.port)}] and version == "yes"
            and all(field(name, '{{index .Config.Labels "com.docker.compose.project"}}') == project
                    and field(name, "{{.State.Health.Status}}") == "healthy" for name in (gateway, service)))


def judge(call, rows, ledger, folder, submit):
    require(ledger.data["target"][0] != "production", "no ordinary submissions during S1 import")
    for key, row in rows.items():
        token = "judge/" + key
        pid = ledger.rows["problem/" + key]["id"]
        source = (folder / key / "solution.cpp").read_bytes()
        require(digest(source) == row["reference_sha256"], "reference drift")
        body = dict(problem_id=pid, language="CPP", source_code=source.decode())
        if token not in ledger.rows:
            require(submit, "no previous submission")
            current = call("GET", "/admin/problems/" + str(pid))
            published = ledger.rows.get("publish/" + key, {})
            if not isolated_practice(ledger.data["target"]):
                require(published.get("state") == "confirmed" and published.get("id") == pid
                        and published.get("digest") == digest(row) and not current.get("is_hidden")
                        and current.get("slug") == key and match(current, row["body"]),
                        "hidden drafts require isolated reference verification")
            ledger.once(token, body, lambda: call("POST", "/submissions", body))
        receipt = ledger.rows[token]
        require(receipt["digest"] == digest(body) and receipt.get("id"), "uncertain submission")
        for _ in range(25):
            result = call("GET", "/admin/submissions/" + str(receipt["id"]))
            if result["status"] not in ("PENDING", "JUDGING"):
                break
            time.sleep(1)
        print(key, result["status"], result.get("passed_test_count"), result.get("testcase_version"), flush=True)
        require(result["status"] == "ACCEPTED" and match(result, body) and result["id"] == receipt["id"]
                and result["current_attempt_id"] and result["testcase_version"] == ledger.rows["tests/"+key].get("version", 1)
                and result["passed_test_count"] == result["executed_test_count"] == result["total_test_count"]
                == package((folder / key / "tests.zip").read_bytes())
                and result["dataset_checksum"] in (row["tests_sha256"], "sha256:" + row["tests_sha256"]),
                "unverified Judge receipt")
        proof = {k: result[k] for k in ("current_attempt_id", "testcase_version", "passed_test_count",
                                         "dataset_checksum", "runtime_ms", "memory_kb")}
        require(receipt.get("proof", proof) == proof, "attempt changed")
        receipt["proof"] = proof
        ledger.save()



def supplemental(folder, name, tags, existing):
    batches = json.loads((PACK / "batches.json").read_bytes())
    require(name in batches and re.fullmatch(r"work-[a-z0-9-]+", name), "unknown or reserved batch")
    meta = batches[name]
    require(meta["track"] == "dsa", "DSA staff batch required")
    path = folder / name
    require(path.resolve() == path, "batch path drift")
    data = (path / "rows.json").read_bytes()
    require(digest(data) == meta["sha256"], "batch hash mismatch")
    rows = index(json.loads(data), "key")
    require(len(rows) == meta["count"] and 1 <= len(rows) <= 20
            and existing.keys().isdisjoint(rows), "batch size or key collision")
    total = 0
    for k, row in rows.items():
        body = row["body"]
        require(body["track"] == "dsa" and body["difficulty"] in ("easy", "medium", "hard")
                and re.sub("[^a-z0-9]+", "-", body["title"].lower()).strip("-") == k
                and 2 <= len(set(row["tags"])) == len(row["tags"]) <= 5
                and set(row["tags"]) <= tags.keys() and body["examples"] and body["constraints"]
                and all(body[x].strip() for x in ("description", "input_format", "output_format")), k)
        archive = (path / k / "tests.zip").read_bytes()
        require(digest(archive) == row["tests_sha256"]
                and digest((path / k / "solution.cpp").read_bytes()) == row["reference_sha256"],
                "batch artifacts changed")
        total += package(archive)
    require(total == meta["cases"], "batch testcase count drift")
    return rows, meta["sha256"]


def verify_local(folder, rows, tags, artifacts=None):
    require(folder.stat().st_mode & 0o077 == 0 and not folder.is_relative_to(ROOT),
            "private local proof directory required")
    profile = json.loads((folder / "profile.json").read_text())
    local = Client(profile, "local")
    book = Ledger(folder, ["local", profile["origin"], digest(profile["login"]["identifier"])])
    try:
        require(isolated_practice(book.data["target"]), "unknown local Judge fixture")
        needed = {t: tags[t] for row in rows.values() for t in row["tags"]}
        actual = taxonomy(local.call, needed, book, False, 0)
        drafts(local.call, rows, actual, book, artifacts or folder.parent, False)
        judge(local.call, rows, book, artifacts or folder.parent, False)
        return {k: digest(row) for k, row in rows.items()
                if book.rows["problem/"+k]["digest"] == digest(row)
                and book.rows["tests/"+k]["digest"] == row["tests_sha256"]}
    finally:
        book.lock.close()


def reviewed_catalog():
    pointers = {r["protected_sha256"] for r in json.loads((PACK / "problems.json").read_bytes())
                if "protected_sha256" in r}
    require(len(pointers) == 1, "missing or conflicting catalog digests")
    return pointers.pop()


def production_proof(ledger, key, row):
    # A portable Judge check proves the exercise bytes only. Test IDs and
    # versions always come from this installation's confirmed upload.
    proof = ledger.pack_proofs.get(key, {})
    approval = ledger.rows.get("publish/" + key, {})
    upload = ledger.rows.get("tests/" + key, {})
    require(proof.get("definition") == digest(row) and proof["source"] == row["reference_sha256"]
            and proof["dataset"] == upload.get("digest") == row["tests_sha256"]
            and upload.get("state") == "confirmed" and upload.get("id")
            and (row["body"]["track"] == "dsa" or
                 (row["body"]["track"] == "beyond-leetcode" and approval.get("review_id")
                  and approval.get("decision_id") and approval.get("state") == "confirmed"
                  and approval.get("digest") == digest(row))), "production test package or Judge proof mismatch")
    return dict(dataset_checksum=proof["dataset"], passed_test_count=proof["cases"],
                testcase_version=upload.get("version", 1))


def publish_staff(call, rows, ledger, reviewed, local=None, batch=None):
    expected = reviewed_catalog() if batch is None else batch
    require(expected == reviewed, "review digest mismatch")
    for key, row in rows.items():
        require(not any(t.startswith("company-") for t in row["tags"]), "interview workflow required")
        proof = ledger.rows.get("judge/"+key, {}).get("proof")
        verified = (ledger.data["target"][0] == "staging" and row["body"]["track"] == "dsa"
                    and (local or {}).get(key) == digest(row))
        if ledger.data["target"][0] == "production":
            production_proof(ledger, key, row)
        else:
            require(proof or verified, "missing verified Judge receipt")
        pid = ledger.rows["problem/"+key]["id"]
        path = "/admin/problems/" + str(pid)
        current = call("GET", path)
        require(current["slug"] == key and match(current, row["body"])
                and sorted(x["slug"] for x in current["tags"]) == sorted(row["tags"]),
                "draft changed before publication")
        meta = call("GET", path+"/testcases")
        require(meta["version"] == ledger.rows["tests/"+key].get("version", 1) and meta["id"] == ledger.rows["tests/"+key]["id"], "testcase drift")
        token = "publish/" + key
        if current.get("is_hidden"):
            ledger.once(token, row, lambda: call("PATCH", path+"/publish"))
        require(ledger.rows.get(token, {}).get("digest") == digest(row), "unconfirmed publication")
        public = call("GET", "/me/problems/"+key)
        require(public["id"] == pid and match(public, row["body"]) and not public.get("is_hidden")
                and sorted(x["slug"] for x in public["tags"]) == sorted(row["tags"]), "readback mismatch")
        print("verified public", key)


def scoped_problems(action, problems, proofs):
    require(action in ("plan", "tags", "drafts", "publish-staff", "validate"),
            "action outside approved DSA scope")
    rows = {k: row for k, row in problems.items() if k in proofs}
    require(rows and all(row["body"]["track"] == "dsa" and digest(row) == proofs[k]["definition"]
                         for k, row in rows.items()), "unapproved DSA definition")
    return rows


if __name__ == "__main__":
    os.umask(0o077)
    p = argparse.ArgumentParser()
    p.add_argument("action", choices=["validate", "interview-plan", "interview-drafts", "interview-submit", "interview-confirm", "plan", "tags", "drafts", "judge", "publish-staff", "design", "design-plan", "quiz-drafts", "quizzes", "roadmap-plan", "roadmap-draft", "roadmap-publish"])
    p.add_argument("--target", required=True, choices=["local", "staging", "production"])
    p.add_argument("--expected-plan", help="Reviewed S1 application and content plan digest")
    p.add_argument("--private", type=Path, required=True)
    p.add_argument("--limit", type=int, choices=range(1, 21), default=10)
    p.add_argument("--reviewed-sha256")
    p.add_argument("--verified-local", type=Path)
    from edition import COURSES
    p.add_argument("--course", choices=["dsa", *COURSES], default="dsa")
    p.add_argument("--batch")
    p.add_argument("--only", nargs="+", help="Exact exercise slugs in this batch")
    p.add_argument("--prior-sha256")
    args = p.parse_args()
    if args.action.startswith("interview-"):
        from interviews import GROUPS, run
        require(args.course in GROUPS, "unknown interview course")
    else:
        require(args.course == "dsa" or args.action.startswith("roadmap-"), "unexpected course")
    from manifest import inventory
    require(json.loads((PACK / "manifest.json").read_bytes()) == inventory(), "manifest drift")
    folder = args.private.resolve()
    require(not folder.is_relative_to(ROOT) and folder.stat().st_mode & 0o077 == 0, "private directory required")
    pin = None
    scoped_tags = None
    if args.target == "production":
        require(args.action != "judge" and not args.verified_local, "no learner submissions or copied ledgers on S1")
        from release_check import production_proofs
        pin = args.expected_plan
        proofs, scoped_tags = production_proofs(folder, pin)
    else:
        require(args.expected_plan is None, "S1 plan is production only")
    tags, problems = validate(folder.parent)
    artifacts = folder.parent
    batch = None
    if args.batch:
        require(args.action in ("plan", "drafts", "judge", "publish-staff", "validate"),
                "batch unsupported for action")
        problems, batch = supplemental(artifacts, args.batch, tags, problems)
        artifacts = artifacts / args.batch
    if scoped_tags is not None:
        tags = scoped_tags
        problems = scoped_problems(args.action, problems, proofs)
    if args.only:
        require(args.action in ("plan", "drafts", "judge", "publish-staff")
                and len(set(args.only)) == len(args.only) <= args.limit
                and set(args.only) <= problems.keys(), "invalid exercise selection")
        problems = {slug: problems[slug] for slug in args.only}
    if args.action in ("drafts", "judge", "publish-staff"):
        require(len(problems) <= args.limit, "use --only for a bounded batch")
    if args.action == "validate":
        from coursework import summarize
        require(summarize(folder.parent) == json.loads((PACK / "programs.json").read_bytes()),
                "protected coursework drift")
        for name in ("design", "os"):
            stub = json.loads((PACK / (name + ".json")).read_bytes())
            expected = stub.pop("protected_sha256")
            require(match(protected(folder.parent, name, expected), stub), name + " metadata drift")
        for key, row in problems.items():
            files = artifacts / key
            data = (files / "tests.zip").read_bytes()
            require(package(data) and digest(data) == row["tests_sha256"]
                    and digest((files / "solution.cpp").read_bytes()) == row["reference_sha256"],
                    "protected exercise drift " + key)
        print("source validated", len(tags), len(problems))
    else:
        profile = json.loads((folder / "profile.json").read_text())
        identity = [args.target, profile["origin"], digest(profile["login"]["identifier"])]
        ledger = Ledger(folder, identity + ([profile["artifact_sha256"]] if pin else []))
        if pin:
            ledger.pack_proofs = proofs
        call = Client(profile, args.target, pin).call
        if args.action.startswith("interview-"):
            run(call, ledger, folder.parent, args.course, tags, args.action, args.limit, args.reviewed_sha256)
            raise SystemExit(0)
        if args.action.startswith("roadmap-"):
            from edition import deliver
            deliver(call, problems, ledger, args.action, args.prior_sha256, args.reviewed_sha256, args.course)
            raise SystemExit(0)
        if args.action in ("design", "design-plan", "quiz-drafts", "quizzes"):
            from proposals import design, quizzes
            if args.action in ("quizzes", "quiz-drafts"):
                drafts_only = args.action == "quiz-drafts"
                if drafts_only:
                    require(args.reviewed_sha256 == digest((PACK / "programs.json").read_bytes()),
                            "reviewed coursework required")
                quizzes(call, ledger, folder.parent, args.limit if drafts_only else None)
            else:
                design(call, ledger, folder.parent, args.limit, args.action == "design-plan")
            raise SystemExit(0)
        if args.action == "publish-staff":
            require(args.reviewed_sha256 == (batch or reviewed_catalog()), "review mismatch")
            require(problems and all("problem/"+k in ledger.rows for k in problems), "missing draft")
        actual = taxonomy(call, tags, ledger, args.action == "tags", args.limit)
        if args.action != "tags":
            drafts(call, problems, actual, ledger, artifacts, args.action == "drafts")
        if args.action == "judge":
            judge(call, problems, ledger, artifacts, True)
        if args.action == "publish-staff":
            if pin:
                publish_staff(call, problems, ledger, args.reviewed_sha256, batch=batch)
                raise SystemExit(0)
            pending = {k: r for k, r in problems.items() if "judge/"+k not in ledger.rows}
            require(not pending or (args.target == "staging" and args.verified_local
                                    and args.verified_local.resolve().parent == folder.parent
                                    and all(r["body"]["track"] == "dsa" for r in pending.values())),
                    "target Judge proof or isolated local DSA proof required")
            local = verify_local(args.verified_local.resolve(), pending, tags, artifacts) if pending else {}
            require(local.keys() == pending.keys(), "incomplete proof")
            judge(call, {k: r for k, r in problems.items() if k not in pending}, ledger, artifacts, False)
            for k, row in problems.items():
                publish_staff(call, {k: row}, ledger, args.reviewed_sha256, local, batch)
                if k in pending:
                    judge(call, {k: row}, ledger, artifacts, True)
