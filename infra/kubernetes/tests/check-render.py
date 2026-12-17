"""Check synthetic overlays against the pinned upstream Kubernetes and Traefik schemas."""

import json
import re
import sys
from pathlib import Path

import yaml
from jsonschema import Draft4Validator


def strict(schema):
    if isinstance(schema, dict):
        # OpenAPI v2 encodes the Kubernetes scalar union using its format.
        if schema.get("format") == "int-or-string":
            schema["type"] = ["integer", "string"]
        if "properties" in schema and not schema.get("x-kubernetes-preserve-unknown-fields"):
            schema.setdefault("additionalProperties", False)
        for value in schema.values():
            strict(value)
    elif isinstance(schema, list):
        for value in schema:
            strict(value)


def schemas(kubernetes, traefik):
    definitions = json.loads(kubernetes.read_text())["definitions"]
    strict(definitions)
    result = {}
    for key, definition in definitions.items():
        for gvk in definition.get("x-kubernetes-group-version-kind", []):
            group = gvk["group"] + "/" if gvk["group"] else ""
            result[group + gvk["version"], gvk["kind"]] = {
                "$ref": "#/definitions/" + key, "definitions": definitions,
            }
    for crd in yaml.safe_load_all(traefik.read_text()):
        if not crd or crd.get("kind") != "CustomResourceDefinition":
            continue
        spec = crd["spec"]
        for version in spec["versions"]:
            schema = version["schema"]["openAPIV3Schema"]
            strict(schema)
            result[spec["group"] + "/" + version["name"], spec["names"]["kind"]] = schema
    return result


def verify(path, validators, slot):
    resources = list(yaml.safe_load_all(path.read_text()))
    images = {}
    for obj in resources:
        kind = obj["kind"]
        validators[obj["apiVersion"], kind].validate(obj)
        assert obj["metadata"]["labels"]["astracode.io/environment"] == slot
        if kind in ("Deployment", "Job"):
            pod = obj["spec"]["template"]["spec"]
            for c in pod["containers"]:
                image = c["image"]
                assert re.fullmatch(r".+@sha256:[0-9a-f]{64}", image)
                assert c["name"] not in images
                images[c["name"]] = image
        if kind == "Deployment" and obj["metadata"]["name"] == "judge-worker":
            worker, daemon = pod["containers"]
            assert worker["securityContext"]["allowPrivilegeEscalation"] is False
            assert daemon["securityContext"] == {"privileged": True}
            assert not pod["automountServiceAccountToken"]
            assert pod["hostUsers"] is False
            assert {v["name"]: v["readOnly"] for v in daemon["volumeMounts"]}["testcases"]
            assert not {v["name"]: v["readOnly"] for v in worker["volumeMounts"]}["testcases"]
            assert {e["name"]: e.get("value") for e in daemon["env"]}["ES_GRPC_ADDR"] == "127.0.0.1:5051"
        if kind == "Deployment" and obj["metadata"]["name"] == "kafka":
            settings = {e["name"]: e["value"] for e in pod["containers"][0]["env"]}
            for key in ("OFFSETS_TOPIC_REPLICATION_FACTOR", "TRANSACTION_STATE_LOG_REPLICATION_FACTOR", "TRANSACTION_STATE_LOG_MIN_ISR"):
                assert settings["KAFKA_CFG_" + key] == '1'
        if kind == "Deployment" and obj["metadata"]["name"] in {"alloy", "victorialogs", "prometheus", "grafana"}:
            name = obj["metadata"]["name"]
            assert obj["spec"]["replicas"] == 0 and obj["spec"]["strategy"]["type"] == "Recreate"
            assert not pod["automountServiceAccountToken"]
            assert pod["serviceAccountName"] == name
            assert pod["affinity"]["nodeAffinity"]["requiredDuringSchedulingIgnoredDuringExecution"]["nodeSelectorTerms"] == [
                {"matchExpressions": [{"key": "astracode.io/node-role", "operator": "In", "values": ["app"]}]}]
            container = pod["containers"][0]
            security = container["securityContext"]
            assert security["runAsNonRoot"] and security["readOnlyRootFilesystem"]
            assert not security["allowPrivilegeEscalation"] and security["capabilities"]["drop"] == ["ALL"]
            assert container["resources"]["requests"]["ephemeral-storage"] == "32Mi"
            assert container["resources"]["limits"]["ephemeral-storage"] == "64Mi"
            assert {v["name"]: v for v in pod["volumes"]}["tmp"]["emptyDir"] == {"sizeLimit": "32Mi"}
            assert {v["name"]: v for v in pod["volumes"]}["data"]["persistentVolumeClaim"]["claimName"] == "telemetry-" + name
            if name == "grafana":
                initializer, = pod["initContainers"]
                assert initializer["name"] == "grafana-plugin" and initializer["image"] == container["image"]
            else:
                assert not pod.get("initContainers")
        if kind == "Service":
            assert obj["spec"].get("type", "ClusterIP") == "ClusterIP"
            assert not {5050, 5051, 5052}.intersection(p["port"] for p in obj["spec"]["ports"])
        if kind == "IngressRoute":
            if obj["metadata"]["name"] == "observability-operator":
                host = "grafana.testing.invalid" if slot == "s3" else "grafana.staging.astracode.app"
                assert obj["spec"]["routes"][0]["match"] == (f"Host(`{host}`)" +
                    " && !PathPrefix(`/api/live`) && !HeaderRegexp(`Upgrade`, `.+`)"
                    " && !HeaderRegexp(`Connection`, `(?i)upgrade`)")
                assert obj["spec"]["tls"]["options"]["name"] == "observability-operator-mtls"
                assert obj["spec"]["routes"][0]["services"][0]["name"] == "grafana"
                continue
            expected = "testing" if slot == "s3" else "staging"
            prefix = "smoke." if obj["metadata"]["name"] == "smoke" else ""
            if slot == "s2" and obj["metadata"]["name"] == "tester":
                assert obj["spec"]["routes"][0]["match"] == "Host(`staging.astracode.app`)"
                assert "middlewares" not in obj["spec"]["routes"][0]
                assert "options" not in obj["spec"]["tls"]
            else:
                assert obj["spec"]["routes"][0]["match"] == f"Host(`{prefix}{expected}.invalid`)"
    assert len(images) == (18 if slot=="s2" else 17)
    assert ("notification-service" in images)==(slot=="s2")
    if slot=="s2":
        notification=next(o for o in resources if o["kind"]=="Deployment" and o["metadata"]["name"]=="notification-service")
        assert notification["spec"]["replicas"]==0
        assert not any(o["kind"] in ("Service","Ingress","IngressRoute") and o["metadata"]["name"]=="notification-service" for o in resources)
    volumes = [d for d in resources if d["kind"] == "PersistentVolume" and d["metadata"]["name"].startswith("telemetry-")]
    assert len(volumes) == 4
    for volume in volumes:
        name = volume["metadata"]["name"].removeprefix("telemetry-")
        assert volume["spec"]["local"]["path"] == "/srv/astracode/telemetry/" + name
        assert volume["spec"]["storageClassName"] == "astracode-telemetry-static"
        assert volume["spec"]["persistentVolumeReclaimPolicy"] == "Retain"
        assert volume["spec"]["claimRef"] == {"name": "telemetry-" + name, "namespace": "astracode-app"}
    roles = [d for d in resources if d["kind"] == "Role" and d["metadata"]["name"] == "alloy-pod-logs"]
    assert {r["metadata"]["namespace"] for r in roles} == {"astracode-app", "astracode-judge"}
    for role in roles:
        assert role["rules"] == [{"apiGroups": [""], "resources": ["pods"], "verbs": ["get", "list", "watch"]},
                                 {"apiGroups": [""], "resources": ["pods/log"], "verbs": ["get"]}]
    smtp = []
    for obj in resources:
        if obj["kind"] != "NetworkPolicy":
            continue
        for rule in obj["spec"].get("egress", []):
            if any(p.get("port") == 587 for p in rule.get("ports", [])):
                smtp.append(obj)
                assert obj["metadata"]["namespace"] == "astracode-app"
                assert obj["metadata"]["name"] == "auth-service"
                assert obj["spec"]["podSelector"] == {"matchLabels": {"app.kubernetes.io/name": "auth-service"}}
                if slot == "s2":
                    assert rule == {"to": [{"ipBlock": {"cidr": "192.178.226.108/32"}}],
                                    "ports": [{"protocol": "TCP", "port": 587}]}
                    continue
                assert rule == {
                    "to": [{"ipBlock": {"cidr": "0.0.0.0/0", "except": [
                        "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "127.0.0.0/8"
                    ]}}], "ports": [{"protocol": "TCP", "port": 587}]
                }
    assert len(smtp) == 1, "exactly one Auth-only SMTP rule per slot"
    print(f"{slot}: {len(resources)} resources passed strict schemas, {len(images)} pinned containers")
    return images


if __name__ == "__main__":
    k8s, crds, testing, staging = map(Path, sys.argv[1:])
    validators = {key: Draft4Validator(schema) for key, schema in schemas(k8s, crds).items()}
    testing_images = verify(testing, validators, "s3")
    staging_images = verify(staging, validators, "s2")
    assert testing_images == {name: image for name, image in staging_images.items()
                              if name != "notification-service"}
