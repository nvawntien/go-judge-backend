"""Render the approved S2 Contest selection for review outside the GitOps tree.
No activation, sync, credential generation or delivery authorization.
"""
import argparse
import copy
import json
from pathlib import Path
import tempfile

import yaml

import build
import gitops
from s2_contest import bindings
from policy import Refused, digest, verify_record

SOURCE = "d19b6f56325b098e5aae7dbdf4898e49b45a6dbf"
BUNDLE = "sha256:4617f006b731d25382c4e47de5b5b68ccf37c950c9e4ed6555e104998b0775b9"
BASE = "8209ddd618af791487f715ce85c783334977817b"
WAVE = "argocd.argoproj.io/sync-wave"


def one(objects, kind, name):
    obj, = [o for o in objects if o["kind"] == kind and o["metadata"]["name"] == name
            and o["metadata"].get("namespace") in (None, "astracode-app")]
    return obj


def migration(core, optional):
    # Own a separate scope. Neither existing migration identity acquires any
    # additional scale rights. The zero-replica Deployment must exist first.
    def clone(kind, old, new):
        obj = copy.deepcopy(one(core, kind, old))
        obj["metadata"]["name"] = new
        core.append(obj)
        return obj

    name = "migrate-contest"
    job = clone("Job", "migrate", name)
    job["metadata"]["annotations"][WAVE] = "-1"
    pod = job["spec"]["template"]
    for meta in (job["metadata"], pod["metadata"]):
        meta["labels"].update({"app.kubernetes.io/name": name, "astracode.io/template": name})
    pod["spec"]["serviceAccountName"] = name
    scope, = [e for e in pod["spec"]["containers"][0]["env"] if e["name"] == "ASTRA_MIGRATION_SCOPE"]
    scope["value"] = "contest"
    clone("PodTemplate", "approved-migrate", "approved-" + name)["template"] = copy.deepcopy(pod)
    binding = clone("ValidatingAdmissionPolicyBinding", "astracode-workloads-migrate",
                    "astracode-workloads-" + name)["spec"]
    binding["paramRef"]["name"] = "approved-" + name
    binding["matchResources"]["objectSelector"]["matchLabels"]["astracode.io/template"] = name
    validations = one(core, "ValidatingAdmissionPolicy", "astracode-workload-names")["spec"]["validations"]
    for i in (0, 4, 5):
        expression = validations[i]["expression"]
        if expression.count('"migrate-notification"') != 1:
            raise Refused("unexpected migration admission rules")
        validations[i]["expression"] = expression.replace('"migrate-notification"', '"migrate-notification","migrate-contest"')
    clone("ServiceAccount", "migrate", name)
    role = "migration-contest-quiesce"
    clone("Role", "migration-quiesce", role)["rules"][0]["resourceNames"] = [
        "contest-service", "submission-service", "notification-service"]
    rb = clone("RoleBinding", "migration-quiesce", role)
    rb["roleRef"]["name"] = role
    rb["subjects"][0]["name"] = name
    clone("ClusterRoleBinding", "astracode-migration-node-reader",
          "astracode-contest-migration-node-reader")["subjects"][0]["name"] = name
    for policy in ("migrate", "migration-api"):
        selector = clone("NetworkPolicy", policy, policy + "-contest")["spec"]["podSelector"]
        selector["matchLabels"]["app.kubernetes.io/name"] = name
    db = copy.deepcopy(one(optional, "NetworkPolicy", "postgres-from-migrate-notification"))
    db["metadata"]["name"] = "postgres-from-migrate-contest"
    core.append(db)
    db["spec"]["ingress"][0]["from"][0]["podSelector"]["matchLabels"]["app.kubernetes.io/name"] = name


def contest_retirement(core):
    policy = one(core, "ValidatingAdmissionPolicy", "astracode-workloads")
    rule, = policy["spec"]["matchConditions"]
    anchor = '"notification-service"]'
    if (rule["name"] != "unchanged-replicaset-retirement"
            or rule["expression"].count(anchor) != 1 or '"contest-service"' in rule["expression"]):
        raise Refused("unexpected retirement policy")
    rule["expression"] = rule["expression"].replace(anchor, '"notification-service", "contest-service"]')


def candidate(record, repo, *, prestage=False):
    if record["bundle"] != BUNDLE:
        raise Refused("release outside campaign")
    payload = verify_record(record, SOURCE)
    if payload["merge"] != dict(base="develop", pull_request=250, source=SOURCE):
        raise Refused("unexpected protected source")
    if build.output("git", "rev-parse", SOURCE + ":" + gitops.VERSION_PATH, cwd=repo) != BASE:
        raise Refused("unexpected staging baseline")
    with tempfile.TemporaryDirectory() as temp:
        root = build.source_tree(repo, SOURCE, Path(temp))
        rendered = build.render_bound(root, "staging", "s2", SOURCE, moderation=True, contest=True)
        if digest(rendered.encode()) != payload["environments"]["s2"]["render"]:
            raise Refused("S2 source render differs from protected receipt")
        desired = gitops.manifests(record, SOURCE, contest=True)
        desired["components"].extend(["../../components/notification-moderation", "../../components/contest"])
        core, optional = [list(yaml.safe_load_all(text)) for text in
                          gitops.split_snapshot(gitops.render(root, desired))]
        if prestage:
            baseline = root / gitops.VERSION_PATH
            files = {name: (baseline / name).read_text() for name in
                     ("workloads.yaml", "notification.yaml", "release.json")}
            previous = list(yaml.safe_load_all(files["workloads.yaml"]))
            policy = one(previous, "ValidatingAdmissionPolicy", "astracode-workload-names")
            rule = policy["spec"]["validations"][0]
            if rule["expression"].count('"notification-service"') != 1:
                raise Refused("unexpected staging policy")
            rule["expression"] = rule["expression"].replace(
                '"notification-service"', '"notification-service", "contest-service"')
            deployment = one(core, "Deployment", "contest-service")
            if deployment["spec"]["replicas"] != 0:
                raise Refused("prestage must remain closed")
            template = deployment["spec"]["template"]["spec"]
            if (template != one(core, "PodTemplate", "approved-contest-service")["template"]["spec"]
                    or [c["image"] for c in template["containers"]] != [payload["images"]["contest-service"]]):
                raise Refused("unexpected prestage template")
            for kind, name in (("ServiceAccount", "contest-service"),
                               ("PodTemplate", "approved-contest-service"),
                               ("ValidatingAdmissionPolicyBinding", "astracode-workloads-contest-service"),
                               ("Deployment", "contest-service")):
                previous.append(one(core, kind, name))
            files["workloads.yaml"] = yaml.safe_dump_all(previous, sort_keys=False)
            return files
    migration(core, optional)
    contest_retirement(core)
    contest = one(core, "Deployment", "contest-service")
    contest["spec"]["replicas"] = 1
    contest["metadata"].setdefault("annotations", {})[WAVE] = "0"
    resources = contest["spec"]["template"]["spec"]["containers"][0]["resources"]
    if resources != {"requests": {"cpu": "50m", "memory": "64Mi"}, "limits": {"cpu": "1", "memory": "512Mi"}}:
        raise Refused("Contest limits differ")
    one(core, "PodTemplate", "approved-contest-service")["metadata"].setdefault(
        "annotations", {}).update({WAVE: "-5", "astracode.io/activation": "authorized"})
    bindings.prepare(core, optional, payload["images"], one)
    docs = core + optional
    seen = set()
    for obj in docs:
        if obj["kind"] not in ("Job", "Deployment"):
            continue
        pod = obj["spec"]["template"]["spec"]
        name = obj["metadata"]["name"]
        if pod != one_for_namespace(docs, obj, "approved-" + name)["template"]["spec"]:
            raise Refused("template mismatch for " + name)
        for container in pod["containers"]:
            key = container["name"]
            if name == "notification-service" and key in ("contest-clock", "contest-sink"):
                key = "migrate"
            if container["image"] != payload["images"][key]:
                raise Refused("image mismatch for " + key)
            seen.add(key)
    if seen != set(payload["images"]):
        raise Refused("incomplete image inventory")
    selected = {k: payload[k] for k in ("source", "images", "versions", "configuration_revision")}
    return {"workloads.yaml": yaml.safe_dump_all(core, sort_keys=False),
            "notification.yaml": yaml.safe_dump_all(optional, sort_keys=False),
            "release.json": json.dumps(dict(selected, bundle=BUNDLE), indent=2, sort_keys=True) + "\n"}


def one_for_namespace(objects, obj, name):
    template, = [o for o in objects if o["kind"] == "PodTemplate" and o["metadata"]["name"] == name
                 and o["metadata"]["namespace"] == obj["metadata"]["namespace"]]
    return template


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--prestage", action="store_true", help="render only the closed first-install prerequisites")
    parser.add_argument("receipt", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    if args.output.resolve().is_relative_to(build.ROOT):
        raise Refused("use a new directory outside the checkout")
    snapshots = candidate(json.loads(args.receipt.read_text()), build.ROOT, prestage=args.prestage)
    args.output.mkdir(mode=0o700)
    for name, content in snapshots.items():
        (args.output / name).write_text(content)
