"""Render and validate the unselected Contest overlay offline. No cluster access."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile

import yaml

ROOT = Path(__file__).resolve().parents[2]


VERSIONS = {"auth": 4, "problem": 9, "submission": 2, "notification": 6, "contest": 2}


def publication_inputs(package):
    """Offline inputs only. No OCI receipt, registry write or environment selection."""
    sys.path.insert(0, str(ROOT / "infra/postgres/managed"))
    import coordinator
    import build
    import release_profile as profiles

    if tuple(VERSIONS) != profiles.owners(4) or (package / "release.version").read_text() != "4\n":
        raise ValueError("expected the v4 migration inventory")
    files = {}
    expected = {"release.version", "sha256sums"}
    for owner, version in VERSIONS.items():
        directory = ROOT / "services" / owner / "migrations"
        sql = list(directory.glob("*.sql"))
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
    catalogs = coordinator.inspect_package(package, files, 4)

    dockerfiles = dict(build.DOCKERFILES)
    dockerfiles["contest-service"] = (".", "services/contest/Dockerfile")
    if set(dockerfiles) != profiles.applications(4) | {"migrate", "grafana"}:
        raise ValueError("publisher build inventory differs")
    images = {}
    for name, (context, dockerfile) in dockerfiles.items():
        path = ROOT / dockerfile
        if not path.is_file() or path.is_symlink() or "contestdemo" in path.read_text():
            raise ValueError("unexpected build source for " + name)
        args = build.quiz.website_args("canonical", name, True)
        if name == "migrate":
            args = ["--build-arg", "RELEASE_PROFILE=4"]
        if name == "contest-service":
            args = ["--build-arg", "CONTEST_BUILD_TAGS="]
        images[name] = dict(context=context, dockerfile=dockerfile, extra_args=args)
    return dict(builds=images, migration_files=files, versions=VERSIONS, catalogs=catalogs)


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
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--package", type=Path, help="check extracted v4 /migrations and print offline publisher inputs")
    args = parser.parse_args()
    output = render()
    if args.package:
        print(json.dumps(publication_inputs(args.package), sort_keys=True))
    else:
        sys.stdout.write(output)
