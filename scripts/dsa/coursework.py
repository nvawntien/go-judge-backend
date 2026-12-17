"""Validate protected authoring documents and generate a public, answer-free index."""
import json
from urllib.parse import urlsplit

from pack import PACK, SOURCE, digest, index, require

PROGRAMS = {"os": 12, "networking": 12, "architecture": 10, "lld": 14, "system-design": 12}


def valid_item(q, track):
    def text(value, limit):
        return (isinstance(value, str) and value.strip() == value and value
                and len(value.encode()) <= limit and "\0" not in value)
    require(set(q) == {"question", "explanation", "correct_option", "options", "track"}
            and q["track"] == track and text(q["question"], 16384) and text(q["explanation"], 65536)
            and type(q["correct_option"]) is int and 1 <= q["correct_option"] <= 4
            and isinstance(q["options"], list) and len(q["options"]) == 4
            and all(text(x, 4096) for x in q["options"])
            and len({x.casefold() for x in q["options"]}) == 4, "invalid private quiz")


def summarize(folder):
    def load(name):
        return json.loads((folder / (name + ".json")).read_bytes())

    courses, questions, mapping = load("courses"), load("questions"), load("objectives")
    designs = load("challenges")
    require(len(designs) == 24 and designs["overnight-exhibit"] == load("overnight-exhibit"),
            "incomplete challenge inventory")
    require(courses.keys() == PROGRAMS.keys(), "course inventory")
    registry = index(load("course-links"), "url")
    links = {}
    plan = {}
    nodes = {n["id"]: "dsa" for n in json.loads(SOURCE.read_bytes())["nodes"]}
    challenges = []
    for course, count in PROGRAMS.items():
        rows = courses[course]
        require(len(rows) == count, "course length " + course)
        seen = set()
        for n in rows:
            key = n["id"]
            require(key not in nodes and set(n["prerequisites"]) <= seen and n["reading"].strip()
                    and not n["practice"] and n["title"].strip(), "node or unsupported binding " + key)
            nodes[key] = course
            seen.add(key)
            if course == "system-design":
                challenges.extend(n["challenge_keys"])
            urls = [r["url"] for r in n["resources"]]
            require(len(set(urls)) == len(urls) >= 2, "missing or duplicate resource")
            for url in urls:
                ref, parsed = registry[url], urlsplit(url)
                require(parsed.scheme == "https" and parsed.hostname and not parsed.username
                        and ref["http"] == 200 and ref["title"] and ref["author"] and ref["checked"]
                        and ref["usage"] == "external link only", "invalid attribution")
                links.setdefault(url, []).append(key)
            plan[key] = dict(course=course, prerequisites=n["prerequisites"], sha256=digest(n),
                             resources=urls, status="unbound")
    require(len(challenges) == len(set(challenges)) and set(challenges) == designs.keys(), "design coverage")
    require(mapping.keys() == questions.keys() and set(mapping.values()) == nodes.keys(),
            "quiz objective coverage")
    unique = set()
    counts = {}
    for key, item in questions.items():
        course = nodes[mapping[key]]
        valid_item(item, "dsa" if course == "dsa" else "beyond-leetcode")
        normalized = " ".join(item["question"].casefold().split())
        require(normalized not in unique, "duplicate question")
        unique.add(normalized)
        counts[course] = counts.get(course, 0) + 1
    require(counts == dict(dsa=80, os=25, networking=25, architecture=20, lld=25,
                           **{"system-design": 25}), "question allocation")
    for k, original in dict(load("quiz-drafts"), **{"os-fairness": load("os-quiz")}).items():
        require(questions[k] == original, "changed submitted draft")
    return dict(programs=plan, challenges={k: digest(v) for k,v in designs.items()},
                quiz_counts=counts, quizzes_sha256=digest(questions), objectives_sha256=digest(mapping),
                resources=[dict(registry[url], nodes=keys) for url,keys in sorted(links.items())])
