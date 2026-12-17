"""Create-only Learning demo import. No redirects, external hosts, PUT or progress writes."""
import argparse
import json
import sys
from pathlib import Path

import requests

SOURCE = Path(__file__).with_name("roadmap.json")
ADMIN = "/admin/learning/roadmaps"
PUBLIC = "/learning/roadmaps"


def prepare(body, problem):
    if (body["id"], body["track"], body["published"]) != ("dsa-zero-to-advanced", "dsa", False):
        raise ValueError("expected the unpublished DSA definition")
    seen = set()
    for node in body["nodes"]:
        deps = node["prerequisites"]
        if node["id"] in seen or len(set(deps)) != len(deps) or not set(deps) <= seen:
            raise ValueError("duplicate node or invalid prerequisite order")
        seen.add(node["id"])
        if node["id"] != "queue":
            if node["practice"]:
                raise ValueError("unverified practice")
            continue
        if problem is None:
            node["practice"] = []
            continue
        if (problem.get("slug"), problem.get("title"), problem.get("track"),
                problem.get("judge_mode")) != ("fifo-component", "FIFO component", "dsa", "cpp-queue-v1"):
            raise ValueError("wrong FIFO exercise")
        if type(problem.get("id")) is not int or problem["id"] <= 0:
            raise ValueError("invalid exercise ID")
        node["practice"] = [{"kind": "problem", "id": str(problem["id"])}]
    if len(seen) != 52 or "queue" not in seen:
        raise ValueError("unexpected DSA inventory")
    return body


def create_once(call, definition):
    path = ADMIN + "/" + definition["id"]
    prior = call("GET", path, (200, 404))
    if prior is not None:
        if prior != definition:
            raise ValueError("roadmap ID exists with different content or publication status")
        return "unchanged"
    call("POST", ADMIN, (200, 201), definition)
    if call("GET", path) != definition:
        raise ValueError("stored definition differs")
    return "created"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--demo", type=Path, default=Path("environment/.learning"))
    parser.add_argument("--port", type=int, choices=(8180, 8280, 8380, 8980), default=8180)
    parser.add_argument("--reading-only", action="store_true", help="omit FIFO in a fresh demo without this exercise")
    parser.add_argument("--publish-local", action="store_true", help="only for first creation in an isolated demo")
    args = parser.parse_args()
    base = f"http://127.0.0.1:{args.port}/api/v1"
    accounts = json.loads((args.demo / "accounts.json").read_text())

    def client(name=None):
        session = requests.Session()
        session.trust_env = False

        def call(method, path, expected=(200,), payload=None):
            response = session.request(method, base + path, json=payload, timeout=15, allow_redirects=False)
            if response.status_code not in expected:
                raise RuntimeError(f"{method} {path} HTTP {response.status_code}")
            if response.status_code >= 400:
                return None
            return response.json()["data"]

        if name:
            call("POST", "/auth/login", (200,), {"identifier": name, "password": accounts[name]})
        return call

    guest = client()
    problem = None if args.reading_only else guest("GET", "/problems/fifo-component")
    body = prepare(json.loads(SOURCE.read_text()), problem)
    body["published"] = args.publish_local
    staff = client("lesson_staff")
    learner = client("lesson_user")
    path = "/" + body["id"]
    guest("GET", ADMIN + path, (401, 403))
    learner("GET", ADMIN + path, (403,))
    result = create_once(staff, body)
    for call, prefix in [(guest, PUBLIC), (learner, "/me" + PUBLIC)]:
        view = call("GET", prefix + path, (200,) if body["published"] else (404,))
        if view is not None:
            if [n["id"] for n in view["nodes"]] != [n["id"] for n in body["nodes"]]:
                raise ValueError("learner view order mismatch")
            if any(n["locked"] == ("content" in n) for n in view["nodes"]):
                raise ValueError("unexpected learner visibility")
    print(result, body["id"], len(body["nodes"]), "published" if body["published"] else "draft")


if __name__ == "__main__":
    try:
        main()
    except (OSError, KeyError, ValueError, RuntimeError) as exc:
        sys.exit(str(exc) if isinstance(exc, (ValueError, RuntimeError)) else "Check isolated demo paths and gateway")
