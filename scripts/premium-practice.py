"""Exercise signed Premium practice against prepare-premium after learning-seed.py."""
import io
import json
import secrets
import subprocess
import time
import uuid
import zipfile

import requests

from learning_fixture import accounts, api, post, premium, register, root, session

if not premium:
    raise SystemExit("requires the isolated Premium fixture")

staff = requests.Session()
staff.trust_env = False
slug = "virtual-page-index"
statement = "Find the zero-based page containing a virtual address."
headers = {"X-User-Premium-Until": "253402300799", "X-Role": "admin"}


def request(client, method, path, expected=(200,), **kwargs):
    r = client.request(method, api + path, timeout=30, allow_redirects=False, **kwargs)
    if r.status_code not in expected:
        raise RuntimeError(f"{method} {path.split('/')[1]} returned {r.status_code}")
    if not r.ok:
        if statement in r.text:
            raise RuntimeError("denial leaked content")
        return None
    return r.json().get("data") if r.content else None


request(staff, "POST", "/auth/login", json=dict(
    identifier="lesson_staff", password=json.loads(accounts.read_text())["lesson_staff"]))
actor = request(staff, "GET", "/me/membership")["user_id"]
path = "/me/problems/" + slug
problem = request(staff, "GET", path, (200, 404))
if problem is None:
    problem = request(staff, "POST", "/admin/problems", (200, 201), json=dict(
        title="Virtual Page Index", description=statement, track="beyond-leetcode",
        input_format="Address and page size, in bytes.", output_format="Print the page index.",
        examples=[dict(input="9000 4096", expected_output="2")],
        constraints=["0 <= address <= 1000000000", "1 <= size <= 65536"],
        hints=[], difficulty="easy", time_limit=1000, memory_limit=256))
    archive = io.BytesIO()
    with zipfile.ZipFile(archive, "w") as tests:
        for i, (address, size) in enumerate([(0, 1), (1024, 1024), (9000, 4096), (65535, 4096)], 1):
            tests.writestr(f"{i}.in", f"{address} {size}\n")
            tests.writestr(f"{i}.out", f"{address // size}\n")
    target = f"/admin/problems/{problem['id']}"
    request(staff, "POST", target + "/testcases", (200, 201), files={
        "file": ("tests.zip", archive.getvalue(), "application/zip")})
    request(staff, "PATCH", target + "/publish")
key = root / "premium-quiz"
if not key.exists():
    output = subprocess.check_output(["scripts/learning-quiz.sh", "premium"], text=True)
    key.write_text(next(line.split()[1] for line in output.splitlines() if line.startswith("QUIZ ")))
quiz_id = str(uuid.UUID(key.read_text()))
quiz = "/quizzes/" + quiz_id
revision = request(staff, "GET", "/me" + quiz)["revision_id"]
answer = dict(quiz_attempt_id=str(uuid.uuid4()), revision_id=revision, selected_option=1)
roadmap = "/learning/roadmaps/page-tables"
if request(staff, "GET", "/admin" + roadmap, (200, 404)) is None:
    request(staff, "POST", "/admin/learning/roadmaps", (200, 201), json=dict(
        id="page-tables", title="Page tables", track="beyond-leetcode", published=True,
        nodes=[dict(id="pages", title="Page numbers", prerequisites=[], resources=[],
                    reading="Integer division of the address by the page size gives the page index.",
                    practice=[dict(kind="quiz", id=quiz_id), dict(kind="problem", id=str(problem["id"]))])]))
request(session, "GET", quiz, (404,), headers=headers)
request(session, "GET", "/problems/" + slug, (404,), headers=headers)
request(session, "GET", path, (401,), headers=headers)
name = "pages" + secrets.token_hex(5)
password = secrets.token_hex(14) + "Aa1!"
register(name, password)
post("/auth/login", json=dict(identifier=name, password=password))
learner = request(session, "GET", "/me/membership")["user_id"]
body = dict(problem_id=problem["id"], language="GO", source_code=(
    'package main\nimport "fmt"\nfunc main(){var a,b int; fmt.Scan(&a,&b); fmt.Println(a/b)}'))
run = dict(body, testcases=[dict(id="case1", kind="custom", stdin="9000 4096", expected_output=None)])


def denied():
    request(session, "GET", path, (404,), headers=headers)
    request(session, "GET", "/me" + quiz, (404,), headers=headers)
    request(session, "POST", quiz + "/answers", (404,), json=answer, headers=headers)
    assert request(session, "GET", "/me" + roadmap, headers=headers)["access"] == "teaser"
    request(session, "POST", "/submissions/run", (404,), headers=headers, json=run)
    request(session, "POST", "/submissions", (404,), headers=headers, json=body)


denied()
post("/me/membership/checkout", json=dict(request_id=str(uuid.uuid4()), expected_actor_id=learner, confirm=True))
assert request(session, "GET", path)["description"] == statement
request(session, "PUT", "/me" + roadmap + "/follow", json=dict(followed=True))
assert post("/me" + roadmap + "/nodes/pages/reading", json={})["reading_done"]
question = request(session, "GET", "/me" + quiz)
assert question["track"] == "beyond-leetcode" and not {"correct_option", "explanation"}.intersection(question)
result = post(quiz + "/answers", json=answer)
assert result["correct"] and result == post(quiz + "/answers", json=answer)
assert request(session, "GET", "/me" + roadmap)["completed"] == 0
assert post("/submissions/run", json=run)["status"] == "completed"
submission = post("/submissions", json=body)
detail = f"/submissions/{submission['id']}"
for _ in range(30):
    status = request(session, "GET", detail)["status"]
    if status not in ("PENDING", "JUDGING"):
        break
    time.sleep(1)
assert status == "ACCEPTED"
for _ in range(30):
    progress = request(session, "GET", "/me" + roadmap)
    if progress["completed"] == 1:
        break
    time.sleep(1)
assert progress["completed"] == progress["total"] == 1 and not progress.get("next")
print("Learning credited the published Quiz and accepted submission")
request(staff, "DELETE", f"/admin/users/{learner}/membership",
        json=dict(request_id=str(uuid.uuid4()), expected_actor_id=actor))
post("/auth/refresh-token")
denied()
request(session, "GET", detail, (404,))
request(session, "POST", detail + "/events/ticket", (404,))
print("Premium practice passed: free denial, checkout, custom run, accepted verdict, revoked access")
