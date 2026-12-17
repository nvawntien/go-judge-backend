"""Select published digests for native Kustomize; never deploy to a cluster."""

import argparse
import base64
import copy
import json
import os
from pathlib import Path
import subprocess
import tempfile

import yaml

import quiz

from policy import Refused, SHA, verify_record

VERSION_PATH = "infra/kubernetes/gitops/staging"
IMAGE_NAMES = {
    **{n: "offline.invalid/astracode/" + n for n in (
        "auth-service", "problem-service", "submission-service", "judge-worker", "website", "migrate", "notification-service"
    )},
    "go-judge": "offline.invalid/astracode/sandbox",
    "envoy": "envoyproxy/envoy",
    "postgres": "postgres",
    "redis": "redis",
    "kafka": "bitnamilegacy/kafka",
    "minio": "ghcr.io/nvawntien/astracode/dependencies/minio",
    "alloy": "grafana/alloy",
    "victorialogs": "victoriametrics/victoria-logs",
    "prometheus": "prom/prometheus",
    "grafana": "offline.invalid/astracode/grafana",
}


def latest_source(root):
    return subprocess.check_output([
        "git", "log", "--first-parent", "-1", "--format=%H", "HEAD", "--", ".",
        ":(exclude)infra/kubernetes/gitops/**",
    ], cwd=root, text=True).strip()


def manifests(record, source, *, contest=False):
    payload = verify_record(record, source)
    if payload["kind"] != "canonical":
        raise Refused("only canonical publication may select staging images")
    image_names = dict(IMAGE_NAMES)
    if contest:
        if payload["contract_version"] >= 5:
            image_names["learning-service"] = "offline.invalid/astracode/learning-service"
        if payload["contract_version"] in (9, 10, 11, 12, 13, 14):
            image_names["discussion-service"] = "offline.invalid/astracode/discussion-service"
        if payload["contract_version"] in (13, 14):
            image_names["analytics-service"] = "offline.invalid/astracode/analytics-service"
        image_names["contest-service"] = "offline.invalid/astracode/contest-service"
    images = []
    for name, image in sorted(payload["images"].items()):
        if name == "kafka-init":
            if image != payload["images"]["kafka"]:
                raise Refused("Kafka initialization and broker identities differ")
            continue
        if name not in image_names:
            raise Refused("unmapped workload: " + name)
        repository, digest = image.rsplit("@", 1)
        images.append({"name": image_names[name], "newName": repository, "digest": digest})
    generators = [{
        "name": name + "-config",
        "namespace": "astracode-judge" if name == "judge-worker" else "astracode-app",
        "behavior": "replace",
        "literals": [key + "=" + value for key, value in sorted(files.items())],
    } for name, files in sorted(payload["environments"]["s2"]["files"].items())]
    generators.append({"name": "native-release", "namespace": "astracode-app",
                       "literals": ["source=" + source, "bundle=" + record["bundle"],
                                    "release_format=" + json.loads(base64.b64decode(record["manifest"]))["artifactType"]]})
    return {
        "apiVersion": "kustomize.config.k8s.io/v1beta1", "kind": "Kustomization",
        "resources": ["../../overlays/staging"], "images": images,
        "components": ["../../components/on-demand"],
        "configMapGenerator": generators,
        "generatorOptions": {"immutable": True,
            "labels": {"astracode.io/environment": "s2"},
            "annotations": {"argocd.argoproj.io/sync-wave": "-5"}},
    }


def render(root, desired):
    # Publish a self-contained desired-state snapshot. A later feature merge
    # must not change live templates/config before its images pass publication.
    directory = root / "infra/kubernetes/gitops"
    directory.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".render-staging-", dir=directory) as temporary:
        path = Path(temporary)
        (path / "kustomization.yaml").write_text(json.dumps(desired))
        return subprocess.check_output(["kustomize", "build", str(path.resolve())], cwd=root, text=True)


def split_snapshot(snapshot):
    """Partition the verified render; each Kubernetes identity has one Argo owner.

    Shared infrastructure, policies and retained secrets stay with core. Only
    Notification resources and its independently fenced migration belong to the
    optional Application. No health dependency crosses the two Applications.
    """
    objects = list(yaml.safe_load_all(snapshot))
    optional_names = {
        "notification-service", "approved-notification-service",
        "astracode-workloads-notification-service", "astracode-workloads-migrate-notification", "notification-isolated",
        "postgres-from-notification", "redis-from-notification",
        "notification-probe", "notification-probe-command",
    }
    core, notification = [], []
    for obj in objects:
        (notification if obj["metadata"]["name"] in optional_names else core).append(obj)

    def find(kind, name):
        return next(o for o in core if o["kind"] == kind and o["metadata"]["name"] == name)

    job = find("Job", "migrate")
    approved = find("PodTemplate", "approved-migrate")
    # Build both approved templates from the same already-rendered PodSpec,
    # including verified image, config hashes, limits, secrets and placement.
    job["spec"]["template"]["spec"]["containers"][0]["env"].append(
        {"name": "ASTRA_MIGRATION_SCOPE", "value": "core"})
    approved["template"] = copy.deepcopy(job["spec"]["template"])
    # The base fail-closed binding exists even when the backend is disabled.
    if any(o["kind"] == "Deployment" and o["metadata"]["name"] == "notification-service"
           for o in notification):
        optional_job = copy.deepcopy(job)
        optional_job["metadata"]["name"] = "migrate-notification"
        for meta in (optional_job["metadata"], optional_job["spec"]["template"]["metadata"]):
            meta["labels"].update({"app.kubernetes.io/name": "migrate-notification",
                                   "astracode.io/template": "migrate-notification"})
        pod = optional_job["spec"]["template"]["spec"]
        pod["serviceAccountName"] = "migrate-notification"
        next(e for e in pod["containers"][0]["env"] if e["name"] == "ASTRA_MIGRATION_SCOPE")["value"] = "notification"
        optional_approved = copy.deepcopy(approved)
        optional_approved["metadata"]["name"] = "approved-migrate-notification"
        optional_approved["template"] = copy.deepcopy(optional_job["spec"]["template"])
        binding = copy.deepcopy(find("ValidatingAdmissionPolicyBinding", "astracode-workloads-migrate"))
        binding["metadata"]["name"] = "astracode-workloads-migrate-notification"
        binding["spec"]["paramRef"]["name"] = "approved-migrate-notification"
        binding["spec"]["matchResources"]["objectSelector"]["matchLabels"]["astracode.io/template"] = "migrate-notification"
        account = copy.deepcopy(find("ServiceAccount", "migrate"))
        account["metadata"]["name"] = "migrate-notification"
        notification.extend([optional_job, optional_approved, account])
        if not any(o["metadata"]["name"] == binding["metadata"]["name"] for o in notification):
            notification.append(binding)

        role = copy.deepcopy(find("Role", "migration-quiesce"))
        role["metadata"]["name"] = "migration-notification-quiesce"
        role["rules"][0]["resourceNames"] = ["notification-service"]
        notification.append(role)
        role_binding = copy.deepcopy(find("RoleBinding", "migration-quiesce"))
        role_binding["metadata"]["name"] = "migration-notification-quiesce"
        role_binding["roleRef"]["name"] = "migration-notification-quiesce"
        role_binding["subjects"][0]["name"] = "migrate-notification"
        notification.append(role_binding)
        # Reuse the existing read-only node Role, never grant a second owner
        # of that cluster resource or any Notification access to Judge scaling.
        node_binding = copy.deepcopy(find("ClusterRoleBinding", "astracode-migration-node-reader"))
        node_binding["metadata"]["name"] = "astracode-notification-migration-node-reader"
        node_binding["subjects"][0]["name"] = "migrate-notification"
        notification.append(node_binding)

        for name in ("migrate", "migration-api"):
            policy = copy.deepcopy(find("NetworkPolicy", name))
            policy["metadata"]["name"] = name + "-notification"
            policy["spec"]["podSelector"]["matchLabels"]["app.kubernetes.io/name"] = "migrate-notification"
            notification.append(policy)
        policy = copy.deepcopy(next(o for o in notification if o["kind"] == "NetworkPolicy" and o["metadata"]["name"] == "postgres-from-notification"))
        policy["metadata"]["name"] = "postgres-from-migrate-notification"
        policy["spec"]["ingress"][0]["from"][0]["podSelector"]["matchLabels"]["app.kubernetes.io/name"] = "migrate-notification"
        notification.append(policy)

        # Staging overrides validation 0: extend that rendered allowlist too.
        names = find("ValidatingAdmissionPolicy", "astracode-workload-names")
        expression = names["spec"]["validations"][0]["expression"]
        if '"migrate-notification"' not in expression:
            names["spec"]["validations"][0]["expression"] = expression.replace('"migrate"', '"migrate", "migrate-notification"')

    def references(value):
        found = set()
        def visit(item):
            if isinstance(item, dict):
                for key, child in item.items():
                    if key in {"configMap", "configMapRef", "configMapKeyRef"}:
                        found.add(child["name"])
                    visit(child)
            elif isinstance(item, list):
                for child in item:
                    visit(child)
        visit(value)
        return found

    def rename_refs(value, old, new):
        if isinstance(value, dict):
            for key, child in value.items():
                if key in {"configMap", "configMapRef", "configMapKeyRef"} and child.get("name") == old:
                    child["name"] = new
                rename_refs(child, old, new)
        elif isinstance(value, list):
            for child in value:
                rename_refs(child, old, new)

    # Clone shared immutable config (especially native-release) with its hash
    # preserved and a distinct name. Retained externally provisioned ConfigMaps
    # and TLS/credential Secrets remain stable references, never copied data.
    core_refs, optional_refs = references(core), references(notification)
    for config in list(core):
        if config["kind"] != "ConfigMap" or config["metadata"]["name"] not in optional_refs:
            continue
        old = config["metadata"]["name"]
        if old in core_refs:
            clone = copy.deepcopy(config)
            clone["metadata"]["name"] = "notification-" + old
            rename_refs(notification, old, clone["metadata"]["name"])
            notification.append(clone)
        else:
            core.remove(config)
            notification.append(config)

    def identity(obj):
        return (obj["apiVersion"].split("/")[0] if "/" in obj["apiVersion"] else "",
                obj["kind"], obj["metadata"].get("namespace", ""), obj["metadata"]["name"])
    identities = [identity(o) for o in core + notification]
    if len(identities) != len(set(identities)):
        raise Refused("duplicate GitOps resource ownership")
    return tuple(yaml.safe_dump_all(part, sort_keys=False) for part in (core, notification))


def select(root, record, source):
    if not SHA.fullmatch(source):
        raise Refused("exact source required")
    # A late successful build must not overwrite a newer source selection.
    # The workflow subsequently uses a normal fast-forward push, without retry
    # or force, so an intervening branch advance rejects this update atomically.
    if latest_source(root) != source:
        print("Skip stale publication; develop has advanced.")
        return False
    payload = verify_record(record, source)
    # The protected update workflow issues a write token only for selected=true.
    # V4 publication is independent of the separately authorized S2 campaign.
    if payload.get("contract_version") in (4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14):
        print("Hold Contest publication for separate staging authorization.")
        return False
    if (root / "services/contest/go.mod").is_file():
        raise Refused("Contest source cannot select a legacy receipt")
    desired = manifests(record, source)
    moderation = quiz.selected(root)
    if moderation:
        tracked = subprocess.check_output(
            ["git", "show", source + ":" + str(quiz.BOOTSTRAP)], cwd=root)
        if tracked != (root / quiz.BOOTSTRAP).read_bytes():
            raise Refused("Quiz bootstrap differs from release source")
        quiz.check_release(root, source, payload)
        desired["components"].append(quiz.COMPONENT)
    elif "GET /api/v1/content-reviews" in payload["environments"]["s2"]["files"]["envoy"].get("envoy.yaml", ""):
        raise Refused("Quiz gateway without matching source selection")
    snapshot = render(root, desired)
    core, notification = split_snapshot(snapshot)
    if moderation:
        quiz.check_snapshot(root, source, core, notification)
    selected = {key: payload[key] for key in ("source", "images", "versions", "configuration_revision")}
    selected["bundle"] = record["bundle"]
    directory = root / VERSION_PATH
    directory.mkdir(parents=True, exist_ok=True)
    (directory / "workloads.yaml").write_text(core)
    (directory / "notification.yaml").write_text(notification)
    (directory / "release.json").write_text(json.dumps(selected, indent=2, sort_keys=True) + "\n")
    (directory / "kustomization.yaml").unlink(missing_ok=True)
    return True


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, required=True)
    parser.add_argument("--receipt", type=Path, required=True)
    parser.add_argument("--source", required=True)
    args = parser.parse_args()
    selected = select(args.root, json.loads(args.receipt.read_text()), args.source)
    if os.environ.get("GITHUB_OUTPUT"):
        with open(os.environ["GITHUB_OUTPUT"], "a") as output:
            output.write("selected=" + str(selected).lower() + "\n")
