"""Opt-in canonical Quiz release. No environment or command-line activation."""
import hashlib
from pathlib import Path

import yaml

from policy import Refused

BOOTSTRAP = Path("infra/kubernetes/components/quiz-staging/quiz-envoy.prod.yaml")
OVERLAY = Path("infra/kubernetes/overlays/staging/notification-envoy.prod.yaml")
# Generated with --notifications --membership --quiz-moderation.
GATEWAY_SHA256 = "be2b5081fc1fe9c598e257758457fb84d9b2d1c1c4f86781539a57930ff0cd5c"
VERSIONS = {"auth": 4, "problem": 9, "submission": 2, "notification": 5}
COMPONENT = "../../components/quiz-staging"


def selected(root):
    path = root / BOOTSTRAP
    if path.is_symlink():
        raise Refused("Quiz bootstrap cannot be a link")
    if not path.exists():
        return False
    if not path.is_file() or hashlib.sha256(path.read_bytes()).hexdigest() != GATEWAY_SHA256:
        raise Refused("unreviewed Quiz bootstrap")
    for owner, version in VERSIONS.items():
        files = sorted((root / "services" / owner / "migrations").glob("*.sql"))
        if len(files) != version or any(not f.name.startswith(f"{i:05d}_") or f.is_symlink()
                                        for i, f in enumerate(files, 1)):
            raise Refused("Quiz migration set differs for " + owner)
    return True


def website_args(kind, name, enabled):
    if kind != "canonical" or name != "website":
        return []
    args = ["--build-arg", "NEXT_PUBLIC_NOTIFICATIONS_ENABLED=true"]
    if enabled:
        args += ["--build-arg", "NEXT_PUBLIC_NOTIFICATION_REVIEW_DETAILS=true"]
    return args


def check_gateway(root, source, files):
    # Match the publisher's only bootstrap substitutions. Compare the complete
    # result including the edge filter, not a subset of route names.
    gateway = (root / BOOTSTRAP).read_text().replace("environment: unknown", "environment: s2")
    gateway = gateway.replace("version: unknown", "version: sha-" + source)
    if (set(files) != {"envoy.yaml", "edge.lua"} or
            yaml.safe_load(files["envoy.yaml"]) != yaml.safe_load(gateway) or
            files["edge.lua"] != (root / "envoy/edge.lua").read_text()):
        raise Refused("Quiz requires the exact source-bound gateway")


def check_release(root, source, payload):
    migrations = {owner + "/" + f.name: hashlib.sha256(f.read_bytes()).hexdigest()
                  for owner in VERSIONS for f in (root / "services" / owner / "migrations").glob("*.sql")}
    if (payload["versions"] != VERSIONS or payload["migration_files"] != migrations or
            payload["configuration_revision"] != source or payload["kind"] != "canonical"):
        raise Refused("Quiz requires the owning canonical migration set and source")
    check_gateway(root, source, payload["environments"]["s2"]["files"]["envoy"])


def check_snapshot(root, source, core, optional):
    objects = {(o["kind"], o["metadata"]["name"]): o for part in (core, optional)
               for o in yaml.safe_load_all(part) if o["metadata"].get("namespace") == "astracode-app"}
    caller = {"matchLabels": {"app.kubernetes.io/name": "problem-service"}}
    ingress = objects["NetworkPolicy", "auth-private-ingress"]["spec"]
    egress = objects["NetworkPolicy", "auth-private-callers"]["spec"]
    if (ingress["ingress"] != [{"from": [{"podSelector": caller}], "ports": [{"protocol": "TCP", "port": 9092}]}]
            or egress["podSelector"] != caller):
        raise Refused("unexpected private Auth caller")
    gateway = objects["Deployment", "envoy"]["spec"]["template"]["spec"]
    ref, = [v["configMap"]["name"] for v in gateway["volumes"] if v["name"] == "config"]
    check_gateway(root, source, objects["ConfigMap", ref]["data"])
    for name, flag in (("auth-service", "AUTH_PRIVATE_ENABLE_FEATURES"),
                       ("submission-service", "SUBMISSION_PRIVATE_ENABLE_REVIEW_SOLVES"),
                       ("problem-service", "PROBLEM_COMMUNITY_ENABLED"),
                       ("notification-service", "NOTIFICATION_ENABLE_MODERATION")):
        pod = objects["Deployment", name]["spec"]["template"]["spec"]
        if pod != objects["PodTemplate", "approved-" + name]["template"]["spec"]:
            raise Refused("unapproved template for " + name)
        container, = [c for c in pod["containers"] if c["name"] == name]
        env = {e["name"]: e.get("value") for e in container["env"]}
        expected = "review-account" if name == "auth-service" else "true"
        if len(env) != len(container["env"]) or env.get(flag) != expected or "PROBLEM_DIGEST_ENABLED" in env:
            raise Refused("unexpected authority profile for " + name)
        if name == "auth-service":
            volume, = [v["secret"] for v in pod["volumes"] if v["name"] == "auth-private-credentials"]
            if ({item["key"] for item in volume["items"]} != {"tls.crt", "tls.key", "client-ca.crt"} or
                    set(env).intersection({"AUTH_PRIVATE_DATABASE_URL", "AUTH_PRIVATE_DIRECTORY_DATABASE_URL",
                                           "AUTH_PRIVATE_DIRECTORY_SIGNING_KEY_FILE", "AUTH_PRIVATE_NOTIFICATION_URI"})):
                raise Refused("unrelated private Auth binding")
        if name == "notification-service":
            switches = {k: v for k, v in env.items() if k.startswith("NOTIFICATION_ENABLE_")}
            if switches != {flag: "true", "NOTIFICATION_ENABLE_FEATURES": "inbox,realtime"}:
                raise Refused("unexpected Notification worker")
