"""Submit to the existing independent review queues. No decisions or grading."""
import json
import uuid
from urllib.parse import quote

from pack import PACK, SOURCE, digest, require


def commands(ledger, key, content, fields):
    if key not in ledger.rows:
        ledger.rows[key] = dict(digest=digest(content), ids={f: str(uuid.uuid4()) for f in fields})
        ledger.save()
    row = ledger.rows[key]
    require(row["digest"] == digest(content), "revision changed")
    return row


def verified_quiz(call, row, definition):
    """Only the exact current learner revision can supply practice identity."""
    require(row.get("submitted") and row["digest"] == digest(definition), "quiz draft mismatch")
    ids = row["ids"]
    for field in ("quiz_id", "revision_id"):
        require(str(uuid.UUID(ids[field])) == ids[field], "invalid quiz identity")
    current = call("GET", "/me/quizzes/" + ids["quiz_id"], expected=(200, 404))
    if current is None:
        return None
    expected = {k: definition[k] for k in ("question", "options", "track")}
    expected.update(quiz_id=ids["quiz_id"], revision_id=ids["revision_id"])
    require(current == expected, "quiz projection, privacy or revision changed")
    return current["quiz_id"]


def bind_assessments(call, ledger, nodes, mapping=None):
    if mapping is None:
        mapping = {key: key for key in nodes}
    required = set(mapping)
    require(set(mapping.values()) == set(nodes), "quiz mapping incomplete")
    if not any("quiz/" + k in ledger.rows for k in required):
        return
    folder = ledger.path.parent
    data = json.loads((folder.parent / "questions.json").read_bytes())
    details = json.loads((PACK / "programs.json").read_bytes())
    require(digest(data) == details["quizzes_sha256"] and required <= data.keys(),
            "quiz scope mismatch")
    # Protected export from the Problem owner after classify-quiz.sql.
    grades = folder / "classified.json"
    evidence = json.loads(grades.read_bytes()) if grades.exists() else []
    confirmed = set()
    for k in sorted(required):
        row = ledger.rows.get("quiz/" + k, {})
        if not row.get("submitted"):
            continue
        quiz_id = verified_quiz(call, row, data[k])
        if not quiz_id:
            continue
        matches = [g for g in evidence if g["quiz_id"] == quiz_id]
        if not matches:
            continue
        require(len(matches) == 1 and matches[0]["revision_id"] == row["ids"]["revision_id"]
                and matches[0]["difficulty"] in {"easy", "medium", "hard"}
                and quiz_id not in confirmed, "conflicting classification")
        confirmed.add(quiz_id)
        nodes[mapping[k]]["practice"].append(dict(kind="quiz", id=quiz_id))


def quizzes(call, ledger, folder, draft_limit=None):
    from coursework import summarize
    require(summarize(folder) == json.loads((PACK / "programs.json").read_bytes()), "quiz inventory drift")
    data = json.loads((folder / "questions.json").read_bytes())
    mapping = json.loads((folder / "objectives.json").read_bytes())
    original = {n["id"] for n in json.loads(SOURCE.read_bytes())["nodes"]}
    remaining = 3 if draft_limit is None else draft_limit
    for token, row in (ledger.rows.items() if draft_limit is None else ()):
        if token.startswith("quiz/") and row.get("submitted"):
            published = verified_quiz(call, row, data[token[5:]]) is not None
            remaining -= int(not published)
            row["published"] = published
    ledger.save()
    require(remaining >= 0, "review capacity exceeded")
    for key, q in data.items():
        prior = ledger.rows.get("quiz/" + key, {})
        require(not prior or prior["digest"] == digest(q), "quiz revision drift")
        if prior.get("submitted") or (draft_limit is not None and prior.get("saved")):
            continue
        if not remaining:
            break
        remaining -= 1
        require(q["track"] == ("dsa" if mapping[key] in original else "beyond-leetcode")
                and q["question"].strip() and q["explanation"].strip()
                and len(q["options"]) == len({s.strip().casefold() for s in q["options"] if s.strip()}) == 4
                and type(q["correct_option"]) is int and 1 <= q["correct_option"] <= 4, "invalid question")
        fields = "quiz_id content_id revision_id command_id request_id admission_id review_id precheck_command_id precheck_id precheck_attempt_id".split()
        row = commands(ledger, "quiz/"+key, q, fields)
        ids = row["ids"]
        path = "/quizzes/" + ids["quiz_id"]
        if not row.get("saved"):
            require(not row.get("saving"), "uncertain quiz draft requires reconciliation")
            row["saving"] = True
            ledger.save()
            body = dict(q, content_id=ids["content_id"], revision_id=ids["revision_id"], revision_number="1")
            result = call("PUT", path+"/draft", body)
            require(all(result[k] == ids[k] for k in ("quiz_id", "revision_id")), "invalid receipt")
            row["saved"] = True
            del row["saving"]
            ledger.save()
        if draft_limit is not None:
            print("quiz draft confirmed", flush=True)
            continue
        if not row.get("submitted"):
            result = call("POST", path+"/reviews", {k: ids[k] for k in fields[2:]})
            require(result["review_id"] == ids["review_id"], "review mismatch")
            row["submitted"] = True
            ledger.save()
        print(key, "review submitted", flush=True)


def design(call, ledger, folder, limit=1, dry=False):
    published = {}
    catalog = json.loads((folder / "challenges.json").read_bytes())
    expected = json.loads((PACK / "programs.json").read_bytes())["challenges"]
    require({k: digest(v) for k, v in catalog.items()} == expected, "challenge inventory drift")
    path = "/me/learning/designs"

    def read():
        url = path + "?view=challenges"
        seen = {}
        for _ in range(50):
            page = call("GET", url)
            for item in page["challenges"] or []:
                require(item["id"] not in seen, "duplicate page")
                seen[item["id"]] = item
            if not page.get("next"):
                return seen, page["can_propose"]
            url = path + "?view=challenges&after=" + quote(page["next"], safe="")
        raise ValueError("inventory incomplete")

    def check(item, row, brief):
        require(row["digest"] == digest(brief) and item["own"] and
                all(item[k] == v for k,v in brief.items()), "design conflict")
        if item["status"] == "published":
            published[item["id"]] = row["digest"]
        if not dry:
            row.update(created=True, status=item["status"])
            ledger.save()

    known, allowed = read()
    titles = {item["title"].casefold() for item in known.values()}
    pending = []
    for key, record in catalog.items():
        brief = record["brief"]
        token = "design/" + key
        row = ledger.rows.get(token)
        if row and row["ids"]["id"] in known:
            check(known[row["ids"]["id"]], row, brief)
            continue
        require(not row or not row.get("created"), "missing design")
        require(brief["title"].casefold() not in titles, "title conflict")
        titles.add(brief["title"].casefold())
        pending.append((token, brief))
    print("existing", len(catalog)-len(pending), "missing", len(pending), "eligible", allowed, flush=True)
    if dry:
        return published
    for token, brief in pending[:limit]:
        if not allowed:
            break
        row = commands(ledger, token, brief, ["id"])
        cid = row["ids"]["id"]
        call("POST", path, dict(action="propose", id=cid, brief=brief))
        known, allowed = read()
        require(cid in known, "unconfirmed design")
        check(known[cid], row, brief)
        print("confirmed", row["status"], flush=True)
