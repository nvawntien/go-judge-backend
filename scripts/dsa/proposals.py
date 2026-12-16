"""Submit to the existing independent review queues. No decisions or grading."""
import json
import uuid
from urllib.parse import quote

from pack import PACK, SOURCE, digest, require, protected


def commands(ledger, key, content, fields):
    if key not in ledger.rows:
        ledger.rows[key] = dict(digest=digest(content), ids={f: str(uuid.uuid4()) for f in fields})
        ledger.save()
    row = ledger.rows[key]
    require(row["digest"] == digest(content), "revision changed")
    return row


def quizzes(call, ledger, folder):
    data = json.loads((folder / "quiz-drafts.json").read_text())
    original = json.loads(SOURCE.with_name("quiz-drafts.json").read_text())
    require(data.keys() == original.keys(), "DSA identity mismatch")
    data["os-fairness"] = json.loads((folder / "os-quiz.json").read_text())
    inflight = [x for k,x in ledger.rows.items() if k.startswith("quiz/") and x.get("submitted")]
    remaining = 3
    for x in inflight:
        current = call("GET", "/me/quizzes/"+x["ids"]["quiz_id"], expected=(200, 404))
        if current is None:
            remaining -= 1
            continue
        require(current["quiz_id"] == x["ids"]["quiz_id"] and current["revision_id"] == x["ids"]["revision_id"]
                and not {"correct_option", "explanation"}.intersection(current), "unconfirmed quiz publication")
        x["published"] = True
        ledger.save()
    require(remaining >= 0, "review capacity exceeded")
    for key, q in data.items():
        if ledger.rows.get("quiz/"+key, {}).get("submitted"):
            continue
        if not remaining:
            break
        remaining -= 1
        require(q["track"] == ("dsa" if key in original else "beyond-leetcode")
                and q["question"].strip() and q["explanation"].strip()
                and len(q["options"]) == len({s.strip().casefold() for s in q["options"] if s.strip()}) == 4
                and type(q["correct_option"]) is int and 1 <= q["correct_option"] <= 4, "invalid question")
        fields = "quiz_id content_id revision_id command_id request_id admission_id review_id precheck_command_id precheck_id precheck_attempt_id".split()
        row = commands(ledger, "quiz/"+key, q, fields)
        ids = row["ids"]
        path = "/quizzes/" + ids["quiz_id"]
        if not row.get("saved"):
            body = dict(q, content_id=ids["content_id"], revision_id=ids["revision_id"], revision_number="1")
            result = call("PUT", path+"/draft", body)
            require(all(result[k] == ids[k] for k in ("quiz_id", "revision_id")), "invalid receipt")
            row["saved"] = True
            ledger.save()
        if not row.get("submitted"):
            result = call("POST", path+"/reviews", {k: ids[k] for k in fields[2:]})
            require(result["review_id"] == ids["review_id"], "review mismatch")
            row["submitted"] = True
            ledger.save()
        print(key, "review submitted", flush=True)


def design(call, ledger, folder):
    public = json.loads((PACK / "design.json").read_text())
    public = protected(folder, "design", public["protected_sha256"])
    brief = json.loads((folder / (public["key"]+".json")).read_text())["brief"]
    require(all(brief[k] == public[k] for k in ("title", "prompt")), "changed brief")
    row = commands(ledger, "design/"+public["key"], brief, ["id"])
    path = "/me/learning/designs"

    def read():
        url = path+"?view=challenges"
        for _ in range(50):
            page = call("GET", url)
            for item in page["challenges"] or []:
                if item["id"] == row["ids"]["id"]:
                    require(item["own"] and all(item[k] == v for k, v in brief.items()), "design conflict")
                    return item
                require(item["title"].casefold() != brief["title"].casefold(), "title conflict")
            if not page.get("next"):
                return None
            url = path+"?view=challenges&after="+quote(page["next"], safe="")
        raise ValueError("inventory incomplete")

    current = read()
    if not current:
        require(not row.get("created"), "missing design")
        call("POST", path, dict(action="propose", id=row["ids"]["id"], brief=brief))
        current = read()
    require(current, "unconfirmed design")
    row["created"] = True
    ledger.save()
    print(public["key"], current["status"])
