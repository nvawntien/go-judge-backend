"""Shared offline and canonical Contest publication inputs. No cluster access."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile

import yaml

from policy import V4_VERSIONS as VERSIONS, V5_VERSIONS, V6_VERSIONS, V7_VERSIONS, V8_VERSIONS, V9_VERSIONS, V10_VERSIONS, V11_VERSIONS, V12_VERSIONS, V13_VERSIONS, V14_VERSIONS

DESIGN_GATEWAY_SHA256 = "f664e6097be992a5d14fefb5c15abd6f9f441369c255175b4f6d445cf819ac6e"
ANALYTICS_GATEWAY_SHA256 = "50f73a29e2354b7e429ec96191592b345fe20bf9dfaf4f09251f1b90e4aa4bb3"
DASHBOARD_GATEWAY_SHA256 = "625378b1d7cf15e2ac56e6dfaedeb979cce05af5a36705db949e38cbe762941a"
REFERENCE_GATEWAY_SHA256 = "d234f3b913b6be0232806a225d8d6b870ecd53fb253dee4ab993eb6fddbb3c8a"
COMMUNITY_GATEWAY_SHA256 = "c8530950898a33aab6477c722b17fc3ebc63ef8828bb371e200cfa4b07db0bc6"
SOCIAL_GATEWAY_SHA256 = "7694ad4baafbf37abf7b9c6995c24daede9ce890e9d6534349ab96f2ad6811c6"
LEARNING_GATEWAY_SHA256 = "f20a0f940eccb5d53efea3efef6dd09d3b768e4fad11d3da8f2c06d50767bc35"

ROOT = Path(__file__).resolve().parents[2]
# Generated with Contest, notifications, membership and Quiz moderation.
GATEWAY_SHA256 = "2cfc0825412bea4e47d6d26d3f2ce7cf6b37b9c8e57d3f44295ab41a1010158d"


def publication_inputs(package, root=ROOT, profile=4):
    """Offline inputs only. No OCI receipt, registry write or environment selection."""
    sys.path.insert(0, str(ROOT / "infra/postgres/managed"))
    import coordinator
    import build
    import release_profile as profiles

    versions = {4: VERSIONS, 5: V5_VERSIONS, 6: V6_VERSIONS, 7: V7_VERSIONS, 8: V8_VERSIONS, 9: V9_VERSIONS, 10: V10_VERSIONS, 11: V11_VERSIONS, 12: V12_VERSIONS, 13: V13_VERSIONS, 14: V14_VERSIONS}[profile]
    if tuple(versions) != profiles.owners(profile) or (package / "release.version").read_text() != f"{profile}\n":
        raise ValueError("expected the selected migration inventory")
    files = {}
    expected = {"release.version", "sha256sums"}
    for owner, version in versions.items():
        directory = root / "services" / owner / "migrations"
        sql = list(directory.glob("*.sql"))
        if profile in (5, 6, 7, 8, 9, 10, 11, 12, 13, 14) and owner in ("learning","submission","problem"):
            sql.extend((directory.parent / "migrations-learning").glob("*.sql"))
        if profile in (7, 8, 9, 10, 11, 12, 13, 14) and owner in ("problem", "learning"):
            sql.extend((directory.parent / "migrations-gamification").glob("*.sql"))
        if profile in (6, 7, 8, 9, 10, 11, 12, 13, 14) and owner in ("problem", "submission"):
            sql.extend((directory.parent / "migrations-premium").glob("*.sql"))
        if profile in (8, 9, 10, 11, 12, 13, 14) and owner in ("auth", "notification", "contest"):
            extension = "migrations-focus" if owner == "contest" else "migrations-social"
            sql.extend((directory.parent / extension).glob("*.sql"))
        if profile == 14 and owner in ("notification", "learning"):
            sql.extend((directory.parent / "migrations-design").glob("*.sql"))
            if owner == "notification":
                sql.append(directory.parent / "migrations-premium-mail/00010_premium_mail.sql")
        if profile in (13, 14) and owner == "auth":
            sql.extend((directory.parent / "migrations-signup").glob("*.sql"))
        if profile in (12, 13, 14) and owner in ("auth", "notification"):
            sql.extend((directory.parent / "migrations-notices").glob("*.sql"))
        if profile in (11, 12, 13, 14) and owner == "problem":
            sql.extend((directory.parent / "migrations-template").glob("*.sql"))
        if profile in (10, 11, 12, 13, 14) and owner == "problem":
            sql.extend((directory.parent / "migrations-reference").glob("*.sql"))
        if profile in (9, 10, 11, 12, 13, 14) and owner == "notification":
            sql.extend((directory.parent / "migrations-community").glob("*.sql"))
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
    if profile in (5, 6, 7, 8, 9, 10, 11, 12, 13, 14):
        dockerfiles["learning-service"] = (".", "services/learning/Dockerfile")
    if profile in (9, 10, 11, 12, 13, 14):
        dockerfiles["discussion-service"] = (".", "services/discussion/Dockerfile")
    if profile in (13, 14):
        dockerfiles["analytics-service"] = (".", "services/analytics/Dockerfile")
    if set(dockerfiles) != profiles.applications(profile) | {"migrate", "grafana"}:
        raise ValueError("publisher build inventory differs")
    images = {}
    for name, (context, dockerfile) in dockerfiles.items():
        path = root / dockerfile
        if not path.is_file() or path.is_symlink() or "contestdemo" in path.read_text():
            raise ValueError("unexpected build source for " + name)
        args = quiz.website_args("canonical", name, True)
        if profile in (8, 9, 10, 11, 12, 13, 14) and name == "website":
            args += ["--build-arg", "NEXT_PUBLIC_FOLLOW_ENABLED=true"]
        if profile in (13, 14) and name == "website":
            args += ["--build-arg", "NEXT_PUBLIC_ACTIVITY_REPORT=true"]
        if profile in (12, 13, 14) and name == "website":
            args += ["--build-arg", "NEXT_PUBLIC_ADMIN_DASHBOARD=true"]
        if profile in (11, 12, 13, 14) and name == "website":
            args += ["--build-arg", "NEXT_PUBLIC_CPP_TEMPLATE=true"]
        if profile in (10, 11, 12, 13, 14) and name == "website":
            args += ["--build-arg", "NEXT_PUBLIC_CODING_REFERENCE=true"]
        if name == "migrate":
            args = ["--build-arg", f"RELEASE_PROFILE={profile}"]
        if name == "contest-service":
            args = ["--build-arg", "CONTEST_BUILD_TAGS="]
        images[name] = dict(context=context, dockerfile=dockerfile, extra_args=args)
    return images


def render(root=ROOT, *, configured=None, source=None, learning=False, premium=False, activity=False, social=False, community=False, reference=False, templates=False, dashboard=False, analytics=False, design=False):
    if design and not analytics:
        raise ValueError("Design requires Analytics readers")
    if analytics and not dashboard:
        raise ValueError("Analytics requires dashboard")
    if dashboard and not templates:
        raise ValueError("Dashboard requires template profile")
    if templates and not reference:
        raise ValueError("Templates require reference profile")
    if reference and not community:
        raise ValueError("Reference execution requires Community")
    parent = (configured or root) / "infra/kubernetes"
    with tempfile.TemporaryDirectory(dir=parent, prefix=".contest-render-") as tmp:
        candidate = Path(tmp)
        subprocess.run([sys.executable, str(root / "envoy/generate.py"), "--contest",
                        "--notifications", "--membership", "--quiz-moderation",
                        *(["--social", "--contest-focus", "--rankings"] if social else []),
                        *(["--system-design"] if design else []),
                        *(["--analytics"] if analytics else []),
                        *(["--dashboard"] if dashboard else []),
                        *(["--coding-reference"] if reference else []),
                        *(["--discussion"] if community else []),
                        *(["--learning"] if learning else []), "--output-dir", tmp], check=True)
        if source:
            path = candidate / "envoy.prod.yaml"
            if hashlib.sha256(path.read_bytes()).hexdigest() != (DESIGN_GATEWAY_SHA256 if design else ANALYTICS_GATEWAY_SHA256 if analytics else DASHBOARD_GATEWAY_SHA256 if dashboard else REFERENCE_GATEWAY_SHA256 if reference else COMMUNITY_GATEWAY_SHA256 if community else SOCIAL_GATEWAY_SHA256 if social else LEARNING_GATEWAY_SHA256 if learning else GATEWAY_SHA256):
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
        if premium:
            if not learning:
                raise ValueError("Premium requires Learning")
            manifest.write_text(manifest.read_text().replace("configMapGenerator:", "- ../components/premium-practice\nconfigMapGenerator:"))
        if activity:
            if not premium:
                raise ValueError("Activity requires Premium")
            manifest.write_text(manifest.read_text().replace("configMapGenerator:", "- ../components/learning-activity\nconfigMapGenerator:"))
        if social:
            if not activity:
                raise ValueError("Social requires Activity")
            manifest.write_text(manifest.read_text().replace("configMapGenerator:", "- ../components/social\nconfigMapGenerator:"))
        if community:
            if not social:
                raise ValueError("Community requires Social")
            manifest.write_text(manifest.read_text().replace("configMapGenerator:", "- ../components/community\nconfigMapGenerator:"))
        if analytics:
            manifest.write_text(manifest.read_text().replace("configMapGenerator:", "- ../components/analytics\nconfigMapGenerator:"))
        if dashboard:
            manifest.write_text(manifest.read_text().replace("configMapGenerator:", "- ../components/premium-notices\nconfigMapGenerator:"))
        if templates:
            manifest.write_text(manifest.read_text().replace("configMapGenerator:", "- ../components/cpp-template\nconfigMapGenerator:"))
        if reference:
            manifest.write_text(manifest.read_text().replace("configMapGenerator:", "- ../components/coding-reference\nconfigMapGenerator:"))
        if design:
            manifest.write_text(manifest.read_text().replace("configMapGenerator:", "- ../components/system-design\nconfigMapGenerator:"))
        output = subprocess.check_output(["kustomize", "build", tmp], text=True)
        docs = {(o["kind"], o["metadata"]["name"]): o for o in yaml.safe_load_all(output)}
        for name in ("auth-service", "problem-service", "submission-service", "judge-worker",
                     "kafka-init", "notification-service", "contest-service", *(["learning-service", "envoy"] if learning else []), *(["analytics-service"] if analytics else []), *(["discussion-service"] if community else [])):
            kind = "Job" if name == "kafka-init" else "Deployment"
            spec = docs[kind, name]["spec"]["template"]["spec"]
            if name == "auth-service":
                flags = [e.get("value") for e in spec["containers"][0]["env"] if e["name"] == "AUTH_SIGNUP_EVENTS"]
                if flags != (["true"] if analytics else []):
                    raise ValueError("unexpected signup event configuration")
                flags = [e.get("value") for e in spec["containers"][0]["env"] if e["name"] == "AUTH_PREMIUM_NOTICES"]
                if flags != (["true"] if dashboard else []):
                    raise ValueError("unexpected Auth notices configuration")
            if name in ("problem-service", "submission-service"):
                flags = [e.get("value") for e in spec["containers"][0]["env"]
                         if e["name"] == "PREMIUM_PRACTICE_ENABLED"]
                if flags != (["true"] if premium else []):
                    raise ValueError("unexpected Premium storage selection")
            if learning and name in ("problem-service", "submission-service", "learning-service"):
                key = {"problem-service": "QUIZ_DIFFICULTY_ENABLED",
                       "submission-service": "LEARNING_CONTEST_ACTIVITY_ENABLED",
                       "learning-service": "LEARNING_SCHEMA_VERSION"}[name]
                flags = [e.get("value") for e in spec["containers"][0]["env"] if e["name"] == key]
                expected = ["4" if design else "3" if activity else "2"] if name == "learning-service" else (["true"] if activity else [])
                if flags != expected:
                    raise ValueError("unexpected activity profile")
            if name in ("judge-worker", "problem-service"):
                worker = spec["containers"][0]
                if name == "problem-service":
                    flags = [e.get("value") for e in worker["env"] if e["name"] == "CPP_TEMPLATE_ENABLED"]
                    if flags != (["true"] if templates else []):
                        raise ValueError("unexpected template profile")
                required = {"CODING_REFERENCE_ENABLED": "true"}
                if name == "judge-worker":
                    required.update(REFERENCE_PROBLEM_ADDRESS="problem-service.astracode-app.svc:9100",
                                    REFERENCE_JUDGE_TLS_DIR="/run/astra/reference")
                    mounts = [(c["name"], m["mountPath"], m.get("readOnly"))
                              for c in spec["containers"] + spec.get("initContainers", [])
                              for m in c.get("volumeMounts", []) if m["name"] == "reference-tls"]
                    identities = [v["name"] for v in spec["volumes"]
                                  if v.get("secret", {}).get("secretName") == "judge-reference-tls"]
                    if (mounts != ([(name, "/run/astra/reference", True)] if reference else [])
                            or identities != (["reference-tls"] if reference else [])):
                        raise ValueError("unexpected Judge reference credential binding")
                else:
                    required["REFERENCE_JUDGE_URI"] = "spiffe://astracode/s2/judge"
                for key, value in required.items():
                    if [e.get("value") for e in worker["env"] if e["name"] == key] != ([value] if reference else []):
                        raise ValueError("unexpected reference configuration for " + name)
            if social and name in ("auth-service", "notification-service", "contest-service", "learning-service"):
                env = spec["containers"][0]["env"]
                required = {
                    "auth-service": {"AUTH_RANKING_LEARNING_URI": "spiffe://astracode/s2/learning",
                                     "AUTH_FOLLOW_ENABLED": "true", "KAFKA_TLS_ENABLED": "true",
                                     "KAFKA_BROKERS": "kafka.astracode-app.svc:9092",
                                     "KAFKA_TLS_SERVER_NAME": "kafka.astracode-app.svc"},
                    "notification-service": {"NOTIFICATION_ENABLE_FOLLOW": "true", "NOTIFICATION_SCHEMA_VERSION": "11" if design else "9" if dashboard else "8" if community else "7",
                                             "NOTIFICATION_ENABLE_MODERATION": "true", "KAFKA_TLS_ENABLED": "true",
                                             "NOTIFICATION_ENABLE_FEATURES": "inbox,realtime"},
                    "contest-service": {"CONTEST_F22_POLICY": "contest-tab-switch-v1", "CONTEST_GLOBAL_RANKING": "true"},
                    "learning-service": {"LEARNING_RANKING_AUTH_ADDRESS": "auth-service.astracode-app.svc:9098"},
                }[name]
                for key, value in required.items():
                    if [e.get("value") for e in env if e["name"] == key] != [value]:
                        raise ValueError("unexpected Social configuration for " + name)
            if spec != docs["PodTemplate", "approved-" + name]["template"]["spec"]:
                raise ValueError("admission template differs for " + name)
        if analytics:
            deployment = docs["Deployment", "analytics-service"]["spec"]
            pod = deployment["template"]["spec"]
            container, = pod["containers"]
            if deployment["replicas"] != 0 or pod["serviceAccountName"] != "analytics-service":
                raise ValueError("Analytics requires closed deployment and its own identity")
            if container["resources"] != {"requests": {"cpu": "50m", "memory": "64Mi"},
                                          "limits": {"cpu": "1", "memory": "512Mi"}}:
                raise ValueError("unexpected Analytics resources")
            for key, value in {"ANALYTICS_GATEWAY_URI": "spiffe://astracode/s2/analytics-gateway",
                               "KAFKA_TLS_ENABLED": "true",
                               "KAFKA_BROKERS": "kafka.astracode-app.svc:9092"}.items():
                if [v.get("value") for v in container["env"] if v["name"] == key] != [value]:
                    raise ValueError("unexpected Analytics configuration")
        if community:
            discussion = docs["Deployment", "discussion-service"]["spec"]
            if discussion["replicas"] != 0:
                raise ValueError("Discussion publication cannot activate a workload")
            for service, fields in {
                "discussion-service": {"DISCUSSION_GATEWAY_URI": "spiffe://astracode/s2/discussion-gateway",
                                       "KAFKA_TLS_ENABLED": "true", "DISCUSSION_AUTH_ADDRESS": "auth-service.astracode-app.svc:9098"},
                "auth-service": {"AUTH_DISCUSSION_URI": "spiffe://astracode/s2/discussion"},
                "notification-service": {"NOTIFICATION_ENABLE_DISCUSSION": "true", "NOTIFICATION_AUDIENCE_ADDRESS": "auth-service.astracode-app.svc:9098"},
            }.items():
                env = docs["Deployment",service]["spec"]["template"]["spec"]["containers"][0]["env"]
                for key, value in fields.items():
                    if [v.get("value") for v in env if v["name"] == key] != [value]:
                        raise ValueError("unexpected Community configuration for " + service)
        auth_bindings = [n for (k, n), obj in docs.items() if k == "Deployment"
                         for volume in obj["spec"]["template"]["spec"].get("volumes", [])
                         if volume.get("secret", {}).get("secretName") == "kafka-auth-tls"]
        if auth_bindings != (["auth-service"] if social else []):
            raise ValueError("unexpected Auth Kafka identity binding")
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
