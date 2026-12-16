"""Exercise design-local through the real gateway with isolated accounts."""
import concurrent.futures
import json
import uuid
from pathlib import Path

import requests

BASE = "http://127.0.0.1:9180/api/v1"
STUDIO = "/me/learning/designs"
ROOT = Path("environment/.learning")


def request(session, method, path, expected=(200,), **kwargs):
    response = session.request(method, BASE + path, timeout=10, allow_redirects=False, **kwargs)
    if response.status_code not in expected:
        raise RuntimeError((method, path, response.status_code))
    if response.ok:
        return response.json()["data"]


def login(name):
    session = requests.Session()
    session.trust_env = False
    passwords = json.loads((ROOT / "accounts.json").read_text())
    request(session, "POST", "/auth/login", json=dict(identifier=name, password=passwords[name]))
    return session


def write(session, command, expected=(200, 201)):
    return request(session, "POST", STUDIO, expected, json=command)


def main():
    if not (ROOT / "migrations/learning/00004_design.sql").is_file() or not __debug__:
        raise SystemExit("Requires learning-design and enabled assertions")
    learner = login("lesson_user")
    staff = login("lesson_staff")
    reviewer = login("design_reviewer")
    free = login("lesson_guest")
    guest = requests.Session()
    guest.trust_env = False
    request(guest, "GET", STUDIO, (401, 403))
    request(free, "GET", STUDIO, (403,), headers={
        "X-User-Role": "admin", "X-User-Premium-Until": "253402300799",
    })
    assert not any(c.get("reference") for c in request(learner, "GET", STUDIO)["challenges"])
    brief = dict(
        title="Design a photo library",
        prompt="How would you store, resize and deliver photos to millions of subscribers?",
        reference="Keep originals in an object store. Process thumbnails with a queue and serve multiple sizes from a CDN.",
        rubric=["Scope", "Storage", "Latency", "Cost", "Availability"],
    )
    proposal = dict(action="propose", id=str(uuid.uuid4()), brief=brief)
    write(learner, proposal, (403,))
    write(staff, proposal)
    write(staff, proposal)
    assert not any(c["id"] == proposal["id"] for c in request(learner, "GET", STUDIO)["challenges"])
    approve = dict(action="approve", id=proposal["id"], rubric=brief["rubric"])
    write(staff, approve, (403,))
    write(reviewer, approve)
    write(reviewer, approve)
    drawing = dict(
        nodes=[dict(id="device", label="Device", x=5, y=5), dict(id="api", label="API", x=250, y=5)],
        edges=[],
        explanation="Upload the original through the API and enqueue a resize job.",
    )
    answer = dict(action="submit", challenge_id=proposal["id"], id=str(uuid.uuid4()), drawing=drawing)
    write(learner, answer, (400,))
    drawing["edges"] = [{"from": "device", "to": "api", "label": "HTTPS"}]
    write(learner, answer)
    write(learner, answer)
    write(learner, dict(answer, id=str(uuid.uuid4())), (409,))
    path = STUDIO + "?view=answers"
    others = request(login("design_demo"), "GET", path)["answers"]
    assert not any(row["id"] == answer["id"] for row in others)
    assert any(row["id"] == answer["id"] for row in request(reviewer, "GET", path)["answers"])
    grade = dict(action="grade", id=answer["id"], grade=dict(
        scores=[18, 17, 16, 15, 14], feedback="Show how a worker retries a failed thumbnail.",
    ))
    write(learner, grade, (403,))
    xp = "/me/learning/achievements"
    before = request(learner, "GET", xp)["xp"]
    with concurrent.futures.ThreadPoolExecutor(2) as pool:
        list(pool.map(lambda s: write(s, grade), [reviewer, login("design_reviewer")]))
    write(staff, grade, (409,))
    assert request(learner, "GET", xp)["xp"] == before + 80
    print("Private design, independent publication, replay and concurrent grading passed")


if __name__ == "__main__":
    main()
