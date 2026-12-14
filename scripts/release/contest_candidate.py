"""Shared offline and canonical Contest publication inputs. No cluster access."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile

import yaml

from policy import V4_VERSIONS as VERSIONS, V5_VERSIONS

LEARNING_GATEWAY_SHA256 = "7d08b8c1bd94020eb2e2e3f6d6d8dbd8d51cb38b4d665aeac4cdb1628c164936"

ROOT = Path(__file__).resolve().parents[2]
# Generated with Contest, notifications, membership and Quiz moderation.
GATEWAY_SHA256 = "21c9a4d1f84edda2465005fe257ef45042145eb4fc5df864f204d3ff5dd375a6"


def publication_inputs(package, root=ROOT, profile=4):
    """Offline inputs only. No OCI receipt, registry write or environment selection."""
    sys.path.insert(0, str(ROOT / "infra/postgres/managed"))
    import coordinator
    import build
    import release_profile as profiles

    versions = V5_VERSIONS if profile == 5 else VERSIONS
    if tuple(versions) != profiles.owners(profile) or (package / "release.version").read_text() != f"{profile}\n":
        raise ValueError("expected the selected migration inventory")
    files = {}
    expected = {"release.version", "sha256sums"}
    for owner, version in versions.items():
        directory = root / "services" / owner / "migrations"
        sql = list(directory.glob("*.sql"))
        if profile == 5 and owner in ("learning","submission","problem"):
            sql.extend((directory.parent / "migrations-learning").glob("*.sql"))
        if owner == "notification":
            sql.append(directory / "admission/00006_inapp_admission.sql")
        if len(sql) != version or (package / (owner + ".version")).read_text() != f"{version}\n":
            raise ValueError("unexpected target for " + owner)
        expected.update([owner, owner + ".version"])
        expected.update(f"{owner}.{n}.catalog" for n in range(version + 1))
        for path in sql:
            if path.is_symlink() or not path.is_file():
                raise ValueError("invalid owning migration")
            files[owner + "/" + path.name] = hashlib.sha256(path.read_bytes()).hexdigest()
    entries = list(package.rglob("*"))
    if (package.is_symlink() or any(p.is_symlink() for p in entries)
            or {str(p.relative_to(package)) for p in entries} != expected | files.keys()):
        raise ValueError("unexpected migration package entries")
    sums = "".join(f"{files[name]}  {name}\n" for name in sorted(files))
    if (package / "sha256sums").read_text() != sums:
        raise ValueError("migration checksum manifest differs from source")
    catalogs = coordinator.inspect_package(package, files, profile)

    return dict(builds=build_plan(root, build.DOCKERFILES, profile), migration_files=files,
                versions=versions, catalogs=catalogs)


def build_plan(root, defaults, profile=4):
    import quiz
    import release_profile as profiles

    dockerfiles = dict(defaults)
    dockerfiles["contest-service"] = (".", "services/contest/Dockerfile")
    if profile == 5:
        dockerfiles["learning-service"] = (".", "services/learning/Dockerfile")
    if set(dockerfiles) != profiles.applications(profile) | {"migrate", "grafana"}:
        raise ValueError("publisher build inventory differs")
    images = {}
    for name, (context, dockerfile) in dockerfiles.items():
        path = root / dockerfile
        if not path.is_file() or path.is_symlink() or "contestdemo" in path.read_text():
            raise ValueError("unexpected build source for " + name)
        args = quiz.website_args("canonical", name, True)
        if name == "migrate":
            args = ["--build-arg", f"RELEASE_PROFILE={profile}"]
        if name == "contest-service":
            args = ["--build-arg", "CONTEST_BUILD_TAGS="]
        images[name] = dict(context=context, dockerfile=dockerfile, extra_args=args)
    return images


def render(root=ROOT, *, configured=None, source=None, learning=False):
    parent = (configured or root) / "infra/kubernetes"
    with tempfile.TemporaryDirectory(dir=parent, prefix=".contest-render-") as tmp:
        candidate = Path(tmp)
        subprocess.run([sys.executable, str(root / "envoy/generate.py"), "--contest",
                        "--notifications", "--membership", "--quiz-moderation",
                        *(["--learning"] if learning else []), "--output-dir", tmp], check=True)
        if source:
            path = candidate / "envoy.prod.yaml"
            if hashlib.sha256(path.read_bytes()).hexdigest() != (LEARNING_GATEWAY_SHA256 if learning else GATEWAY_SHA256):
                raise ValueError("unreviewed Contest gateway")
            gateway = path.read_text().replace("environment: unknown", "environment: s2")
            path.write_text(gateway.replace("version: unknown", "version: sha-" + source))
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
        if learning:
            manifest = candidate / "kustomization.yaml"
            manifest.write_text(manifest.read_text().replace("configMapGenerator:", "- ../components/learning\nconfigMapGenerator:"))
        output = subprocess.check_output(["kustomize", "build", tmp], text=True)
        docs = {(o["kind"], o["metadata"]["name"]): o for o in yaml.safe_load_all(output)}
        for name in ("auth-service", "problem-service", "submission-service", "judge-worker",
                     "kafka-init", "notification-service", "contest-service", *(["learning-service", "envoy"] if learning else [])):
            kind = "Job" if name == "kafka-init" else "Deployment"
            spec = docs[kind, name]["spec"]["template"]["spec"]
            if spec != docs["PodTemplate", "approved-" + name]["template"]["spec"]:
                raise ValueError("admission template differs for " + name)
        if learning and docs["Deployment", "learning-service"]["spec"]["replicas"] != 0:
            raise ValueError("Learning publication cannot activate a workload")
        deployment = docs["Deployment", "contest-service"]["spec"]
        env = {i["name"]: i.get("value") for i in deployment["template"]["spec"]["containers"][0]["env"]}
        if (deployment["replicas"] or env["KAFKA_TLS_ENABLED"] != "true"
                or env["CONTEST_REMINDER_FACTS"] != "false" or any(k.startswith("CONTEST_LOCAL_") for k in env)):
            raise ValueError("invalid offline candidate")
        gateways = [o for (k, n), o in docs.items() if k == "ConfigMap" and n.startswith("envoy-config")]
        if len(gateways) != 1 or gateways[0]["data"]["envoy.yaml"] != (candidate / "envoy.prod.yaml").read_text():
            raise ValueError("Contest gateway configuration mismatch")
        if gateways[0]["data"].get("edge.lua") != (root / "envoy/edge.lua").read_text():
            raise ValueError("Contest edge filter mismatch")
        return output


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--package", type=Path, help="check extracted v4 /migrations and print offline publisher inputs")
    args = parser.parse_args()
    output = render()
    if args.package:
        print(json.dumps(publication_inputs(args.package), sort_keys=True))
    else:
        sys.stdout.write(output)
