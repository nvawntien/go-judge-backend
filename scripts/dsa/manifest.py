"""Deterministic inventory of the candidate. Publication is target-specific."""
import argparse
import json
import re
from urllib.parse import urlsplit

from edition import BINDINGS
from pack import PACK, ROOT, SOURCE, digest, index, require, validate
from resource_check import HOSTS


def inventory():
    tags, problems = validate()
    nodes = json.loads(SOURCE.read_bytes())["nodes"]
    os_node = json.loads((PACK / "os.json").read_bytes())
    design = json.loads((PACK / "design.json").read_bytes())
    resources = index(json.loads((PACK / "resources.json").read_bytes()), "url")
    bindings = dict(BINDINGS, queue="fifo-component", **{"os-fairness": "dispatch-ledger"})
    require(set(bindings.values()) == set(problems) | {"fifo-component"}
            and len(set(bindings.values())) == len(bindings), "practice mismatch")
    programs = json.loads((PACK / "programs.json").read_bytes())
    records = {}

    def add(key, track, body, deps=(), origin="AstraCode original"):
        require(key not in records, "duplicate " + key)
        records[key] = dict(track=track, sha256=digest(body), requires=sorted(deps), provenance=origin)

    for slug, row in tags.items():
        add("tag/" + slug, "shared", row)
    for slug, row in problems.items():
        add("problem/" + slug, row["body"]["track"], row, ["tag/" + tag for tag in row["tags"]])
    add("problem/fifo-component", "dsa", dict(slug="fifo-component", mode="cpp-queue-v1"),
        origin="Existing catalog prerequisite, resolve per environment")
    for url, info in resources.items():
        parsed = urlsplit(url)
        require(parsed.scheme == "https" and parsed.netloc in set(HOSTS) | {"www.youtube.com"}
                and info["usage"] == "external link only" and info["available"] and info["http"] == 200
                and info["author"] and info["title"] and info["checked"], "invalid resource")
        add("link/" + digest(url), "shared", info, origin=info["author"] + " (link only)")
    for node in nodes + [os_node]:
        key = node["id"]
        deps = ["node/" + p for p in node["prerequisites"]]
        deps += ["link/" + digest(r["url"]) for r in node["resources"]]
        if key in bindings:
            deps.append("problem/" + bindings[key])
        # Preview IDs have no authority in another environment.
        add("node/" + key, "dsa" if node is not os_node else "beyond-leetcode",
            dict(node, practice=[]), deps)
    add("design/" + design["key"], "system-design", design)
    # The OS pilot is also the first node of the complete OS course.
    # Preserve its original record and count each attachment only once.
    attached = {(n["id"], r["url"]) for n in nodes for r in n["resources"]}
    for ref in programs["resources"]:
        url = ref["url"]
        parsed = urlsplit(url)
        require(parsed.scheme == "https" and parsed.hostname and not parsed.username
                and ref["http"] == 200 and ref["usage"] == "external link only"
                and ref["author"] and ref["title"] and ref["checked"], "invalid program link")
        if url not in resources:
            add("link/" + digest(url), "shared", ref, origin=ref["author"] + " (link only)")
    for key, node in programs["programs"].items():
        track = "system-design" if node["course"] == "system-design" else "beyond-leetcode"
        deps = ["course-node/" + dep for dep in node["prerequisites"]]
        for url in node["resources"]:
            attached.add((key, url))
            deps.append("link/" + digest(url))
        add("course-node/" + key, track, node, deps)
    for lecture in json.loads((PACK / "lectures.json").read_bytes()):
        key, url = lecture["node"], lecture["url"]
        parent = ("course-node/" if key in programs["programs"] else "node/") + key
        require(parent in records and (key, url) not in attached
                and re.fullmatch(r"https://www[.]youtube[.]com/watch[?]v=[A-Za-z0-9_-]{11}", url)
                and lecture["usage"] == "external link only" and lecture["http"] == 200
                and lecture["checked"] and lecture["title"] and lecture["author"], "invalid lecture")
        attached.add((key, url))
        dep = "link/" + digest(url)
        add(dep, "shared", lecture, origin=lecture["author"] + " (link only)")
        records[parent]["requires"] = sorted(records[parent]["requires"] + [dep])
    for key, sha in programs["challenges"].items():
        add("brief/" + key, "system-design", dict(protected_sha256=sha))
    batches = json.loads((PACK / "batches.json").read_bytes())
    for name, batch in batches.items():
        add("batch/" + name, batch["track"], batch,
            origin="Protected batch. Consult per-item source notices before reuse.")
    for row in records.values():
        require(set(row["requires"]) <= records.keys(), "missing prerequisite")
    files = [SOURCE, SOURCE.with_name("preview.json")] + [
        PACK / (name + ".json") for name in ("tags", "problems", "design", "resources", "os", "programs", "batches", "lectures")]
    return dict(version="1.0-candidate.5", application="77f2d6e49e3177837f1c15a7781ddbc8cd8168ca",
                validation="structural", publication="held for incomplete coverage and independent moderation",
                review="See README for per-batch results. Check target ledger before promotion.",
                expected=dict(protected_batch_exercises=sum(b["count"] for b in batches.values()),
                              tags=len(tags), problems=len(problems), dsa_nodes=len(nodes),
                              distinct_links=len({u for _, u in attached}), attachments=len(attached),
                              protected_quiz_drafts=sum(programs["quiz_counts"].values()),
                              course_nodes=len(programs["programs"]),
                              design_proposals=len(programs["challenges"])),
                files={str(path.relative_to(ROOT)): digest(path.read_bytes()) for path in files},
                items=records)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--write", action="store_true")
    args = parser.parse_args()
    path = PACK / "manifest.json"
    output = (json.dumps(inventory(), indent=2, sort_keys=True, ensure_ascii=False) + "\n").encode()
    if args.write:
        path.write_bytes(output)
    require(path.read_bytes() == output, "candidate inventory drift")
    print(digest(output))
