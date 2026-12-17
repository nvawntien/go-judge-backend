"""Build exact-source images and the OCI payload on the trusted hosted publisher."""

import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import shutil

import yaml

import quiz
import contest_candidate

from policy import (
    APPLICATIONS,
    ARTIFACT,
    ARTIFACT_V2,
    ARTIFACT_V3,
    ARTIFACT_V4,
    OBSERVABILITY,
    Refused,
    SHA,
    canonical,
    digest,
    envelope,
    evidence,
    reusable_executor,
    verify_record,
    observability_lock,
)
from transport import Registry, verify_archive

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "infra/azure/lifecycle"))
import release_profile as profiles
from configuration import FILES, ALL_FILES, content_digest

DOCKERFILES = {
    "website": ("website", "website/Dockerfile"),
    "auth-service": (".", "services/auth/Dockerfile"),
    "problem-service": (".", "services/problem/Dockerfile"),
    "submission-service": (".", "services/submission/Dockerfile"),
    "judge-worker": (".", "workers/judge/Dockerfile"),
    "go-judge": (".", "build/sandbox/Dockerfile"),
    "migrate": (".", "infra/postgres/managed/Dockerfile"),
    "notification-service": (".", "services/notification/Dockerfile"),
    "grafana": ("build/observability", "build/observability/Dockerfile"),
}


def expanded_source(root):
    # Historical candidates do not acquire monitoring merely because main's
    # publisher now understands it.
    marker = root / "infra/kubernetes/observability/kustomization.yaml"
    base = root / "infra/kubernetes/base/kustomization.yaml"
    return marker.is_file() and "../observability" in yaml.safe_load(base.read_text())["resources"]


def render_bound(root, overlay, slot, sha, *, moderation=False, contest=False, learning=False, premium=False, activity=False, social=False, community=False, reference=False, templates=False, dashboard=False, analytics=False, design=False):
    if not expanded_source(root):
        return output("kustomize", "build", "infra/kubernetes/overlays/" + overlay, cwd=root)
    with tempfile.TemporaryDirectory(prefix="astra-render-") as temporary:
        destination = Path(temporary)
        for relative in ("infra/kubernetes", "infra/kafka"):
            shutil.copytree(root / relative, destination / relative)
        if moderation:
            if (overlay, slot) != ("staging", "s2") or not quiz.selected(root):
                raise Refused("Quiz requires reviewed S2 source")
            shutil.copyfile(root / quiz.BOOTSTRAP, destination / quiz.OVERLAY)
        (destination / "envoy").mkdir()
        for name in ("kustomization.yaml", "envoy.prod.yaml", "edge.lua"):
            shutil.copyfile(root / "envoy" / name, destination / "envoy" / name)
        for service in ("auth-service", "problem-service", "submission-service", "judge-worker"):
            path = destination / "infra/kubernetes/base/config" / service / "config.yaml"
            value = yaml.safe_load(path.read_text())
            value.setdefault("logger", {})["environment"] = slot
            value["metrics"] = {"port": 9400}
            path.write_text(yaml.safe_dump(value, sort_keys=False))
        def bind(item):
            if isinstance(item, dict):
                if item.get("service") == "envoy" and "correlation_id" in item:
                    item.update(environment=slot, version="sha-" + sha)
                for child in item.values():
                    bind(child)
            elif isinstance(item, list):
                for child in item:
                    bind(child)
        # Bind the selected native S2 profile as well as the default profile.
        # Historical source trees do not contain the opt-in file.
        for relative in (
            "envoy/envoy.prod.yaml",
            "infra/kubernetes/overlays/staging/notification-envoy.prod.yaml",
        ):
            path = destination / relative
            if path.is_file():
                value = yaml.safe_load(path.read_text())
                bind(value)
                path.write_text(yaml.safe_dump(value, sort_keys=False, width=110))
        if contest:
            if not moderation:
                raise Refused("Contest requires the approved S2 Quiz profile")
            return contest_candidate.render(root, configured=destination, source=sha, learning=learning, premium=premium, activity=activity, social=social, community=community, reference=reference, templates=templates, dashboard=dashboard, analytics=analytics, design=design).strip()
        return output("kustomize", "build", "infra/kubernetes/overlays/" + overlay, cwd=destination)


def qualified(pin):
    name, sha = pin.split("@")
    if "/" not in name:
        name = "docker.io/library/" + name
    elif "." not in name.split("/")[0] and ":" not in name.split("/")[0]:
        name = "docker.io/" + name
    return name + "@" + sha


def output(*args, cwd=None):
    return subprocess.check_output(args, cwd=cwd, text=True).strip()


def source_tree(root, sha, destination):
    # Docker receives only the reviewed Git tree. Ignored environment files,
    # operator credentials and local fixtures must never enter a build context.
    archive = destination / "source.tar"
    with archive.open("wb") as stream:
        subprocess.run(
            ["git", "archive", "--format=tar", sha], cwd=root, stdout=stream, check=True
        )
    sealed = destination / "source"
    sealed.mkdir()
    with tarfile.open(archive) as tree:
        tree.extractall(sealed, filter="data")
    return sealed


def notification_repair(root, sha, merge, record):
    """PR 258 only. Reuse the approved Contest bundle except Notification."""
    from contest_selection import SOURCE, BUNDLE
    base = "51bd94b8d84aaa71b2d59f76cfc70b79fb734a17"
    if (merge != dict(source=sha, pull_request=258, base="develop")
            or output("git", "rev-parse", sha + "^1", cwd=root) != base
            or record["bundle"] != BUNDLE):
        raise Refused("unexpected Notification repair provenance")
    changed = set(output("git", "diff", "--name-only", base, sha, cwd=root).splitlines())
    if changed != {"scripts/release/build.py", "scripts/release/test_contest_selection.py",
                   "services/notification/cmd/server/main.go",
                   "services/notification/cmd/server/supervisor.go",
                   "services/notification/cmd/server/supervisor_test.go"}:
        raise Refused("unexpected Notification repair scope")
    payload = verify_record(record, SOURCE)
    selected = json.loads((root / "infra/kubernetes/gitops/staging/release.json").read_text())
    if (selected["bundle"] != BUNDLE or selected["source"] != SOURCE
            or selected["images"] != payload["images"] or selected["versions"] != payload["versions"]):
        raise Refused("repair differs from the protected selection")
    return {k: v for k, v in payload["images"].items() if k != "notification-service"}


def build(root, kind, ci, merge, registry, temporary, *, executor_record=None, executor_source=None, executor_digest=None, archive=None):
    sha = output("git", "rev-parse", "HEAD", cwd=root)
    evidence(ci, sha, os.environ["GITHUB_RUN_ID"], os.environ["GITHUB_RUN_ATTEMPT"])
    if output("git", "status", "--porcelain", "--untracked-files=no", cwd=root):
        raise Refused("source tree differs from checked revision")
    if kind == "canonical" and merge["source"] != sha:
        raise Refused("merge differs from source")
    preload = None
    if archive is not None:
        if kind != "rehearsal":
            raise Refused("archive verification is rehearsal-only")
        from policy import REHEARSAL_MINIO
        preload = verify_archive(archive, REHEARSAL_MINIO)
    epoch = output("git", "show", "-s", "--format=%ct", sha, cwd=root)
    timestamp = output("git", "show", "-s", "--format=%cI", sha, cwd=root)
    executor = None
    if executor_record is not None or executor_source is not None or executor_digest is not None:
        if (
            executor_record is None
            or not SHA.fullmatch(executor_source or "")
        ):
            raise Refused("executor reuse requires a reviewed receipt and source")
        previous = subprocess.check_output(
            ["git", "show", executor_source + ":build/sandbox/Dockerfile"], cwd=root
        )
        current = subprocess.check_output(
            ["git", "show", sha + ":build/sandbox/Dockerfile"], cwd=root
        )
        repository = os.environ["GITHUB_REPOSITORY"].lower()
        executor = reusable_executor(
            executor_record, executor_source, previous, current, repository, kind
        )
        if kind == "canonical" and executor.partition("@")[2] != executor_digest:
            raise Refused("canonical executor differs from reviewed platform digest")
        Registry(
            repository + ("/rehearsal" if kind == "rehearsal" else "") + "/release",
            os.environ["GITHUB_ACTOR"], os.environ["GH_TOKEN"],
        ).verify(executor_record, archive=archive)
    retained = {}
    if kind == "canonical" and merge.get("pull_request") == 258:
        from catalog import store, registry as release_registry
        from contest_selection import SOURCE
        record_base = json.loads(store().read(SOURCE + ".json"))
        retained = notification_repair(root, sha, merge, record_base)
        release_registry(kind).verify(record_base)
        if executor and retained["go-judge"] != executor:
            raise Refused("executor differs from the approved Contest bundle")
    root = source_tree(root, sha, temporary)
    moderation = kind == "canonical" and quiz.selected(root)
    expanded = expanded_source(root)
    profile = profiles.version(ci)
    contest = (root / "services/contest/go.mod").is_file()
    if contest != (profile in (4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14)) or (contest and not (expanded and moderation)):
        raise Refused("Contest requires V4, V5, V6, V7, V8, V9, V10, V11, V12, V13 or V14 canonical CI and the reviewed Quiz profile")
    if (root/"services/notification/go.mod").exists() and (profile not in (3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14) or not expanded):
        raise Refused("Notification source requires matching CI and monitoring")
    if profile in (3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14) and not (root/"services/notification/go.mod").exists():
        raise Refused("missing owning Notification source")
    grafana_context = None
    if expanded and not retained:
        lock = observability_lock()
        if canonical(json.loads((root / "tools/observability/components.lock.json").read_text())) != canonical(lock):
            raise Refused("candidate monitoring lock differs from protected publisher")
        import grafana
        plugin_archive = temporary / "plugin.zip"
        subprocess.run(["curl", "--fail", "--silent", "--show-error", "--location",
                        "--proto", "=https", "--proto-redir", "=https", "--connect-timeout", "15",
                        "--max-time", "120", "--output", str(plugin_archive), lock["plugin"]["url"]], check=True)
        grafana_context = temporary / "grafana-context"
        grafana_context.mkdir()
        grafana.prepare(plugin_archive, grafana_context, lock,
                        (root / "build/observability/Dockerfile").read_bytes())
    images = retained.copy()
    plan = contest_candidate.build_plan(root, DOCKERFILES, profile) if contest else {
        name: dict(context=context, dockerfile=dockerfile, extra_args=quiz.website_args(kind, name, moderation))
        for name, (context, dockerfile) in DOCKERFILES.items()
    }
    for name, inputs in plan.items():
        if name in retained:
            continue
        context, dockerfile = inputs["context"], inputs["dockerfile"]
        if name == "notification-service" and profile < 3:
            continue
        if name == "grafana":
            if not expanded:
                continue
            context, dockerfile = str(grafana_context), str(grafana_context / "Dockerfile")
        if name == "go-judge" and executor is not None:
            images[name] = executor
            continue
        path = temporary / (name + ".metadata.json")
        tag = f"ghcr.io/{registry}/{name}:sha-{sha}"
        subprocess.run(
            [
                "docker",
                "buildx",
                "build",
                "--platform",
                "linux/amd64",
                "--push",
                "--provenance=false",
                "--metadata-file",
                str(path),
                "--tag",
                tag,
                "--label",
                "org.opencontainers.image.revision=" + sha,
                "--build-arg",
                "VERSION=sha-" + sha,
                "--build-arg",
                "COMMIT_SHA=" + sha,
                "--build-arg",
                "BUILD_TIME=" + timestamp,
                "--build-arg",
                "SOURCE_DATE_EPOCH=" + epoch,
                *inputs["extra_args"],
                "--file",
                dockerfile,
                context,
            ],
            cwd=root,
            check=True,
        )
        pin = json.loads(path.read_text())["containerimage.digest"]
        reference = tag.split(":sha-")[0] + "@" + pin
        actual = subprocess.check_output(
            ["docker", "buildx", "imagetools", "inspect", "--raw", reference]
        )
        # imagetools prints a trailing newline when writing a raw descriptor.
        if digest(actual) != pin and digest(actual.rstrip(b"\n")) != pin:
            raise Refused("published image descriptor differs")
        images[name] = reference
    package = temporary / "migrations"
    donor = output("docker", "create", images["migrate"])
    try:
        subprocess.run(
            ["docker", "cp", donor + ":/migrations", str(package)], check=True
        )
    finally:
        subprocess.run(["docker", "rm", donor], check=True, stdout=subprocess.DEVNULL)
    record = assemble(root, kind, ci, merge, sha, images, package)
    if retained:
        payload = verify_record(record, sha)
        if any(payload["images"][k] != v for k, v in retained.items()):
            raise Refused("retained image changed")
        payload["retained_images"] = dict(source=SOURCE, bundle=record_base["bundle"], images=retained)
        record = envelope(payload, ARTIFACT_V4)
    if preload is not None:
        payload = json.loads(base64.b64decode(record["payload"], validate=True))
        payload["rehearsal_preload"] = preload
        media_type = json.loads(base64.b64decode(record["manifest"], validate=True))["artifactType"]
        record = envelope(payload, media_type)
    return record


def assemble(root, kind, ci, merge, sha, images, package):
    profile = profiles.version(ci)
    if profile >= 3 and not expanded_source(root):
        raise Refused("monitoring source required")
    with_contest = profile in (4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14)
    if with_contest and (kind != "canonical" or not quiz.selected(root)):
        raise Refused("Contest requires canonical S2 Quiz source")
    inputs = contest_candidate.publication_inputs(package, root, profile) if with_contest else None
    environments = {}
    expanded = expanded_source(root)
    configured = ALL_FILES if expanded else FILES
    controlled = APPLICATIONS | {"envoy", "migrate"} | (OBSERVABILITY if expanded else set())
    for overlay, slot in (("testing", "s3"), ("staging", "s2")):
        moderation = kind == "canonical" and slot == "s2" and quiz.selected(root)
        rendered = render_bound(root, overlay, slot, sha, moderation=moderation, contest=with_contest and slot == "s2", learning=profile in (5, 6, 7, 8, 9, 10, 11, 12, 13, 14) and slot == "s2", premium=profile in (6, 7, 8, 9, 10, 11, 12, 13, 14) and slot == "s2", activity=profile in (7, 8, 9, 10, 11, 12, 13, 14) and slot == "s2", social=profile in (8, 9, 10, 11, 12, 13, 14) and slot == "s2", community=profile in (9, 10, 11, 12, 13, 14) and slot == "s2", reference=profile in (10, 11, 12, 13, 14) and slot == "s2", templates=profile in (11, 12, 13, 14) and slot == "s2", dashboard=profile in (12, 13, 14) and slot == "s2", analytics=profile in (13, 14) and slot == "s2", design=profile == 14 and slot == "s2")
        objects = list(yaml.safe_load_all(rendered))
        configs = {
            o["metadata"]["name"]: o for o in objects if o["kind"] == "ConfigMap"
        }
        workloads, configmaps, files = {}, {}, {}
        for obj in objects:
            if obj["kind"] not in {"Deployment", "Job"}:
                continue
            spec = obj["spec"]["template"]["spec"]
            for c in spec["containers"]:
                name = c["name"]
                if name not in (inputs["builds"] if with_contest else DOCKERFILES):
                    reference = qualified(c["image"])
                    if name in images and images[name] != reference:
                        raise Refused("dependency pins differ between environments")
                    images[name] = reference
                if name not in (profiles.workloads(profile, slot) if profile >= 3 else controlled):
                    continue
                workloads[name] = content_digest({})
                if name in configured:
                    selected = next(
                        v["configMap"]["name"]
                        for v in spec["volumes"]
                        if v["name"] == "config"
                    )
                    configmaps[name] = selected
                    data = configs[selected]["data"]
                    if set(data) != set(configured[name][1]):
                        raise Refused("unexpected public configuration files")
                    files[name] = data
                    workloads[name] = content_digest(
                        {
                            k: hashlib.sha256(v.encode()).hexdigest()
                            for k, v in data.items()
                        }
                    )
        environments[slot] = dict(
            digest=content_digest(workloads),
            workloads=workloads,
            files=files,
            configmaps=configmaps,
            render=digest(rendered.encode()),
        )
    versions = {
        o: int((package / (o + ".version")).read_text())
        for o in profiles.owners(profile)
    }
    migration_files = {
        str(p.relative_to(package)): hashlib.sha256(p.read_bytes()).hexdigest()
        for p in package.glob("*/*.sql")
    }
    source_files = {
        owner + "/" + path.name: hashlib.sha256(path.read_bytes()).hexdigest()
        for owner in versions
        for path in (root / "services" / owner / "migrations").glob("*.sql")
    }
    if with_contest:
        source_files = inputs["migration_files"]
    if migration_files != source_files:
        raise Refused("migration image differs from owning source SQL")
    names = set(migration_files)
    for owner, version in versions.items():
        names.add(owner + ".version")
        names.update(f"{owner}.{i}.catalog" for i in range(version + 1))
    payload = dict(
            **({"contract_version": profile} if profile >= 3 else {}),
            kind=kind,
            source=sha,
            images=images,
            versions=versions,
            ci=ci,
            merge=merge,
            configuration_revision=sha,
            kustomize="v5.7.1",
            environments=environments,
            migration_files=migration_files,
            migration_package={
                n: base64.b64encode((package / n).read_bytes()).decode()
                for n in sorted(names)
            },
        )
    if not with_contest and kind == "canonical" and quiz.selected(root):
        quiz.check_release(root, sha, payload)
    if expanded:
        lock = observability_lock()
        payload["observability"] = {"plugin": lock["plugin"], "grafana_base": lock["components"]["grafana_base"]["image"]}
    if with_contest:
        return envelope(payload, profiles.artifact(profile))
    return envelope(payload, ARTIFACT_V3 if profile==3 else ARTIFACT_V2 if expanded else ARTIFACT)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("source", type=Path)
    parser.add_argument("kind", choices=("canonical", "rehearsal"))
    parser.add_argument("ci", type=Path)
    parser.add_argument("merge", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    registry = os.environ["GITHUB_REPOSITORY"].lower() + (
        "/rehearsal" if args.kind == "rehearsal" else ""
    )
    executor_record = executor_source = executor_digest = None
    if args.kind == "canonical":
        executor_source = os.environ.get("CANONICAL_EXECUTOR_SOURCE") or None
        executor_digest = os.environ.get("CANONICAL_EXECUTOR_DIGEST") or None
        if executor_source or executor_digest:
            from permits import DIGEST
            if not SHA.fullmatch(executor_source or "") or not DIGEST.fullmatch(executor_digest or ""):
                raise Refused("complete reviewed canonical executor binding required")
            from catalog import store
            executor_record = json.loads(store().read(executor_source + ".json"))
    with tempfile.TemporaryDirectory() as temporary:
        record = build(
            args.source,
            args.kind,
            json.loads(args.ci.read_text()),
            json.loads(args.merge.read_text()),
            registry,
            Path(temporary),
            executor_record=executor_record, executor_source=executor_source,
            executor_digest=executor_digest,
        )
        args.output.write_bytes(canonical(record))
