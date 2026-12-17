"""Seed synthetic local accounts and lesson content. Never write learner progress."""
import io
import json
import os
import re
import secrets
import subprocess
import zipfile

from learning_fixture import accounts, activity, api, post, register, root, session

os.umask(0o077)
if not accounts.exists():
    accounts.write_text(json.dumps({name: secrets.token_hex(13) + "Aa1!" for name in ("lesson_staff", "lesson_user", "lesson_guest")}))
state = root / "seed.json"
saved = json.loads(state.read_text()) if state.exists() else {}


def save(key, value):
    saved[key] = value
    state.write_text(json.dumps(saved))


for username, password in json.loads(accounts.read_text()).items():
    if username not in saved:
        register(username, password)
        save(username, True)
subprocess.run(["scripts/learning-local.sh", "exec", "-T", "postgres", "sh", "-ec",
                'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d auth_db'],
               input=b"UPDATE users SET role='admin' WHERE username='lesson_staff';", check=True)
post("/auth/login", json={"identifier": "lesson_staff", "password": json.loads(accounts.read_text())["lesson_staff"]})
if "problem" not in saved:
    data = post("/admin/problems", json={
        "title": "River Crossing", "description": "Find the sum of the two distances.", "track": "dsa",
        "input_format": "Two integers a and b, separated by a space.", "output_format": "Print one integer.",
        "examples": [{"input": "2 3", "expected_output": "5"}], "constraints": ["1 ≤ a, b ≤ 10000"],
        "hints": [], "difficulty": "easy", "time_limit": 1000, "memory_limit": 256,
    })
    save("problem", str(data["id"]))
if "tests" not in saved:
    archive = io.BytesIO()
    with zipfile.ZipFile(archive, "w") as tests:
        for i, (a, b) in enumerate([(2, 3), (9, 5), (200, 200), (9871, 131)], 1):
            tests.writestr(f"{i}.in", f"{a} {b}\n")
            tests.writestr(f"{i}.out", f"{a+b}\n")
    post(f"/admin/problems/{saved['problem']}/testcases", files={"file": ("tests.zip", archive.getvalue(), "application/zip")})
    save("tests", True)
if "published" not in saved:
    session.patch(api + f"/admin/problems/{saved['problem']}/publish", timeout=10).raise_for_status()
    save("published", True)
if "quiz" not in saved:
    output = subprocess.check_output(["scripts/learning-quiz.sh"], text=True)
    save("quiz", re.search(r"QUIZ ([a-f0-9-]+)", output)[1])
if activity:
    # Classify only the exact local addition quiz under the owning role.
    psql = ["scripts/learning-local.sh", "exec", "-T", "postgres", "sh", "-ec",
            'exec psql -XqAt -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d problem_db "$@"', "psql",
            "-v", "quiz_id=" + saved["quiz"]]
    revision = subprocess.check_output(psql, text=True, input=
        "SELECT public_revision_id FROM review_contents WHERE quiz_id=:'quiz_id'::uuid;").strip()
    if not re.fullmatch("[0-9a-f-]{36}", revision):
        raise RuntimeError("missing local quiz revision")
    with open("services/problem/scripts/classify-quiz.sql") as sql:
        subprocess.run(psql + ["-v", "revision_id=" + revision, "-v", "difficulty=easy"],
                       stdin=sql, check=True)
if "roadmap" not in saved:
    post("/admin/learning/roadmaps", json=dict(id="first-steps", title="First Steps in Algorithms", track="dsa",
         published=True, nodes=[
             dict(id="read", title="Understanding input", prerequisites=[], reading="Read two integers from standard input. Spaces separate the values. For example, 2 and 3 describe two distances.", resources=[], practice=[]),
             dict(id="sum", title="Adding distances", prerequisites=["read"], reading="Add the two distances and print their sum. This takes one addition, regardless of the distance.", resources=[],
                  practice=[dict(kind=k, id=saved[k]) for k in ("problem", "quiz")])]))
    save("roadmap", True)


def skill(key, title, prerequisites, reading, *activities):
    return dict(id=key, title=title, prerequisites=prerequisites, reading=reading,
                practice=[dict(kind=kind, id=saved[kind]) for kind in activities], resources=[])


# A second real definition showcases branching. The browser check for first-steps
# uses exact titles and remains independent of this roadmap.
if "branches" not in saved:
    post("/admin/learning/roadmaps", json=dict(
        id="algorithm-paths", title="Beginner DSA · From input to a running sum",
        track="dsa", published=True, nodes=[
            skill("start", "Programming foundations", [],
                  "An algorithm is a precise set of steps. Start with two distances. Read the input, add the distances, then print the result."),
            skill("data", "Reading integers", ["start"],
                  "Read the two distances as integers. In Go, scan into the addresses of both variables.\n\n```go\nvar a, b int\nfmt.Scan(&a, &b)\n```"),
            skill("math", "Addition", ["start"], "Combine two numbers with one addition. Adding 2 and 3 produces 5.", "quiz"),
            skill("river", "River crossing", ["math", "data"],
                  "Read two integers, add them, then print their sum with fmt.Println. Use the linked problem to test your implementation.", "problem"),
            skill("sum", "Running totals", ["river"],
                  "Start with total = 0. Add each distance once. After each step, the total equals the sum of distances seen so far."),
            skill("cost", "Time complexity", ["river"],
                  "Two distances take constant time. For n distances, one pass takes O(n) time and O(1) additional space."),
        ]))
    save("branches", True)
