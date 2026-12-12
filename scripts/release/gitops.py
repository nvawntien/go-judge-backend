"""Select published digests for native Kustomize; never deploy to a cluster."""

import argparse
import base64
import json
import os
from pathlib import Path
import subprocess
import tempfile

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


def manifests(record, source):
    payload = verify_record(record, source)
    if payload["kind"] != "canonical":
        raise Refused("only canonical publication may select staging images")
    images = []
    for name, image in sorted(payload["images"].items()):
        if name == "kafka-init":
            if image != payload["images"]["kafka"]:
                raise Refused("Kafka initialization and broker identities differ")
            continue
        if name not in IMAGE_NAMES:
            raise Refused("unmapped workload: " + name)
        repository, digest = image.rsplit("@", 1)
        images.append({"name": IMAGE_NAMES[name], "newName": repository, "digest": digest})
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


def select(root, record, source):
    if not SHA.fullmatch(source):
        raise Refused("exact source required")
    # A late successful build must not overwrite a newer source selection.
    # The workflow subsequently uses a normal fast-forward push, without retry
    # or force, so an intervening branch advance rejects this update atomically.
    if latest_source(root) != source:
        print("Skip stale publication; develop has advanced.")
        return False
    desired = manifests(record, source)
    snapshot = render(root, desired)
    payload = verify_record(record, source)
    selected = {key: payload[key] for key in ("source", "images", "versions", "configuration_revision")}
    selected["bundle"] = record["bundle"]
    directory = root / VERSION_PATH
    directory.mkdir(parents=True, exist_ok=True)
    (directory / "workloads.yaml").write_text(snapshot)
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
