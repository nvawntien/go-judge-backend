"""Resolve catalog identities for the first DSA reading edition."""
import json
from import_local import ADMIN, PUBLIC, SOURCE, prepare
from proposals import bind_assessments
from pack import digest, match, require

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


def edition(call, rows, ledger):
    fifo = call("GET", "/problems/fifo-component")
    definition = prepare(json.loads(SOURCE.read_text()), fifo)
    nodes = {n["id"]: n for n in definition["nodes"]}
    ids = {fifo["id"]}
    for node, key in BINDINGS.items():
        if "publish/"+key not in ledger.rows:
            continue
        record = rows[key]
        receipt = ledger.rows["judge/" + key]["proof"]
        for kind in ("publish/", "problem/"):
            entry = ledger.rows[kind + key]
            require(entry["state"] == "confirmed" and entry["digest"] == digest(record),
                    "unconfirmed problem revision")
        current = call("GET", "/problems/" + key)
        pid = current["id"]
        require(isinstance(pid, int) and pid > 0 and pid not in ids and current["slug"] == key
                and current["track"] == "dsa" and match(current, record["body"])
                and ledger.rows["publish/" + key]["id"] == pid == ledger.rows["problem/"+key]["id"]
                and receipt["dataset_checksum"].removeprefix("sha256:") == record["tests_sha256"],
                "unverified practice " + key)
        meta = call("GET", f"/admin/problems/{pid}/testcases")
        require(meta["test_count"] == receipt["passed_test_count"] > 0
                and meta["problem_id"] == pid and meta["version"] == receipt["testcase_version"] and
                meta["id"] == ledger.rows["tests/"+key]["id"], "test package changed")
        ids.add(pid)
        nodes[node]["practice"] = [{"kind": "problem", "id": str(pid)}]
    bind_assessments(call, ledger, nodes)
    require(len(json.dumps(definition).encode()) <= 1 << 20, "oversized roadmap")
    return definition


def deliver(call, rows, ledger, action, prior_digest, reviewed):
    body = edition(call, rows, ledger)
    path = ADMIN + "/" + body["id"]
    previous = call("GET", path, expected=(200, 404))
    token = "roadmap/" + body["id"]
    published = dict(body, published=True)
    print("resolved", len(body["nodes"]), "nodes", sum(any(p["kind"] == "problem" for p in n["practice"]) for n in body["nodes"]),
          "problems", sum(any(p["kind"] == "quiz" for p in n["practice"]) for n in body["nodes"]),
          "bindings", digest(body), "previous", digest(previous))
    if action == "roadmap-plan":
        return
    require(len(body["nodes"]) == 52 and all(any(p["kind"] == "problem" for p in n["practice"]) for n in body["nodes"]),
            "incomplete roadmap cannot be stored")
    quizzes = {n["id"] for n in body["nodes"] if any(p["kind"] == "quiz" for p in n["practice"])}
    require(quizzes == {n["id"] for n in body["nodes"]},
            "missing published and classified quizzes")
    require(reviewed == digest(SOURCE.read_bytes()), "reviewed source required before first save")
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
                and reviewed == digest(SOURCE.read_bytes()), "unknown or unreviewed draft")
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
