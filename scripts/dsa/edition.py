"""Resolve catalog identities for the first DSA reading edition."""
import json
from import_local import ADMIN, PUBLIC, SOURCE, prepare
from proposals import bind_assessments
from pack import PACK, digest, index, match, require

BINDINGS = {
    "arrays": "twin-tray-dispatch",
    "balance": "canopy-hinge",
    "bellman": "refund-corridor",
    "bfs": "final-echo-group",
    "binary": "first-qualifying-shelf",
    "bst": "index-card-cabinet",
    "calls": "recursive-parcel-labels",
    "capacity": "kiln-shelf-batches",
    "capstone": "archive-transfer-credit",
    "choices": "odd-crew-signals",
    "contracts": "seal-the-calibration-window",
    "dag-paths": "even-relay-bonus",
    "dfs": "separate-courtyards",
    "difference": "festival-light-adjustments",
    "dijkstra": "harbor-return-budget",
    "dsu": "shared-radio-reach",
    "ends": "mirror-label-repairs",
    "fenwick": "delayed-price-drops",
    "graphs": "two-way-exchanges",
    "greedy": "cooling-booth-slots",
    "grid-sums": "orchard-survey-slips",
    "growth": "folding-the-signal",
    "heap": "crate-heap-repairs",
    "invariant": "beacon-shift-credits",
    "islands": "sealed-orchard-area",
    "kmp": "looped-signal-alignment",
    "knapsack": "exact-rail-length",
    "lcs": "synchronize-chime-logs",
    "lis": "nesting-film-masks",
    "lists": "reorder-museum-cars",
    "maps": "neighbor-ticket-pairs",
    "memo": "lantern-copy-chain",
    "merge": "telemetry-channel-changes",
    "mono": "minimum-wind-credits",
    "mst": "salvage-the-cable-yard",
    "partition": "stable-cargo-lanes",
    "prefix": "balanced-dock-audit",
    "prune": "archive-crate-selection",
    "relax": "two-hop-courier",
    "segment": "runway-light-repairs",
    "sets": "duplicate-shelf-refund",
    "sort": "late-folder-moves",
    "stack": "unmatched-lab-visits",
    "strings": "alternating-stamp-sheets",
    "sum-count": "exact-drift-logs",
    "top-k": "daily-cutoff-ledger",
    "topo": "print-shop-rounds",
    "tree": "lantern-relay",
    "trie": "archive-prefix-lamps",
    "unique": "quiet-gallery-walk",
    "window": "four-night-reserve"
}


def confirmed_problem(call, ledger, key, record, prefix):
    if ledger.data["target"][0] == "production":
        from pack import production_proof
        receipt = production_proof(ledger, key, record)
    else:
        receipt = ledger.rows["judge/" + key]["proof"]
    for kind in ("publish/", "problem/"):
        entry = ledger.rows[kind + key]
        require(entry["state"] == "confirmed" and entry["digest"] == digest(record),
                "unconfirmed problem revision")
    current = call("GET", prefix + key)
    pid = current["id"]
    require(isinstance(pid, int) and pid > 0 and current["slug"] == key
            and current["track"] == record["body"]["track"] and match(current, record["body"])
            and ledger.rows["publish/" + key]["id"] == pid == ledger.rows["problem/"+key]["id"]
            and receipt["dataset_checksum"].removeprefix("sha256:") == record["tests_sha256"],
            "unverified practice " + key)
    meta = call("GET", f"/admin/problems/{pid}/testcases")
    require(meta["test_count"] == receipt["passed_test_count"] > 0
            and meta["problem_id"] == pid and meta["version"] == receipt["testcase_version"] and
            meta["id"] == ledger.rows["tests/"+key]["id"], "test package changed")
    return pid


def edition(call, rows, ledger):
    fifo = call("GET", "/problems/fifo-component")
    definition = prepare(json.loads(SOURCE.read_text()), fifo)
    nodes = {n["id"]: n for n in definition["nodes"]}
    ids = {fifo["id"]}
    for node, key in BINDINGS.items():
        if "publish/"+key not in ledger.rows:
            continue
        record = rows[key]
        pid = confirmed_problem(call, ledger, key, record, "/problems/")
        require(pid not in ids, "duplicate problem")
        ids.add(pid)
        nodes[node]["practice"] = [{"kind": "problem", "id": str(pid)}]
    if any(k.startswith("quiz/") for k in ledger.rows):
        details = json.loads((PACK / "programs.json").read_bytes())
        mapping = json.loads((ledger.path.parent.parent / "objectives.json").read_bytes())
        require(digest(mapping) == details["objectives_sha256"], "quiz objectives drift")
        selected = {k: v for k, v in mapping.items() if v in nodes}
        require(len(selected) == details["quiz_counts"]["dsa"] == 80, "quiz coverage")
        bind_assessments(call, ledger, nodes, selected)
    require(len(json.dumps(definition).encode()) <= 1 << 20, "oversized roadmap")
    return definition


COURSES = {
    "os": "Operating Systems",
    "networking": "Computer Networking",
    "architecture": "Computer Architecture",
    "lld": "Low-Level Design",
    "system-design": "System Design",
}


def course_edition(call, rows, ledger, course):
    from coursework import summarize
    from proposals import design
    folder = ledger.path.parent.parent
    details = summarize(folder)
    require(details == json.loads((PACK / "programs.json").read_bytes()), "course drift")
    lessons = json.loads((folder / "courses.json").read_bytes())[course]
    nodes = index(lessons, "id")
    objectives = json.loads((folder / "objectives.json").read_bytes())
    mapping = {k: v for k, v in objectives.items() if v in nodes}
    require(len(mapping) == details["quiz_counts"][course], "quiz count mismatch")
    is_design = course == "system-design"
    track = "system-design" if is_design else "beyond-leetcode"
    if is_design:
        published = design(call, ledger, folder, dry=True)
        for node in lessons:
            for key in node.pop("challenge_keys"):
                row = ledger.rows.get("design/" + key)
                if row and row["ids"]["id"] in published:
                    node["practice"].append(dict(kind="design", id=row["ids"]["id"]))
        expected = len(details["challenges"])
    else:
        from interviews import exercises as interview_exercises
        tags = index(json.loads((PACK / "tags.json").read_bytes()), "slug")
        _, exercises, _ = interview_exercises(folder, course, tags)
        if course == "os":
            exercises["dispatch-ledger"] = rows["dispatch-ledger"]
        require(len(exercises) == 20, "incomplete practice inventory")
        expected = len(exercises)
        for key, record in exercises.items():
            node = nodes[record["node"]]
            require(record["body"]["track"] == track, "wrong practice track")
            if "publish/" + key not in ledger.rows:
                continue
            pid = confirmed_problem(call, ledger, key, record, "/me/problems/")
            node["practice"].append(dict(kind="problem", id=str(pid)))
    bind_assessments(call, ledger, nodes, mapping)
    body = dict(id="astracode-" + course + "-v1", title=COURSES[course],
                track=track, published=False, nodes=lessons)
    return body, expected, len(mapping)


def attach_lectures(body):
    nodes = index(body["nodes"], "id")
    for lecture in json.loads((PACK / "lectures.json").read_bytes()):
        if lecture["node"] not in nodes:
            continue
        resources = nodes[lecture["node"]]["resources"]
        require(lecture["url"] not in {r["url"] for r in resources}, "duplicate lecture")
        resources.append(dict(title=lecture["title"], url=lecture["url"]))


def deliver(call, rows, ledger, action, prior_digest, reviewed, course="dsa"):
    if course == "dsa":
        body, expected, quiz_count = edition(call, rows, ledger), 52, 80
    else:
        body, expected, quiz_count = course_edition(call, rows, ledger, course)
    attach_lectures(body)
    source_hash = digest((PACK / "manifest.json").read_bytes())
    require(len(json.dumps(body).encode()) <= 1 << 20, "oversized roadmap")
    if ledger.data["target"][0] == "production":
        source_hash = digest((ledger.path.parent.parent / "content/astracode-v1/manifest.json").read_bytes())
    kind = "design" if course == "system-design" else "problem"
    activities = [p for n in body["nodes"] for p in n["practice"]]
    primary = [p["id"] for p in activities if p["kind"] == kind]
    assessments = [p["id"] for p in activities if p["kind"] == "quiz"]
    path = ADMIN + "/" + body["id"]
    previous = call("GET", path, expected=(200, 404))
    token = "roadmap/" + body["id"]
    published = dict(body, published=True)
    print("resolved", len(body["nodes"]), "nodes", len(primary), kind, len(assessments),
          "quizzes", digest(body), "previous", digest(previous), "source", source_hash)
    if action == "roadmap-plan":
        return
    require(len(set(primary)) == len(primary) == expected and
            all(any(p["kind"] == kind for p in n["practice"]) for n in body["nodes"]),
            "incomplete roadmap cannot be stored")
    require(len(set(assessments)) == len(assessments) == quiz_count and
            all(any(p["kind"] == "quiz" for p in n["practice"]) for n in body["nodes"]),
            "missing published and classified quizzes")
    require(reviewed == source_hash, "reviewed source required before first save")
    if previous == published:
        require(ledger.rows.get(token, {}).get("digest") == digest(body), "unowned publication")
    elif previous != body:
        require(action == "roadmap-draft" and prior_digest == digest(previous)
                and token not in ledger.rows, "conflicting or uncertain definition")
        require(previous is None, "existing node requirements are immutable")

        def write():
            call("POST", ADMIN, body)
            return body
        ledger.once(token, body, write)
        require(call("GET", path) == body, "draft mismatch")
    if action == "roadmap-publish" and previous != published:
        require(previous == body and ledger.rows.get(token, {}).get("digest") == digest(body)
                and reviewed == source_hash, "unknown or unreviewed draft")
        def publish():
            call("PUT", path, published)
            return published
        ledger.once("release/" + body["id"], published, publish)
    actual = call("GET", path)
    if actual == published:
        projection = call("GET", PUBLIC + "/" + body["id"])
        require([n["id"] for n in projection["nodes"]] == [n["id"] for n in body["nodes"]]
                and all(n["locked"] == ("content" not in n) for n in projection["nodes"]), "learner visibility")
        print("public readback verified")
    else:
        require(action == "roadmap-draft" and actual == body, "publication not confirmed")
        print("draft readback verified")
