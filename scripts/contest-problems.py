"""Create four fresh local DSA exercises through Auth and Problem. Run from repo root."""
import io
import json
import secrets
import zipfile
from pathlib import Path

import requests


def create_inventory():
    prefix = "Sprint " + secrets.token_hex(3)
    base = "http://127.0.0.1:8080/api/v1"
    session = requests.Session()
    session.trust_env = False
    credentials = json.loads(Path("environment/.contest/accounts.json").read_text())

    def post(path, **kwargs):
        response = session.post(base + path, timeout=15, allow_redirects=False, **kwargs)
        response.raise_for_status()
        if not 200 <= response.status_code < 300:
            raise RuntimeError("Unexpected gateway redirect")
        return response

    post("/auth/login", json={"identifier": "contest_host", "password": credentials["contest_host"]})
    for title, description, solve in (
        ("River Crossing", "Find the sum of the two distances.", lambda a, b: a + b),
        ("Summit", "Print the larger elevation.", max),
        ("Garden Tiles", "Find the area of the rectangular garden.", lambda a, b: a * b),
        ("Night Train", "Find the absolute difference between two arrival times.", lambda a, b: abs(a - b)),
    ):
        problem = {
            "title": f"{prefix} {title}", "description": description, "track": "dsa",
            "input_format": "Two integers a and b, separated by a space.",
            "output_format": "Print one integer.",
            "examples": [{"input": "2 3", "expected_output": str(solve(2, 3))}],
            "constraints": ["1 ≤ a, b ≤ 10000"], "hints": [], "difficulty": "easy",
            "time_limit": 1000, "memory_limit": 256,
        }
        problem_id = post("/admin/problems", json=problem).json()["data"]["id"]
        archive = io.BytesIO()
        with zipfile.ZipFile(archive, "w") as tests:
            for index, (a, b) in enumerate([(2, 3), (9, 5), (200, 200), (9871, 131)], 1):
                tests.writestr(f"{index}.in", f"{a} {b}\n")
                tests.writestr(f"{index}.out", f"{solve(a, b)}\n")
        post(f"/admin/problems/{problem_id}/testcases",
             files={"file": ("tests.zip", archive.getvalue(), "application/zip")})
        print(problem_id, problem["title"])


if __name__ == "__main__":
    create_inventory()
