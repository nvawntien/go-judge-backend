"""Exercise native admission and RBAC against a disposable loopback API server."""

import copy
import json
import os
from pathlib import Path
import subprocess
import sys
import time

import yaml


def kubectl(*args, obj=None, success=True):
    result = subprocess.run(
        ["kubectl", "--kubeconfig", os.environ["FIXTURE_KUBECONFIG"], *args],
        input=json.dumps(obj) if obj is not None else None,
        text=True, capture_output=True,
    )
    if success and result.returncode:
        raise RuntimeError(result.stderr)
    return result


def check(obj, denied=False):
    result = kubectl("create", "--dry-run=server", "--validate=strict", "-f", "-", obj=obj, success=False)
    if denied:
        if not result.returncode or "ValidatingAdmissionPolicy" not in result.stderr:
            raise AssertionError(f"Expected admission denial for {obj['metadata']['name']}: {result.stderr}")
    elif result.returncode:
        raise AssertionError(result.stderr)


def exercise(render):
    docs = list(yaml.safe_load_all(render.read_text()))
    for kind in ("Namespace", "ServiceAccount", "PodTemplate", "ValidatingAdmissionPolicy",
                 "ValidatingAdmissionPolicyBinding", "Role", "RoleBinding"):
        for d in docs:
            if d["kind"] == kind:
                kubectl("create", "-f", "-", obj=d)

    worker = next(d for d in docs if d["kind"] == "Deployment" and d["metadata"]["name"] == "judge-worker")
    # Wait for the admission plugin to observe bindings before testing denials.
    invalid = copy.deepcopy(worker)
    invalid["spec"]["template"]["spec"]["containers"][1]["image"] = "offline.invalid/unauthorized:v1"
    for _ in range(60):
        response = kubectl("create", "--dry-run=server", "-f", "-", obj=invalid, success=False)
        if "ValidatingAdmissionPolicy" in response.stderr:
            break
        time.sleep(0.5)
    else:
        raise AssertionError("Native admission did not start enforcing")
    for d in docs:
        if d["kind"] in {"Deployment", "Job"}:
            check(d)
    for monitoring in (d for d in docs if d["kind"] == "Deployment" and
                       any(c["name"] == "verify-retained-storage" for c in d["spec"]["template"]["spec"].get("initContainers", []))):
        changed = copy.deepcopy(monitoring)
        changed["spec"]["template"]["spec"]["initContainers"][0]["command"] = ["/bin/true"]
        check(changed, denied=True)
        changed = copy.deepcopy(monitoring)
        changed["spec"]["template"]["spec"]["initContainers"].pop(0)
        check(changed, denied=True)
    inactive = copy.deepcopy(worker)
    inactive["kind"] = "ReplicaSet"
    inactive["metadata"]["name"] = "inactive-fixture"
    inactive["metadata"].setdefault("labels", {})["app.kubernetes.io/name"] = "judge-worker"
    inactive["spec"].pop("strategy", None)
    inactive["spec"]["replicas"] = 0
    check(inactive)
    if worker["spec"]["replicas"] == 0:
        inactive["spec"]["replicas"] = 1
        check(inactive, denied=True)
    website = next(d for d in docs if d["kind"] == "Deployment" and d["metadata"]["name"] == "website")
    if not website["spec"]["template"]["spec"].get("volumes"):
        extra = copy.deepcopy(website)
        extra["spec"]["template"]["spec"]["volumes"] = [{"name": "unauthorized", "hostPath": {"path": "/"}}]
        check(extra, denied=True)
    for key, value in (("hostPID", True), ("hostNetwork", True), ("hostIPC", True),
                       ("serviceAccountName", "default"), ("nodeName", "app"), ("hostUsers", True)):
        candidate = copy.deepcopy(worker)
        candidate["spec"]["template"]["spec"][key] = value
        if key in {"hostNetwork", "hostPID", "hostIPC"}:
            candidate["spec"]["template"]["spec"]["hostUsers"] = True
        check(candidate, denied=True)
    for mutate in (
        lambda s: s["containers"][0].update(securityContext={"privileged": True}),
        lambda s: s["containers"][1].update(image="offline.invalid/unapproved:latest"),
        lambda s: s["containers"][1].update(command=["/unauthorized/executorserver"]),
        lambda s: s["containers"][1]["volumeMounts"][2].update(name="config"),
        lambda s: s.update(initContainers=[{"name": "extra", "image": "offline.invalid/init:v1"}]),
        lambda s: s["volumes"].append({"name": "other", "secret": {"secretName": "other"}}),
        lambda s: s["volumes"].append({"name": "runtime", "hostPath": {"path": "/run/containerd"}}),
        lambda s: s["affinity"]["nodeAffinity"]["requiredDuringSchedulingIgnoredDuringExecution"]
            ["nodeSelectorTerms"][0]["matchExpressions"][0].update(values=["app"]),
    ):
        candidate = copy.deepcopy(worker)
        mutate(candidate["spec"]["template"]["spec"])
        check(candidate, denied=True)
    candidate = copy.deepcopy(worker)
    # Closed legacy templates reject activation; on-demand templates still
    # reject overlapping Judge replicas and every unapproved process change.
    candidate["spec"]["replicas"] = 2 if worker["spec"]["replicas"] == 1 else 1
    check(candidate, denied=True)
    # Only the independent activation authority opens the reference template.
    kubectl("-n", "astracode-judge", "annotate", "podtemplate/approved-judge-worker",
            "astracode.io/activation=authorized", "--overwrite")
    pod = {"apiVersion": "v1", "kind": "Pod", **copy.deepcopy(worker["spec"]["template"])}
    pod["metadata"].update(name="fixture", namespace="astracode-judge")
    for _ in range(30):
        try:
            check(pod)
            break
        except AssertionError:
            time.sleep(0.2)
    else:
        check(pod)
    # Native Recreate may stop a previously admitted ReplicaSet after the
    # approved reference moves. Only unchanged scale-down is permitted.
    retiring = copy.deepcopy(inactive)
    retiring["metadata"].update(name="retiring-fixture", ownerReferences=[{
        "apiVersion": "apps/v1", "kind": "Deployment", "name": "judge-worker",
        "uid": "00000000-0000-4000-8000-000000000001", "controller": True,
    }])
    retiring["spec"]["replicas"] = 1
    kubectl("create", "-f", "-", obj=retiring)
    current = json.loads(kubectl("-n", "astracode-judge", "get", "replicaset", "retiring-fixture", "-o", "json").stdout)
    # Change only the reference image, then test the old ReplicaSet retirement.
    template = json.loads(kubectl("-n", "astracode-judge", "get", "podtemplate", "approved-judge-worker", "-o", "json").stdout)
    changed = copy.deepcopy(template)
    changed["template"]["spec"]["containers"][0]["image"] = "offline.invalid/new-reference@sha256:" + "0" * 64
    kubectl("replace", "-f", "-", obj=changed)
    time.sleep(0.3)
    candidate = copy.deepcopy(current)
    candidate["spec"]["replicas"] = 0
    result = kubectl("replace", "--dry-run=server", "-f", "-", obj=candidate, success=False)
    if result.returncode:
        raise AssertionError(result.stderr)
    for mutate in (
        lambda x: x["spec"].update(replicas=2),
        lambda x: x["spec"]["template"]["spec"]["containers"][0].update(image="offline.invalid/unapproved:latest"),
        lambda x: x["metadata"]["ownerReferences"][0].update(name="other"),
    ):
        invalid = copy.deepcopy(candidate)
        mutate(invalid)
        result = kubectl("replace", "--dry-run=server", "-f", "-", obj=invalid, success=False)
        if not result.returncode or "ValidatingAdmissionPolicy" not in result.stderr:
            raise AssertionError("ReplicaSet retirement admitted an unauthorized change: " + result.stderr)
    restored = json.loads(kubectl("-n", "astracode-judge", "get", "podtemplate", "approved-judge-worker", "-o", "json").stdout)
    restored["template"] = template["template"]
    kubectl("replace", "-f", "-", obj=restored)
    notification = next((d for d in docs if d["kind"] == "Deployment" and d["metadata"]["name"] == "notification-service"), None)
    if notification is not None:
        retiring_notification = copy.deepcopy(notification)
        retiring_notification["kind"] = "ReplicaSet"
        retiring_notification["metadata"].setdefault("labels", {})["app.kubernetes.io/name"] = "notification-service"
        retiring_notification["metadata"].update(name="notification-retirement-fixture", ownerReferences=[{
            "apiVersion": "apps/v1", "kind": "Deployment", "name": "notification-service",
            "uid": "00000000-0000-4000-8000-000000000002", "controller": True,
        }])
        retiring_notification["spec"].pop("strategy", None)
        retiring_notification["spec"]["replicas"] = 1
        kubectl("create", "-f", "-", obj=retiring_notification)
        current_notification = json.loads(kubectl("-n", "astracode-app", "get", "replicaset", "notification-retirement-fixture", "-o", "json").stdout)
        approved_notification = json.loads(kubectl("-n", "astracode-app", "get", "podtemplate", "approved-notification-service", "-o", "json").stdout)
        changed_notification = copy.deepcopy(approved_notification)
        changed_notification["template"]["spec"]["containers"][0]["image"] = "offline.invalid/new-reference@sha256:" + "0" * 64
        kubectl("replace", "-f", "-", obj=changed_notification)
        old_pod = {"apiVersion": "v1", "kind": "Pod", **copy.deepcopy(notification["spec"]["template"])}
        old_pod["metadata"].update(name="old-notification-template", namespace="astracode-app")
        for _ in range(60):
            result = kubectl("create", "--dry-run=server", "-f", "-", obj=old_pod, success=False)
            if result.returncode and "ValidatingAdmissionPolicy" in result.stderr:
                break
            time.sleep(0.1)
        else:
            raise AssertionError("New approved Notification image was not enforced")
        current_notification["spec"]["replicas"] = 0
        kubectl("replace", "--dry-run=server", "-f", "-", obj=current_notification)
        for mutate in (
            lambda x: x["spec"].update(replicas=2),
            lambda x: x["spec"]["template"]["spec"]["containers"][0].update(image="offline.invalid/unapproved:latest"),
            lambda x: x["metadata"]["ownerReferences"][0].update(name="other"),
        ):
            invalid = copy.deepcopy(current_notification)
            mutate(invalid)
            result = kubectl("replace", "--dry-run=server", "-f", "-", obj=invalid, success=False)
            if not result.returncode or "ValidatingAdmissionPolicy" not in result.stderr:
                raise AssertionError("Notification retirement admitted an unauthorized change: " + result.stderr)
        restored_notification = json.loads(kubectl("-n", "astracode-app", "get", "podtemplate", "approved-notification-service", "-o", "json").stdout)
        restored_notification["template"] = approved_notification["template"]
        kubectl("replace", "-f", "-", obj=restored_notification)
    pod["spec"]["containers"][0]["securityContext"] = {"privileged": True}
    check(pod, denied=True)
    for ns in ("astracode-app", "astracode-judge"):
        observation = {"apiVersion": "v1", "kind": "ConfigMap",
                       "metadata": {"name": "node-observation", "namespace": ns},
                       "data": {"observation": "fixture"}}
        kubectl("create", "-f", "-", obj=observation)
        readback = kubectl("get", "configmap/node-observation", "-n", ns,
                           "--as", "astra-poller", "-o", "json")
        assert json.loads(readback.stdout)["data"]["observation"] == "fixture"
        denied = kubectl("create", "--dry-run=server", "-f", "-", "--as", "astra-poller",
                         obj=observation, success=False)
        assert denied.returncode and "ValidatingAdmissionPolicy" in denied.stderr, \
            "Existing ConfigMap-create permission must not create node observations"
        result = kubectl("auth", "can-i", "get", "configmaps/node-observation",
                         "-n", ns, "--as", "astra-poller")
        assert result.stdout.strip() == "yes", "Poller cannot read the drain observation"
        # Reapplying the existing namespaced roles must retain the same boundary.
        for d in docs:
            if d["kind"] in {"Role", "RoleBinding"} and d["metadata"]["namespace"] == ns:
                kubectl("apply", "-f", "-", obj=d)
        assert kubectl("auth", "can-i", "get", "configmaps/node-observation", "-n", ns,
                       "--as", "astra-poller").stdout.strip() == "yes"
        for verb, resource in (("patch", "podtemplates"), ("get", "secrets"), ("create", "pods"),
                               ("patch", "networkpolicies"), ("create", "rolebindings"),
                               ("get", "configmaps/node-permits"), ("get", "configmaps/unrelated"),
                               ("list", "configmaps"), ("watch", "configmaps"),
                               ("patch", "configmaps/node-observation"),
                               ("update", "configmaps/node-observation"),
                               ("delete", "configmaps/node-observation")):
            result = kubectl("auth", "can-i", verb, resource, "-n", ns, "--as", "astra-poller", success=False)
            if result.stdout.strip() != "no":
                raise AssertionError(f"Unexpected authorization result for {ns}/{resource}: {result.stdout}")
        assert kubectl("auth", "can-i", "get", "configmaps/node-observation", "-n", ns,
                       "--as", "untrusted", success=False).stdout.strip() == "no"
    assert kubectl("auth", "can-i", "get", "configmaps/node-observation", "-n", "default",
                   "--as", "astra-poller", success=False).stdout.strip() == "no"
    print("Native admission accepted the reviewed templates and rejected unauthorized changes. RBAC checks passed.")


if __name__ == "__main__":
    # Never run against an inferred operator context.
    config = yaml.safe_load(Path(os.environ["FIXTURE_KUBECONFIG"]).read_text())
    if len(config["clusters"]) != 1 or not config["clusters"][0]["cluster"]["server"].startswith("https://127.0.0.1:"):
        sys.exit("Requires a disposable local API server")
    exercise(Path(sys.argv[1]))
