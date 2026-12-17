"""Pure S1 promotion checks. Never build, contact a cluster or apply resources here."""
from collections import Counter
from configparser import ConfigParser
from datetime import datetime, timedelta, timezone
from pathlib import Path
import json
import re

import yaml

from policy import Refused, SHA, canonical, digest, verify_record

SNAPSHOT = Path("infra/kubernetes/gitops")
FILES = ("workloads.yaml", "notification.yaml")
ACCEPTANCE = frozenset("dns tls website envoy catalog auth authorization learning design quiz judge contest premium inbox admin schemas fences images health resources errors".split())


# Reviewed split v14 inventory. New controllers, admission surfaces or ingress
# require an explicit reader change even when every previous image matches.
V14_OBJECTS = {('admissionregistration.k8s.io/v1', 'ValidatingAdmissionPolicy'): 5,
 ('admissionregistration.k8s.io/v1', 'ValidatingAdmissionPolicyBinding'): 30,
 ('apps/v1', 'Deployment'): 19,
 ('batch/v1', 'Job'): 7,
 ('networking.k8s.io/v1', 'NetworkPolicy'): 86,
 ('rbac.authorization.k8s.io/v1', 'ClusterRole'): 1,
 ('rbac.authorization.k8s.io/v1', 'ClusterRoleBinding'): 6,
 ('rbac.authorization.k8s.io/v1', 'Role'): 18,
 ('rbac.authorization.k8s.io/v1', 'RoleBinding'): 18,
 ('storage.k8s.io/v1', 'StorageClass'): 2,
 ('traefik.io/v1alpha1', 'IngressRoute'): 4,
 ('traefik.io/v1alpha1', 'Middleware'): 8,
 ('traefik.io/v1alpha1', 'ServersTransport'): 1,
 ('traefik.io/v1alpha1', 'TLSOption'): 3,
 ('v1', 'ConfigMap'): 17,
 ('v1', 'Namespace'): 2,
 ('v1', 'PersistentVolume'): 4,
 ('v1', 'PersistentVolumeClaim'): 8,
 ('v1', 'PodTemplate'): 26,
 ('v1', 'Secret'): 4,
 ('v1', 'Service'): 20,
 ('v1', 'ServiceAccount'): 26}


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
        if kind == "Service":
            spec = obj["spec"]
            require(spec.get("type","ClusterIP") == "ClusterIP" and not spec.get("externalIPs"),
                    "public service exposure")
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
            if key == "contest-service":
                require([v.get("value") for v in container["env"]
                         if v["name"] == "CONTEST_REMINDER_FACTS"] == ["false"], "reminders enabled")
            if key == "notification-service":
                env = {v["name"]: v.get("value") for v in container["env"]}
                for flag in ("NOTIFICATION_ENABLE_EMAIL", "NOTIFICATION_ENABLE_INAPP_ADMISSION"):
                    require(env.get(flag) == "false", "physical delivery enabled")
    expected = Counter(dict.fromkeys(selected["images"], 1))
    expected["migrate"] = 6
    require(seen == expected, "incomplete workload inventory")


GRAFANA_URL = "https://astracode.app/grafana/"


def grafana_route():
    # Build the S1 rule locally. Never promote staging routes or their auth middleware.
    return {
        "kind": "Rule",
        "match": ("Host(`astracode.app`) && (Path(`/grafana`) || PathPrefix(`/grafana/`))"
                  " && !PathPrefix(`/grafana/metrics`) && !PathPrefix(`/grafana/api/live`)"
                  " && !HeaderRegexp(`Upgrade`, `.+`) && !HeaderRegexp(`Connection`, `(?i)upgrade`)"),
        "middlewares": [{"name": "grafana-concurrency"}, {"name": "grafana-buffer"}],
        "services": [{"name": "grafana", "port": 3000, "serversTransport": "grafana-timeouts"}],
    }


def grafana_static_route():
    # Large HTTP/2 asset bursts must not consume the interactive request budget.
    route = grafana_route()
    route["match"] += " && PathPrefix(`/grafana/public/`) && (Method(`GET`) || Method(`HEAD`))"
    route["priority"] = 300
    route["middlewares"][0] = {"name": "grafana-static-concurrency"}
    return route


def grafana_limits():
    for kind, suffix, spec in (
        ("Middleware", "concurrency", {"inFlightReq": {"amount": 8}}),
        ("Middleware", "static-concurrency", {"inFlightReq": {"amount": 64}}),
        ("Middleware", "buffer", {"buffering": {
            "maxRequestBodyBytes": 1048576, "memRequestBodyBytes": 1048576,
            "maxResponseBodyBytes": 4194304, "memResponseBodyBytes": 4194304}}),
        ("ServersTransport", "timeouts", {"forwardingTimeouts": {
            "dialTimeout": "2s", "idleConnTimeout": "5s", "responseHeaderTimeout": "5s"}}),
    ):
        yield {"apiVersion": "traefik.io/v1alpha1", "kind": kind,
               "metadata": {"namespace": "astracode-app", "name": "grafana-" + suffix},
               "spec": spec}


def verify_grafana(docs):
    deploy, = [o for o in docs if o["kind"] == "Deployment" and o["metadata"]["name"] == "grafana"]
    pod = deploy["spec"]["template"]["spec"]
    container, = pod["containers"]
    env = [v for v in container["env"] if v["name"].startswith("GF_")]
    expected = {"GF_SERVER_DOMAIN": "astracode.app", "GF_SERVER_ROOT_URL": GRAFANA_URL,
                "GF_SERVER_SERVE_FROM_SUB_PATH": "true"}
    for key in ("GF_SECURITY_ADMIN_USER", "GF_SECURITY_ADMIN_PASSWORD"):
        require([v for v in env if v["name"] == key] == [
            {"name": key, "valueFrom": {"secretKeyRef": {"name": "grafana-runtime", "key": key}}}
        ], "unexpected Grafana administrator binding")
    require(len(env) == len(expected) + 2 and
            {v["name"]: v.get("value") for v in env} ==
            dict(expected, GF_SECURITY_ADMIN_USER=None, GF_SECURITY_ADMIN_PASSWORD=None)
            and not container.get("envFrom"), "unsafe Grafana overrides")
    mount, = [m for m in container["volumeMounts"] if m["mountPath"] == "/etc/grafana/grafana.ini"]
    volume, = [v for v in pod["volumes"] if v["name"] == mount["name"]]
    config, = [o for o in docs if o["kind"] == "ConfigMap" and
               o["metadata"]["name"] == volume["configMap"]["name"]]
    ini = ConfigParser(interpolation=None)
    ini.read_string(config["data"][mount["subPath"]])
    # Keep the existing immutable ConfigMap unchanged. GF_SERVER_ROOT_URL takes precedence.
    require(ini["server"]["root_url"] == "https://grafana.astracode-app.svc/"
            and ini["server"].getboolean("enforce_domain")
            and ini["security"].getboolean("cookie_secure")
            and ini["auth.anonymous"].getboolean("enabled") is False
            and ini["users"].getboolean("allow_sign_up") is False
            and ini["users"]["auto_assign_org_role"] == "Viewer"
            and ini["users"].getboolean("viewers_can_edit") is False,
            "unsafe Grafana login or Viewer defaults")


def render(snapshots, selected):
    """Project the accepted, split Kustomize snapshots into an isolated S1 cluster."""
    require(json.loads(snapshots["release.json"]) == selected, "different release selection")
    output = {}
    objects = []
    split = {name: list(yaml.safe_load_all(snapshots[name])) for name in FILES}
    inventory = Counter((o['apiVersion'], o['kind']) for part in split.values() for o in part)
    require(inventory == V14_OBJECTS, "unapproved staging resource inventory")
    for filename, docs in split.items():
        kept = []
        prefix = "notification-" if filename == "notification.yaml" else ""
        release_maps = [obj for obj in docs if obj["kind"] == "ConfigMap"
                        and obj["metadata"]["name"].startswith(prefix + "native-release-")]
        require(len(release_maps) == 1 and release_maps[0].get("immutable") is True and
                release_maps[0]["data"] == dict(source=selected["source"], bundle=selected["bundle"],
                    release_format="application/vnd.astracode.release.v14+json"), "incorrect hook metadata")
        release_name = release_maps[0]["metadata"]["name"]
        for obj in docs:
            name = obj["metadata"]["name"]
            # S1 owns its Auth-only SMTP egress through the reviewed Terraform output.
            if obj["kind"] == "NetworkPolicy":
                rules = obj["spec"].get("egress", [])
                for rule in list(rules):
                    if any(port.get("port") == 587 for port in rule.get("ports", [])):
                        require(name == "auth-service" and obj["metadata"]["namespace"] == "astracode-app"
                                and rule == {"to": [{"ipBlock": {"cidr": "192.178.226.108/32"}}],
                                             "ports": [{"protocol": "TCP", "port": 587}]},
                                "unexpected SMTP policy")
                        rules.remove(rule)
            if obj["kind"] == "Job" and name.startswith("migrate"):
                env = obj["spec"]["template"]["spec"]["containers"][0]["env"]
                for var, key in (("ASTRA_RELEASE_SOURCE", "source"), ("ASTRA_RELEASE_FORMAT", "release_format")):
                    require([item for item in env if item["name"] == var] == [
                        dict(name=var, valueFrom=dict(configMapKeyRef=dict(name=release_name, key=key)))
                    ], "migration hook detached from receipt")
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
                require(filename == "workloads.yaml" and obj["metadata"]["namespace"] == "astracode-app"
                        and obj["spec"]["entryPoints"] == ["websecure"], "wrong production ingress")
                obj["spec"]["tls"] = {"secretName": "production-tls"}
                obj["spec"]["routes"].extend([grafana_route(), grafana_static_route()])
                kept.extend(grafana_limits())
            kept.append(obj)
        raw = json.dumps(kept)
        for old, new in (("https://grafana.staging.astracode.app/", "https://grafana.astracode-app.svc/"),
                         ("https://staging.astracode.app/grafana/", GRAFANA_URL),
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
    verify_grafana(objects)
    require(sum(o["kind"] == "IngressRoute" for o in objects) == 1, "expected one production ingress")
    return output
