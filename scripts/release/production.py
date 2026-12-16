"""Pure S1 promotion checks. Never build, contact a cluster or apply resources here."""
from collections import Counter
from datetime import datetime, timedelta, timezone
from pathlib import Path
import json
import re

import yaml

from policy import Refused, SHA, canonical, digest, verify_record

SNAPSHOT = Path("infra/kubernetes/gitops")
FILES = ("workloads.yaml", "notification.yaml")
ACCEPTANCE = frozenset("dns tls website envoy catalog auth authorization learning design quiz judge contest premium inbox admin schemas fences images health resources errors".split())


def require(condition, message):
    if not condition:
        raise Refused(message)


def verify_selection(record, selected):
    payload = verify_record(record, selected["source"])
    require(payload["kind"] == "canonical" and payload["contract_version"] == 14,
            "production reader requires canonical v14")
    expected = {key: payload[key] for key in ("source", "configuration_revision", "images", "versions")}
    require(selected == dict(expected, bundle=record["bundle"]), "selection differs from receipt")
    require(payload["source"] == payload["configuration_revision"], "unreviewed configuration revision")
    return payload


def validate_evidence(evidence, selection, snapshots, observed, now):
    require(SHA.fullmatch(observed) and evidence["observed"] == observed, "unverified observation")
    require(evidence["selection"] == selection and evidence["snapshots"] == {
        file: digest(raw) for file, raw in snapshots.items()
    }, "staging snapshot changed")
    selected = json.loads(snapshots["release.json"])
    require(evidence["release"] == selected, "incorrect receipt, schema or image inventory")
    require(evidence["checks"] == dict.fromkeys(ACCEPTANCE, "PASS"), "incomplete acceptance")
    require(evidence["applications"] == {
        name: {"revision": observed, "health": "Healthy", "sync": "Synced"}
        for name in ("astracode-staging", "astracode-staging-notification")
    }, "Argo revisions or health differ")
    require(evidence["running"] == {k: v for k, v in selected["images"].items()
            if k not in ("migrate", "kafka-init")}, "live workload inventory differs")
    require(evidence["hooks"] == {k: selected["images"][k] for k in ("migrate", "kafka-init")},
            "hook image evidence differs")
    require(timedelta(0) <= now - datetime.fromisoformat(evidence["verified_at"]) <= timedelta(hours=24),
            "expired or future acceptance")
    require(evidence["profile"] == "production-compatible" and evidence["limitations"] == [],
            "release limitations require resolution")


def verify_workloads(objects, selected):
    keyed = {(o["kind"], o["metadata"].get("namespace"), o["metadata"]["name"]): o for o in objects}
    require(len(keyed) == len(objects), "ambiguous resource identity")
    seen = Counter()
    for (kind, ns, name), obj in keyed.items():
        if kind == "Secret":
            require(not obj.get("data") and not obj.get("stringData"), "embedded secret")
        if kind not in ("Deployment", "Job"):
            continue
        spec = obj["spec"]["template"]["spec"]
        require(spec == keyed["PodTemplate", ns, "approved-" + name]["template"]["spec"],
                "admission template mismatch")
        require(not spec.get("ephemeralContainers"), "unexpected images")
        init = spec.get("initContainers", [])
        required = ["verify-retained-storage"] if name in ("alloy", "grafana", "prometheus", "victorialogs") else []
        if name == "grafana":
            required.append("grafana-plugin")
        require([c["name"] for c in init] == required, "init container inventory")
        for c in init:
            key = "grafana" if c["name"] == "grafana-plugin" else "migrate"
            require(c["image"] == selected["images"][key], "init image mismatch")
        for container in spec["containers"]:
            key = container["name"]
            require(container["image"] == selected["images"][key], "container identity mismatch")
            seen[key] += 1
            if key == "notification-service":
                env = {v["name"]: v.get("value") for v in container["env"]}
                for flag in ("NOTIFICATION_ENABLE_EMAIL", "NOTIFICATION_ENABLE_INAPP_ADMISSION"):
                    require(env.get(flag) == "false", "physical delivery enabled")
    expected = Counter(dict.fromkeys(selected["images"], 1))
    expected["migrate"] = 6
    require(seen == expected, "incomplete workload inventory")


def render(snapshots, selected):
    """Project the accepted, split Kustomize snapshots into an isolated S1 cluster."""
    output = {}
    objects = []
    for filename in FILES:
        docs = list(yaml.safe_load_all(snapshots[filename]))
        kept = []
        for obj in docs:
            name = obj["metadata"]["name"]
            if name == "tester-lease" or obj["kind"] in ("TLSOption", "ServersTransport"):
                continue
            if obj["kind"] in ("IngressRoute", "Middleware"):
                if obj["kind"] == "Middleware" or name != "tester":
                    continue
                require(obj["spec"]["routes"] == [{
                    "kind": "Rule", "match": "Host(`staging.astracode.app`)",
                    "services": [{"name": "envoy", "port": 8080}]
                }], "unrecognized ingress")
                obj["metadata"]["name"] = "production"
                obj["spec"]["tls"] = {"secretName": "production-tls"}
            kept.append(obj)
        raw = json.dumps(kept)
        for old, new in (("https://grafana.staging.astracode.app/", "https://grafana.astracode-app.svc/"),
                         ("https://staging.astracode.app/grafana/", "https://grafana.astracode-app.svc/"),
                         ("staging.astracode.app", "astracode.app"),
                         ("10.72.0.4", "10.71.0.4"),
                         ("spiffe://astracode/s2/", "spiffe://astracode/s1/"),
                         ("s2-notification-v1", "s1-notification-v1")):
            raw = raw.replace(old, new)
        raw = re.sub(r'\bs2\b', 's1', raw)
        require(not re.search(r"(?i)\bstaging\b|\bs[23]\b|10\.7[23]\.|astras[23]", raw),
                "non-production binding retained")
        docs = json.loads(raw)
        objects.extend(docs)
        output[filename] = yaml.safe_dump_all(docs, sort_keys=False).encode()
    verify_workloads(objects, selected)
    require(sum(o["kind"] == "IngressRoute" for o in objects) == 1, "expected only the public product route")
    return output
