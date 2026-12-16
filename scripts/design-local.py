"""Isolated local F-18 demo. No marks, submissions, grades or XP are seeded."""
import json
import os
import secrets
import subprocess
import uuid

from learning_fixture import accounts, api, post, register, root, session

if api != "http://127.0.0.1:9180/api/v1":
    raise SystemExit("Requires the isolated learning-design stack")
os.umask(0o077)
if not accounts.exists():
    accounts.write_text(json.dumps({name: secrets.token_hex(14)+"Aa1!" for name in
                                    ("lesson_staff", "design_reviewer", "lesson_user", "lesson_guest","design_demo")}))
passwords = json.loads(accounts.read_text())
state = root / "design-local.json"
done = json.loads(state.read_text()) if state.exists() else {}


def remember(key, value):
    done[key] = value
    state.write_text(json.dumps(done))


def login(name):
    session.cookies.clear()
    post("/auth/login",json=dict(identifier=name,password=passwords[name]))


for name, password in passwords.items():
    if name not in done:
        register(name, password)
        remember(name, True)

psql = ["scripts/learning-local.sh", "exec", "-T", "postgres", "sh", "-ec",
        'exec psql -XqAt -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" "$@"', "psql"]
subprocess.run(psql + ["-d","auth_db"], check=True, text=True,
               input="UPDATE users SET role='admin' WHERE username='lesson_staff'; UPDATE users SET role='moderator' WHERE username='design_reviewer';")
for name in ("lesson_user","design_demo"):
    login(name)
    membership = session.get(api+"/me/membership",timeout=10).json()["data"]
    if not membership["active"]:
        post("/me/membership/checkout",json=dict(request_id=str(uuid.uuid4()),expected_actor_id=membership["user_id"],confirm=True))
login("lesson_staff")
if "quiz" not in done:
    question=dict(Question="A redirect must stop working in 40 seconds. What is the largest safe cache TTL without explicit invalidation?",
                  Options=["10 minutes","40 seconds","1 hour","5 minutes"],CorrectOption=2,
                  Explanation="Cap the cache lifetime by the remaining link lifetime and check expiry on read.")
    out=subprocess.check_output(["scripts/learning-quiz.sh","pilot"],input=json.dumps(question),text=True)
    remember("quiz",str(uuid.UUID(next(line.split()[1] for line in out.splitlines() if line.startswith("QUIZ ")))))
if "classified" not in done:
    args=psql+["-d","problem_db","-v","quiz_id="+done["quiz"]]
    revision=subprocess.check_output(args,text=True,input="SELECT public_revision_id FROM review_contents WHERE quiz_id=:'quiz_id'::uuid;").strip()
    with open("services/problem/scripts/classify-quiz.sql") as sql:
        subprocess.run(args+["-v","revision_id="+str(uuid.UUID(revision)),"-v","difficulty=easy"],stdin=sql,check=True)
    remember("classified",True)
base="/admin/learning/roadmaps"
catalog=dict(id="design-checks",title="System Design · Cache safety",track="system-design",published=True,
             nodes=[dict(id="expiry",title="Bound cache freshness",prerequisites=[],reading="A cached record cannot outlive its business deadline. Compute the remaining lifetime at write time. If it is nonpositive, skip insertion. Verify expiration again before serving the value.",practice=[dict(kind="quiz",id=done["quiz"])],resources=[])])
path=api+base+"/design-checks"
if session.get(path,timeout=10).status_code==404:
    post(base,json=catalog)
if session.get(path,timeout=10).json().get("data")!=catalog:
    raise RuntimeError("local quiz roadmap conflict")
print("Demo roles and published quiz verified")
