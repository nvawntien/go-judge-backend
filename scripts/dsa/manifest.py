"""Deterministic inventory of the candidate. Publication is target-specific."""
import argparse
import json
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
    for row in records.values():
        require(set(row["requires"]) <= records.keys(), "missing prerequisite")
    files = [SOURCE, SOURCE.with_name("preview.json")] + [
        PACK / (name + ".json") for name in ("tags", "problems", "design", "resources", "os")]
    return dict(version="1.0-candidate.3", application="77f2d6e49e3177837f1c15a7781ddbc8cd8168ca",
                validation="structural", publication="held for incomplete coverage and independent moderation",
                review="See README for per-batch results. Check target ledger before promotion.",
                expected=dict(tags=len(tags), problems=len(problems), dsa_nodes=len(nodes),
                              distinct_links=len(resources), attachments=sum(len(n["resources"]) for n in nodes+[os_node]),
                              protected_quiz_drafts=len(json.loads(SOURCE.with_name("quiz-drafts.json").read_bytes()))+1,
                              design_proposals=1),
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
