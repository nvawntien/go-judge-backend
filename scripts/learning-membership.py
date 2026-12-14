"""Exercise signed Premium access across local Auth, Envoy and Learning after learning-seed.py."""
import json
import secrets
import uuid

import requests

from learning_fixture import accounts, api, post, register, session

roadmap = "/learning/roadmaps/virtual-memory"
private = "/me" + roadmap
reading = "A page table maps virtual pages to physical frames. The offset stays unchanged."
spoof = {"X-User-Premium-Until": "253402300799", "X-Role": "admin"}


def request(client, method, path, expected=(200,), **kwargs):
    response = client.request(method, api + path, timeout=10, allow_redirects=False, **kwargs)
    if response.status_code not in expected:
        raise RuntimeError(f"{method} {path.split('/')[1]} returned {response.status_code}")
    return response.json().get("data") if response.ok and response.content else None


def check(client, path, full):
    for suffix in ("", "/nodes/translation"):
        data = request(client, "GET", path + suffix, headers=spoof)
        if not suffix and data["access"] != ("full" if full else "teaser"):
            raise RuntimeError("unexpected roadmap entitlement")
        node = data if suffix else data["nodes"][0]
        if node["locked"] != (not full) or (not full and node.get("content") is not None):
            raise RuntimeError("unexpected section projection")
        if (reading in json.dumps(data)) != full:
            raise RuntimeError("unexpected reading visibility")


admin = requests.Session()
admin.trust_env = False
request(admin, "POST", "/auth/login", json=dict(
    identifier="lesson_staff", password=json.loads(accounts.read_text())["lesson_staff"]))
actor = request(admin, "GET", "/me/membership")["user_id"]
if request(admin, "GET", "/admin" + roadmap, (200, 404)) is None:
    request(admin, "POST", "/admin/learning/roadmaps", (200, 201), json=dict(
        id="virtual-memory", title="Virtual memory", track="beyond-leetcode", published=True,
        nodes=[dict(id="translation", title="Address translation", prerequisites=[],
                    reading=reading, resources=[], practice=[])]))
check(admin, private, True)
check(session, roadmap, False)
request(session, "GET", private, (401,), headers=spoof)
name = "access_" + secrets.token_hex(5)
password = secrets.token_hex(14) + "Aa1!"
register(name, password)
post("/auth/login", json=dict(identifier=name, password=password))
learner = request(session, "GET", "/me/membership")["user_id"]
target = f"/admin/users/{learner}/membership"
check(session, private, False)
request(session, "POST", private + "/nodes/translation/reading", (403,), headers=spoof, json={})
for action in ("POST", "DELETE"):
    request(admin, action, target, json=dict(request_id=str(uuid.uuid4()), expected_actor_id=actor))
    post("/auth/refresh-token")
    check(session, private, action == "POST")
order = dict(request_id=str(uuid.uuid4()), expected_actor_id=learner, confirm=True)
first = post("/me/membership/checkout", json=order)
check(session, private, True)
again = post("/me/membership/checkout", json=order)
if first["receipt"] != again["receipt"]:
    raise RuntimeError("receipt changed on replay")
request(admin, "DELETE", target, json=dict(request_id=str(uuid.uuid4()), expected_actor_id=actor))
post("/auth/refresh-token")
check(session, private, False)
replay = post("/me/membership/checkout", json=order)
if replay["receipt"] != first["receipt"] or replay["membership"]["active"]:
    raise RuntimeError("old checkout restored revoked membership")
check(session, private, False)
old = session.cookies.copy()
request(session, "POST", "/auth/logout-all", (200, 204))
session.cookies = old
request(session, "GET", private, (401,), headers=spoof)
print("Local gateway passed guest, staff, spoof, free, grant, revoke, checkout, replay and logout checks")
