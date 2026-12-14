"""Render and validate the unselected Contest overlay offline. No cluster access."""
from pathlib import Path
import subprocess
import sys
import tempfile

import yaml

ROOT = Path(__file__).resolve().parents[2]


def render():
    parent = ROOT / "infra/kubernetes"
    with tempfile.TemporaryDirectory(dir=parent, prefix=".contest-render-") as tmp:
        candidate = Path(tmp)
        subprocess.run([sys.executable, str(ROOT / "envoy/generate.py"), "--contest",
                        "--notifications", "--membership", "--quiz-moderation",
                        "--output-dir", tmp], check=True)
        (candidate / "kustomization.yaml").write_text("""apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
- ../overlays/staging
components:
- ../components/on-demand
- ../components/notification-moderation
- ../components/contest
configMapGenerator:
- name: envoy-config
  namespace: astracode-app
  behavior: merge
  files:
  - envoy.yaml=envoy.prod.yaml
""")
        output = subprocess.check_output(["kustomize", "build", tmp], text=True)
        docs = {(o["kind"], o["metadata"]["name"]): o for o in yaml.safe_load_all(output)}
        for name in ("auth-service", "problem-service", "submission-service", "judge-worker",
                     "kafka-init", "notification-service", "contest-service"):
            kind = "Job" if name == "kafka-init" else "Deployment"
            spec = docs[kind, name]["spec"]["template"]["spec"]
            if spec != docs["PodTemplate", "approved-" + name]["template"]["spec"]:
                raise ValueError("admission template differs for " + name)
        deployment = docs["Deployment", "contest-service"]["spec"]
        env = {i["name"]: i.get("value") for i in deployment["template"]["spec"]["containers"][0]["env"]}
        if (deployment["replicas"] or env["KAFKA_TLS_ENABLED"] != "true"
                or env["CONTEST_REMINDER_FACTS"] != "false" or any(k.startswith("CONTEST_LOCAL_") for k in env)):
            raise ValueError("invalid offline candidate")
        gateways = [o for (k, n), o in docs.items() if k == "ConfigMap" and n.startswith("envoy-config")]
        if len(gateways) != 1 or gateways[0]["data"]["envoy.yaml"] != (candidate / "envoy.prod.yaml").read_text():
            raise ValueError("Contest gateway configuration mismatch")
        return output


if __name__ == "__main__":
    sys.stdout.write(render())
