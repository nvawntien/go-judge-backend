"""Publish only original pilot content in the isolated loopback Premium fixture."""
import hashlib
import io
import json
import os
import subprocess
import time
import uuid
import zipfile
from dataclasses import asdict

from beyond.pilot import PILOT
from learning_fixture import accounts, api, premium, root, session

os.umask(0o077)
if not premium or api != "http://127.0.0.1:8280/api/v1":
    raise SystemExit("requires prepare-premium and learning-seed.py")
state = root / "beyond.json"
saved = json.loads(state.read_text()) if state.exists() else {}


def save():
    tmp = state.with_suffix(".tmp")
    tmp.write_text(json.dumps(saved))
    tmp.replace(state)


def request(method, path, data=None, expected=(200, 201), **kwargs):
    r = session.request(method, api + path, json=data, timeout=30, allow_redirects=False, **kwargs)
    if r.status_code not in expected:
        raise RuntimeError(f"{method} {path.split('/')[1]} HTTP {r.status_code}")
    return r.json().get("data") if r.content and r.ok else None


def login(name):
    session.cookies.clear()
    request("POST", "/auth/login", dict(identifier=name, password=json.loads(accounts.read_text())[name]))


def publish(lesson):
    digest = hashlib.sha256(json.dumps(asdict(lesson), sort_keys=True).encode()).hexdigest()
    row = saved.setdefault(lesson.key, dict(digest=digest))
    if row["digest"] != digest:
        raise RuntimeError("pilot revision conflict")
    if "id" not in row:
        data = request("POST", "/admin/problems", dict(
            title=lesson.title, description=lesson.statement, track="beyond-leetcode",
            input_format=lesson.inputs, output_format=lesson.output, constraints=list(lesson.limits),
            examples=[dict(input=lesson.examples[0][0], expected_output=lesson.examples[0][1])],
            hints=[], difficulty="easy", time_limit=1000, memory_limit=256))
        row["id"] = data["id"]
        save()
    target = f"/admin/problems/{row['id']}"
    if not row.get("tests"):
        archive = io.BytesIO()
        with zipfile.ZipFile(archive, "w") as tests:
            for i, (stdin, expected) in enumerate(lesson.examples, 1):
                tests.writestr(f"{i}.in", stdin+"\n")
                tests.writestr(f"{i}.out", expected+"\n")
        request("POST", target + "/testcases", files={
            "file": ("tests.zip", archive.getvalue(), "application/zip")})
        row["tests"] = True
        save()
    if not row.get("published"):
        request("PATCH", target + "/publish")
        row["published"] = True
        save()
    if "quiz" not in row:
        question = dict(Question=lesson.question, Options=lesson.options,
                        CorrectOption=lesson.answer, Explanation=lesson.explanation)
        out = subprocess.check_output(["scripts/learning-quiz.sh", "pilot"],
                                      input=json.dumps(question), text=True)
        row["quiz"] = str(uuid.UUID(next(line.split()[1] for line in out.splitlines()
                                          if line.startswith("QUIZ "))))
        save()
    if not row.get("roadmap"):
        request("POST", "/admin/learning/roadmaps", dict(
            id=lesson.key, title=lesson.topic, track="beyond-leetcode", published=True,
            nodes=[dict(id="practice", title=lesson.title, prerequisites=[], resources=[],
                        reading=lesson.reading, practice=[dict(kind="quiz", id=row["quiz"]),
                                                         dict(kind="problem", id=str(row["id"]))])]))
        row["roadmap"] = True
        save()
    print("published", lesson.topic, flush=True)


def verify(lesson):
    row = saved[lesson.key]
    base = "/me/learning/roadmaps/" + lesson.key
    quiz = "/quizzes/" + row["quiz"]
    current = request("GET", base)
    assert current["access"] == "full" and current["total"] == 1
    if not current["followed"]:
        request("PUT", base + "/follow", {"followed": True})
    if not current["completed"]:
        request("POST", base + "/nodes/practice/reading", {})
    q = request("GET", "/me" + quiz)
    assert q["question"] == lesson.question and "correct_option" not in q
    row.setdefault("answer", dict(quiz_attempt_id=str(uuid.uuid4()),
                                  revision_id=q["revision_id"], selected_option=lesson.answer))
    save()
    assert request("POST", quiz + "/answers", row["answer"])["correct"]
    if "submission" not in row:
        if "started" in row:
            raise RuntimeError("verify submission history before resuming")
        row["started"] = True
        save()
        result = request("POST", "/submissions", dict(problem_id=row["id"], language="GO",
                                                      source_code=lesson.solution()))
        row["submission"] = result["id"]
        save()
    for _ in range(30):
        verdict = request("GET", f"/submissions/{row['submission']}")["status"]
        if verdict not in ("PENDING", "JUDGING"):
            break
        time.sleep(1)
    if verdict != "ACCEPTED":
        raise RuntimeError(lesson.topic + " " + verdict)
    for _ in range(20):
        current = request("GET", base)
        if current["completed"] == 1:
            break
        time.sleep(1)
    assert current["completed"] == 1 and not current.get("next")
    print(lesson.topic, verdict, "credit 1/1", flush=True)


login("lesson_staff")
for item in PILOT:
    publish(item)
login("lesson_user")
assert not request("GET", "/me/membership")["active"]
for item in PILOT:
    assert request("GET", "/me/learning/roadmaps/" + item.key)["access"] == "teaser"
    request("GET", "/me/quizzes/" + saved[item.key]["quiz"], expected=(404,))
login("lesson_guest")
assert request("GET", "/me/membership")["active"], "run learning-browser.cjs premium first"
for item in PILOT:
    verify(item)
