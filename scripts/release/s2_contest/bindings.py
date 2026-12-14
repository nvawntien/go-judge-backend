"""Render a non-delivering preflight with the tested migrate digest. Never sync."""
import copy
import hashlib
from pathlib import Path


def prepare(core, optional, images, one):
    def workload(objects, name):
        return one(objects, "Deployment", name)["spec"]["template"]["spec"]

    def approve(objects, name):
        template = one(objects, "PodTemplate", "approved-" + name)
        template["template"]["spec"] = copy.deepcopy(workload(objects, name))

    auth = workload(core, "auth-service")
    app = auth["containers"][0]
    app["env"] = [e for e in app["env"] if not e["name"].startswith("AUTH_PRIVATE_DIRECTORY_")]
    features, = [e for e in app["env"] if e["name"] == "AUTH_PRIVATE_ENABLE_FEATURES"]
    features["value"] = "email-recipient,review-account"
    secret, = [v["secret"] for v in auth["volumes"] if v.get("secret", {}).get("secretName") == "auth-private-runtime"]
    secret["items"] = [i for i in secret["items"] if i["key"] != "directory-signing-key"]
    approve(core, "auth-service")

    script = Path(__file__).with_name("fixture.py").read_text()
    name = "contest-fixture-" + hashlib.sha256(script.encode()).hexdigest()[:16]
    optional.append(dict(apiVersion="v1", kind="ConfigMap", immutable=True, data={"fixture.py": script},
                         metadata=dict(name=name, namespace="astracode-app",
                                       annotations={"argocd.argoproj.io/sync-wave": "-5"})))
    pod = workload(optional, "notification-service")
    service, = pod["containers"]
    pod["volumes"].extend([
        dict(name="fixture", configMap=dict(name=name)),
        dict(name="clock-ca", secret=dict(secretName="postgres-public-ca", items=[dict(key="ca.crt", path="ca.crt")])),
        *[dict(name=n, emptyDir=dict(medium="Memory", sizeLimit="1Mi")) for n in ("health", "receipts")]])
    service["volumeMounts"].append(dict(name="health", mountPath="/health", readOnly=True))
    config = dict(ADMISSION_CLOCK_FILE="/health/primary.json", SMTP_HOST="127.0.0.1", SMTP_PORT="1025",
                  SMTP_SECURITY="none", SMTP_TIMEOUT="3s", SMTP_FROM="contest@s2.invalid",
                  SMTP_HELPER_PATH="/app/smtp-attempt")
    service["env"].extend(dict(name="NOTIFICATION_" + k, value=v) for k, v in config.items())
    for mode, output in (("sink", "receipts"), ("clock", "health")):
        helper = dict(name="contest-" + mode, image=images["migrate"],
                      command=["python3", "-I", "-B", "/fixture/fixture.py", mode],
                      resources=dict(requests=dict(cpu="25m", memory="32Mi"), limits=dict(cpu="100m", memory="64Mi")),
                      securityContext=dict(copy.deepcopy(service["securityContext"]), runAsUser=65532, runAsNonRoot=True),
                      volumeMounts=[dict(name="fixture", mountPath="/fixture", readOnly=True),
                                    dict(name=output, mountPath="/" + output)])
        if mode == "clock":
            helper["volumeMounts"].append(dict(name="clock-ca", mountPath="/trust", readOnly=True))
            helper["env"] = [dict(name=k, valueFrom=dict(secretKeyRef=dict(name="contest-clock", key=k)))
                             for k in ("CLOCK_PASSWORD", "SYSTEM_ID")]
        pod["containers"].append(helper)
    approve(optional, "notification-service")
