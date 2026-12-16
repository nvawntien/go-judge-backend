"""Read-only operator checks for a pinned staging or production cluster."""
import argparse
import json
from pathlib import Path
import subprocess

from policy import SHA, digest
from production import require, FILES


def client(context, uid):
    def kube(namespace, *resource):
        return json.loads(subprocess.check_output(
            ["kubectl", "--context", context, "--request-timeout=12s", "-n", namespace,
             "get", *resource, "-o", "json"], stderr=subprocess.DEVNULL, timeout=20))
    require(uid and kube("default", "namespace", "kube-system")["metadata"]["uid"] == uid,
            "wrong operator cluster")
    return kube


def destination(kube):
    nodes = kube("default", "nodes")["items"]
    require(len(nodes) == 2, "expected exactly the S1 pair")
    expected = {"app": "10.71.0.4", "judge": "10.71.0.36"}
    for node in nodes:
        role = node["metadata"]["labels"]["astracode.io/node-role"]
        addresses = [r["address"] for r in node["status"]["addresses"] if r["type"] == "InternalIP"]
        require(role in expected and addresses == [expected.pop(role)] and
                any(r["type"] == "Ready" and r["status"] == "True" for r in node["status"]["conditions"]),
                "unexpected S1 placement or node unavailable")
        if role == "judge":
            require(any(t["key"] == "astracode.io/node-role" and t.get("value") == "judge"
                        and t["effect"] == "NoSchedule" for t in node["spec"]["taints"]), "missing Judge taint")
    allowed = {"astracode-production", "astracode-production-notification"}
    require(all(app["metadata"]["name"] in allowed for app in
                kube("argocd", "applications.argoproj.io")["items"]), "unexpected application")


def applications(kube, slot):
    apps = {}
    for suffix, filename in zip(("", "-notification"), FILES):
        name = "astracode-" + slot + suffix
        app = kube("argocd", "application.argoproj.io", name)
        spec, status = app["spec"], app["status"]
        source = spec["source"]
        production = slot == "production"
        require(not app.get("operation") and not spec.get("sources")
                and status["operationState"]["phase"] == "Succeeded"
                and not any(c["type"].endswith("Error") for c in status.get("conditions", []))
                and source["targetRevision"] == ("main" if production else "develop")
                and source["path"] == "infra/kubernetes/gitops/" + slot
                and source["directory"]["include"] == filename
                and source["repoURL"] == "https://github.com/nvawntien/astracode.git"
                and spec["destination"]["server"] == "https://kubernetes.default.svc"
                and (not production or ("automated" not in spec["syncPolicy"]
                     and spec["project"] == "astracode-production")), "unexpected Argo source or operation")
        apps[name] = dict(revision=status["sync"]["revision"], health=status["health"]["status"],
                          sync=status["sync"]["status"])
    return apps


def runtime(kube, release):
    running = {}
    for namespace in ("astracode-app", "astracode-judge"):
        for item in kube(namespace, "pods")["items"]:
            spec, status = item["spec"], item["status"]
            require(not spec.get("ephemeralContainers") and not status.get("ephemeralContainerStatuses"),
                    "unexpected ephemeral container")
            if status.get("phase") == "Succeeded":
                continue
            require(item["status"].get("phase") == "Running" and not item["metadata"].get("deletionTimestamp"),
                    "rollout in progress")
            require(any(c["type"] == "Ready" and c["status"] == "True" for c in status["conditions"]),
                    "pod not ready")
            names = {c["name"] for c in spec["containers"]}
            required = ["verify-retained-storage"] if names & {"alloy", "grafana", "prometheus", "victorialogs"} else []
            if "grafana" in names:
                required.append("grafana-plugin")
            init = spec.get("initContainers", [])
            completed = status.get("initContainerStatuses", [])
            require([c["name"] for c in init] == [c["name"] for c in completed] == required,
                    "unexpected init container inventory")
            for container, result in zip(init, completed):
                key = "grafana" if container["name"] == "grafana-plugin" else "migrate"
                expected = release["images"][key]
                require(container["image"] == expected
                        and result["imageID"].split("@")[-1] == expected.split("@")[1]
                        and result["state"].get("terminated", {}).get("exitCode") == 0,
                        "incorrect or failed init image")
            statuses = {c["name"]:c for c in status["containerStatuses"]}
            for container in item["spec"]["containers"]:
                name = container["name"]
                expected = release["images"][name]
                current = statuses[name]
                require(current["ready"] and container["image"] == expected
                        and current["imageID"].split("@")[-1] == expected.split("@")[1],
                        "incorrect or unready image")
                require(name not in running, "duplicate workload during rollout")
                running[name] = expected
    require(running == {k: v for k, v in release["images"].items()
                        if k not in ("migrate", "kafka-init")}, "incomplete runtime")
    return running


def verify(kube, revision):
    require(SHA.fullmatch(revision), "expected exact main revision")
    destination(kube)
    require(all(v == dict(health="Healthy", sync="Synced", revision=revision)
                for v in applications(kube, "production").values()), "unreconciled production applications")

    def read(name):
        return subprocess.check_output(["git", "show", revision + ":infra/kubernetes/gitops/production/" + name])
    promotion = json.loads(read("promotion.json"))
    require(promotion["desired"] == {f: digest(read(f)) for f in (*FILES, "release.json")},
            "desired snapshot differs from promotion")
    release = json.loads(read("release.json"))
    require(release["source"] == promotion["source"] and release["bundle"] == promotion["bundle"],
            "incorrect receipt")
    runtime(kube, release)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--context", required=True)
    parser.add_argument("--cluster-uid", required=True)
    parser.add_argument("--main")
    args = parser.parse_args()
    kube = client(args.context, args.cluster_uid)
    if args.main:
        verify(kube, args.main)
        print("Production application revisions and running images verified")
    else:
        destination(kube)
        print("S1 destination verified. Application rollout not checked.")
