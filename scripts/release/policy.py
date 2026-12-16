"""Pure release checks shared by the publisher, reconciler and eligibility reader."""

import base64
import hashlib
import json
from pathlib import Path
import re
import sys

_profile_path=Path(__file__).resolve().parents[2]/"infra/azure/lifecycle"
if _profile_path.is_dir():sys.path.insert(0,str(_profile_path))
import release_profile as profiles

SHA = re.compile(r"[a-f0-9]{40}")
DIGEST = re.compile(r"sha256:[a-f0-9]{64}")
ARTIFACT = "application/vnd.astracode.release.v1+json"
ARTIFACT_V2 = "application/vnd.astracode.release.v2+json"
ARTIFACT_V3 = "application/vnd.astracode.release.v3+json"
ARTIFACT_V4 = "application/vnd.astracode.release.v4+json"
ARTIFACT_V5 = profiles.artifact(5)
ARTIFACT_V6 = profiles.artifact(6)
ARTIFACT_V7 = profiles.artifact(7)
ARTIFACT_V8 = profiles.artifact(8)
ARTIFACT_V9 = profiles.artifact(9)
ARTIFACT_V10 = profiles.artifact(10)
ARTIFACT_V13 = profiles.artifact(13)
ARTIFACT_V14 = profiles.artifact(14)
ARTIFACT_V12 = profiles.artifact(12)
ARTIFACT_V11 = profiles.artifact(11)
V4_VERSIONS = {"auth": 4, "problem": 9, "submission": 2, "notification": 6, "contest": 2}
V5_VERSIONS = dict(V4_VERSIONS,problem=10,submission=3,learning=2)
V6_VERSIONS = dict(V5_VERSIONS, problem=12, submission=4)
V7_VERSIONS = dict(V6_VERSIONS, problem=13, learning=3)
V8_VERSIONS = dict(V7_VERSIONS, auth=5, notification=7, contest=3)
V9_VERSIONS = dict(V8_VERSIONS, notification=8, discussion=1)
V10_VERSIONS = dict(V9_VERSIONS, problem=14)
V11_VERSIONS = dict(V10_VERSIONS, problem=15)
V12_VERSIONS = dict(V11_VERSIONS, auth=7, notification=9)
V13_VERSIONS = dict(V12_VERSIONS, auth=8, analytics=1)
V14_VERSIONS = dict(V13_VERSIONS, learning=4, notification=11)
OBSERVABILITY = {"alloy", "victorialogs", "prometheus", "grafana"}
OBSERVABILITY_FILES = {
    "alloy": {"config.alloy"},
    "victorialogs": {"VL_storageDataPath", "VL_retentionPeriod", "VL_retention_maxDiskSpaceUsageBytes",
                     "VL_storage_minFreeDiskSpaceBytes", "VL_memory_allowedBytes"},
    "prometheus": {"prometheus.yml"},
    "grafana": {"grafana.ini", "datasources.yaml", "dashboards.yaml", "system-overview.json", "judging-overview.json"},
}
REHEARSAL_MINIO = "docker.io/minio/minio@sha256:14cea493d9a34af32f524e538b8346cf79f3321eff8e708c1e2960462bd8936e"
APPLICATIONS = {
    "website",
    "auth-service",
    "problem-service",
    "submission-service",
    "judge-worker",
    "go-judge",
}
WORKLOADS = APPLICATIONS | {
    "envoy",
    "postgres",
    "redis",
    "kafka",
    "kafka-init",
    "minio",
    "migrate",
}
OWNERS = {"auth", "problem", "submission"}
CHECKS = {
    "go",
    "postgres-integration",
    "frontend",
    "edge",
    "compose",
    "deployment-scripts",
    "judge-benchmark",
    "images",
    "openspec",
}


class Refused(ValueError):
    pass


def release_sets(media_type):
    """Keep the exported historical sets unchanged for v1 callers and receipts."""
    if media_type == ARTIFACT:
        return WORKLOADS, APPLICATIONS | {"envoy", "migrate"}
    if media_type == ARTIFACT_V2:
        return WORKLOADS | OBSERVABILITY, APPLICATIONS | {"envoy", "migrate"} | OBSERVABILITY
    if media_type == ARTIFACT_V3:
        return WORKLOADS | OBSERVABILITY | {"notification-service"}, APPLICATIONS | {"envoy", "migrate"} | OBSERVABILITY | {"notification-service"}
    if media_type == ARTIFACT_V14:
        return profiles.images(14), profiles.workloads(14, "s2")
    if media_type == ARTIFACT_V13:
        return profiles.images(13), profiles.workloads(13, "s2")
    if media_type == ARTIFACT_V12:
        return profiles.images(12), profiles.workloads(12, "s2")
    if media_type == ARTIFACT_V11:
        return profiles.images(11), profiles.workloads(11, "s2")
    if media_type == ARTIFACT_V10:
        return profiles.images(10), profiles.workloads(10, "s2")
    if media_type == ARTIFACT_V9:
        return profiles.images(9), profiles.workloads(9, "s2")
    if media_type == ARTIFACT_V8:
        return profiles.images(8), profiles.workloads(8, "s2")
    if media_type == ARTIFACT_V7:
        return profiles.images(7), profiles.workloads(7, "s2")
    if media_type == ARTIFACT_V6:
        return profiles.images(6), profiles.workloads(6, "s2")
    if media_type == ARTIFACT_V5:
        return profiles.images(5), profiles.workloads(5, "s2")
    if media_type == ARTIFACT_V4:
        return profiles.images(4), profiles.workloads(4, "s2")
    raise Refused("unsupported release media type")


def observability_lock():
    # The same reviewed lock is copied next to policy.py in the host package.
    packaged = Path(__file__).with_name("components.lock.json")
    source = Path(__file__).resolve().parents[2] / "tools/observability/components.lock.json"
    return json.loads((packaged if packaged.exists() else source).read_text())


def observability_binding(payload):
    lock = observability_lock()
    if canonical(payload.get("observability")) != canonical({
        "plugin": lock["plugin"], "grafana_base": lock["components"]["grafana_base"]["image"]
    }):
        raise Refused("Grafana base or complete plugin lock differs")
    for name in OBSERVABILITY - {"grafana"}:
        expected = lock["components"][name]["image"]
        if payload["images"][name].removeprefix("docker.io/") != expected:
            raise Refused("monitoring component differs from approved digest")
    if not re.fullmatch(r"ghcr\.io/[a-z0-9._/-]+/grafana@sha256:[a-f0-9]{64}", payload["images"]["grafana"]):
        raise Refused("derived Grafana image must use the protected image repository")
    return lock


def canonical(value):
    return json.dumps(
        value, sort_keys=True, separators=(",", ":"), ensure_ascii=False
    ).encode()


def digest(value):
    return "sha256:" + hashlib.sha256(value).hexdigest()


def provenance(sha, prs, history):
    if not SHA.fullmatch(sha) or sha not in history:
        raise Refused("revision is outside the protected develop history")
    matches = [
        p
        for p in prs
        if p.get("merged_at")
        and p.get("merge_commit_sha") == sha
        and p["base"]["ref"] == "develop"
    ]
    if len(matches) != 1:
        raise Refused("revision has no unique merged pull request")
    return {"pull_request": matches[0]["number"], "base": "develop", "source": sha}


def evidence(value, sha, run, attempt):
    if (
        value.get("source") != sha
        or value.get("run") != str(run)
        or value.get("attempt") != str(attempt)
        or set(value.get("checks", {})) != (CHECKS | {"notification-contracts"} if type(value.get("contract_version")) is int and value["contract_version"] in (3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14) else CHECKS)
        or set(value["checks"].values()) != {"success"}
    ):
        raise Refused("missing or failed exact-revision checks")
    repository = value.get("repository", "")
    if (
        not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repository)
        or not str(run).isdigit()
        or not str(attempt).isdigit()
        or value.get("run_url")
        != f"https://github.com/{repository}/actions/runs/{run}/attempts/{attempt}"
    ):
        raise Refused("linked CI run evidence required")
    return value


def publication_context(event, ref, kind):
    allowed = {
        "canonical": {
            ("push", "refs/heads/develop"),
            ("schedule", "refs/heads/main"),
            ("workflow_dispatch", "refs/heads/main"),
        },
        "rehearsal": {("workflow_dispatch", "refs/heads/main")},
    }
    if (event, ref) not in allowed.get(kind, set()):
        raise Refused("unapproved publication entry point")


def rehearsal_preload(payload):
    requirement = payload.get("rehearsal_preload")
    if requirement is not None and (
        payload["kind"] != "rehearsal"
        or set(requirement) != {"image", "archive_sha256", "platform", "blobs"}
        or requirement["image"] != REHEARSAL_MINIO
        or payload["images"]["minio"] != REHEARSAL_MINIO
        or requirement["platform"] != "linux/amd64"
        or not re.fullmatch("[a-f0-9]{64}", requirement["archive_sha256"])
        or not requirement["blobs"]
        or REHEARSAL_MINIO.split("@")[1] not in requirement["blobs"]
        or any(not DIGEST.fullmatch(sha) or type(size) is not int or size < 0
               for sha, size in requirement["blobs"].items())
    ):
        raise Refused("invalid rehearsal preload requirement")
    return requirement


def validate_payload(payload, media_type=ARTIFACT):
    image_names, workload_names = release_sets(media_type)
    v3 = media_type == ARTIFACT_V3
    v4 = media_type in (ARTIFACT_V4, ARTIFACT_V5, ARTIFACT_V6, ARTIFACT_V7, ARTIFACT_V8, ARTIFACT_V9, ARTIFACT_V10, ARTIFACT_V11, ARTIFACT_V12, ARTIFACT_V13, ARTIFACT_V14)
    inventory = {ARTIFACT_V14: V14_VERSIONS, ARTIFACT_V13: V13_VERSIONS, ARTIFACT_V12: V12_VERSIONS, ARTIFACT_V11: V11_VERSIONS, ARTIFACT_V10: V10_VERSIONS, ARTIFACT_V9: V9_VERSIONS, ARTIFACT_V8: V8_VERSIONS, ARTIFACT_V7: V7_VERSIONS, ARTIFACT_V6: V6_VERSIONS, ARTIFACT_V5: V5_VERSIONS}.get(media_type, V4_VERSIONS)
    versions = [v.get("contract_version") for v in (payload, payload.get("ci", {}))]
    if v3 or v4:
        if any(type(n) is not int or n != profiles.version({"release_format":media_type}) for n in versions):
            raise Refused("payload and CI must match the exact release version")
    elif any(n in (3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14) for n in versions):
        raise Refused("new receipt cannot use a legacy descriptor")
    if v4 and (payload.get("kind") != "canonical" or payload.get("versions") != inventory):
        raise Refused("release requires the canonical migration inventory")
    owner_names = set(inventory) if v4 else OWNERS | ({"notification"} if v3 else set())
    if payload.get("kind") not in {"canonical", "rehearsal"} or not SHA.fullmatch(
        payload.get("source", "")
    ):
        raise Refused("invalid release identity")
    if set(payload.get("images", {})) != image_names or not all(
        re.fullmatch(
            r"ghcr\.io/[a-z0-9._/-]+@sha256:[a-f0-9]{64}|[a-z0-9.-]+/[a-z0-9._/-]+@sha256:[a-f0-9]{64}",
            p,
        )
        for p in payload["images"].values()
    ):
        raise Refused("incomplete image digest set")
    if media_type in {ARTIFACT_V2, ARTIFACT_V3, ARTIFACT_V4, ARTIFACT_V5, ARTIFACT_V6, ARTIFACT_V7, ARTIFACT_V8, ARTIFACT_V9, ARTIFACT_V10, ARTIFACT_V11, ARTIFACT_V12, ARTIFACT_V13, ARTIFACT_V14}:
        observability_binding(payload)
    elif "observability" in payload:
        raise Refused("monitoring binding is outside historical v1")
    rehearsal_preload(payload)
    if set(payload.get("versions", {})) != owner_names or any(
        type(v) is not int or v < 1 for v in payload["versions"].values()
    ):
        raise Refused("incomplete schema version set")
    if v3 and payload["versions"]["notification"] not in {2, 3, 4, 5}:
        raise Refused("Notification release requires schema 2, 3, 4 or 5")
    ci = payload["ci"]
    evidence(ci, payload["source"], ci["run"], ci["attempt"])
    if (
        payload["kind"] == "canonical"
        and payload["merge"]["source"] != payload["source"]
    ):
        raise Refused("merge evidence differs")
    if payload.get("configuration_revision") != payload["source"] or not payload.get(
        "environments"
    ):
        raise Refused("missing configuration inputs")
    if set(payload["environments"]) != {"s2", "s3"}:
        raise Refused("both environment overlays required")
    configured = {
        "auth-service",
        "problem-service",
        "submission-service",
        "judge-worker",
        "envoy",
    }
    if media_type in {ARTIFACT_V2, ARTIFACT_V3, ARTIFACT_V4, ARTIFACT_V5, ARTIFACT_V6, ARTIFACT_V7, ARTIFACT_V8, ARTIFACT_V9, ARTIFACT_V10, ARTIFACT_V11, ARTIFACT_V12, ARTIFACT_V13, ARTIFACT_V14}:
        configured |= OBSERVABILITY
    for slot, config in payload["environments"].items():
        selected_workloads = workload_names
        if slot == "s3":
            selected_workloads = workload_names - {"notification-service", "contest-service", "learning-service", "discussion-service", "analytics-service"}
        if (
            set(config["workloads"]) != selected_workloads
            or digest(canonical(config["workloads"])) != config["digest"]
            or set(config["files"]) != configured
            or set(config["configmaps"]) != configured
        ):
            raise Refused("incomplete environment configuration")
        if media_type in {ARTIFACT_V2, ARTIFACT_V3, ARTIFACT_V4, ARTIFACT_V5, ARTIFACT_V6, ARTIFACT_V7, ARTIFACT_V8, ARTIFACT_V9, ARTIFACT_V10, ARTIFACT_V11, ARTIFACT_V12, ARTIFACT_V13, ARTIFACT_V14} and not DIGEST.fullmatch(config.get("render", "")):
            raise Refused("exact v2 platform render digest required")
        if media_type in {ARTIFACT_V2, ARTIFACT_V3, ARTIFACT_V4, ARTIFACT_V5, ARTIFACT_V6, ARTIFACT_V7, ARTIFACT_V8, ARTIFACT_V9, ARTIFACT_V10, ARTIFACT_V11, ARTIFACT_V12, ARTIFACT_V13, ARTIFACT_V14} and any(
            set(config["files"][name]) != names
            or any(not isinstance(value, str) or len(value.encode()) > 1024 * 1024
                   for value in config["files"][name].values())
            for name, names in OBSERVABILITY_FILES.items()
        ):
            raise Refused("monitoring configuration file inventory differs")
        for name, value in config["workloads"].items():
            files = config["files"].get(name, {})
            if value != digest(
                canonical(
                    {
                        k: hashlib.sha256(v.encode()).hexdigest()
                        for k, v in files.items()
                    }
                )
            ):
                raise Refused("configuration bytes differ")
            if name in configured and not re.fullmatch(
                re.escape(name + "-config-") + "[a-z0-9]{10}",
                config["configmaps"][name],
            ):
                raise Refused("unexpected configuration destination")
    if (v3 or v4) and any(n.split("/")[0] not in owner_names for n in payload["migration_files"]):
        raise Refused("unexpected migration owner")
    files = payload["migration_package"]
    expected = set(payload["migration_files"])
    for owner, version in payload["versions"].items():
        expected.add(owner + ".version")
        expected.update(f"{owner}.{i}.catalog" for i in range(version + 1))
        names = sorted(
            n for n in payload["migration_files"] if n.startswith(owner + "/")
        )
        if len(names) != version or any(
            not re.fullmatch(f"{owner}/{i:05d}_[a-z0-9_]+[.]sql", n)
            for i, n in enumerate(names, 1)
        ):
            raise Refused("incomplete migration sequence")
        if (
            base64.b64decode(files[owner + ".version"], validate=True).strip()
            != str(version).encode()
        ):
            raise Refused("packaged version differs")
    if v4:
        for owner, version in inventory.items():
            for i in range(version + 1):
                data = base64.b64decode(files[f"{owner}.{i}.catalog"], validate=True)
                if not re.fullmatch(rb"[a-f0-9]{64}\n?", data):
                    raise Refused("invalid migration fingerprint")
    if set(files) != expected:
        raise Refused("unexpected migration inventory")
    for name, sha in payload["migration_files"].items():
        if digest(base64.b64decode(files[name], validate=True)) != "sha256:" + sha:
            raise Refused("migration hash differs")
    return payload


def envelope(payload, media_type=ARTIFACT):
    raw = canonical(validate_payload(payload, media_type))
    empty = b"{}"
    manifest = canonical(
        dict(
            schemaVersion=2,
            mediaType="application/vnd.oci.image.manifest.v1+json",
            artifactType=media_type,
            config=dict(
                mediaType="application/vnd.oci.empty.v1+json",
                digest=digest(empty),
                size=2,
            ),
            layers=[dict(mediaType=media_type, digest=digest(raw), size=len(raw))],
        )
    )
    return dict(
        origin=payload["kind"],
        source=payload["source"],
        bundle=digest(manifest),
        manifest=base64.b64encode(manifest).decode(),
        payload=base64.b64encode(raw).decode(),
    )


def verify_record(record, source=None):
    manifest = base64.b64decode(record["manifest"], validate=True)
    raw = base64.b64decode(record["payload"], validate=True)
    media_type = json.loads(manifest).get("artifactType")
    release_sets(media_type)  # Unknown formats fail before any consumer mutation.
    payload = validate_payload(json.loads(raw), media_type)
    if (
        record != envelope(payload, media_type)
        or manifest != canonical(json.loads(manifest))
        or (source is not None and payload["source"] != source)
    ):
        raise Refused("receipt or bundle differs")
    return payload


def reusable_executor(record, source, previous_dockerfile, current_dockerfile, repository, kind):
    """Reuse the exact verified executor when both reviewed builds have identical inputs."""
    if not SHA.fullmatch(source or ""):
        raise Refused("an approved executor source is required")
    payload = verify_record(record, source)
    reference = payload["images"]["go-judge"]
    base_images = re.findall(rb"(?im)^FROM\s+([^\s]+)", current_dockerfile)
    if (
        kind not in {"canonical", "rehearsal"}
        or payload["kind"] != kind
        or not reference.startswith(f"ghcr.io/{repository}" + ("/rehearsal" if kind == "rehearsal" else "") + "/go-judge@sha256:")
        or previous_dockerfile != current_dockerfile
        or len(base_images) != 1
        or not re.fullmatch(rb"[^\s]+@sha256:[a-f0-9]{64}", base_images[0])
        or re.search(
            rb"(?im)^\s*(?:COPY|ADD|ONBUILD|ARG)\b|--mount(?:=|\s)",
            current_dockerfile,
        )
    ):
        raise Refused("executor inputs or approved registry differ")
    return reference


def rehearsal_executor(record, source, previous_dockerfile, current_dockerfile, repository):
    return reusable_executor(record, source, previous_dockerfile, current_dockerfile, repository, "rehearsal")


def publish_once(store, record):
    payload = verify_record(record)
    if payload["kind"] != "canonical":
        raise Refused("rehearsal cannot enter the canonical catalog")
    key = payload["source"] + ".json"
    if not store.create(key, canonical(record)):
        accepted = json.loads(store.read(key))
        verify_record(accepted, payload["source"])
        if accepted != record:
            raise Refused("first receipt already binds different content")
    return record


def eligible(record, staged, approval, frozen):
    payload = verify_record(record)
    if (
        payload["kind"] != "canonical"
        or frozen
        or approval.get("approved") is not True
        or approval.get("bundle") != record["bundle"]
        or not approval.get("reviewer")
        or staged.get("environment") != "s2"
        or staged.get("bundle") != record["bundle"]
        or staged.get("images") != payload["images"]
        or staged.get("versions") != payload["versions"]
        or staged.get("configuration") != payload["environments"]["s2"]["digest"]
        or staged.get("smoke") != "passed"
        or not staged.get("operation")
    ):
        raise Refused(
            "canonical S2 evidence and matching approval required outside freeze"
        )
    return {
        "eligible": True,
        "bundle": record["bundle"],
        "source": payload["source"],
        "deploy": False,
    }


def mapped_release(tag, mapping, revision):
    if (
        not SHA.fullmatch(revision)
        or mapping.get("schemaVersion") != 1
        or not re.fullmatch(r"v[0-9]+[.][0-9]+[.][0-9]+(?:[.-][0-9A-Za-z.-]+)?", tag)
    ):
        raise Refused("reviewed semantic tag mapping required")
    selected = mapping.get("tags", {}).get(tag, "")
    if not DIGEST.fullmatch(selected):
        raise Refused("tag has no reviewed canonical bundle mapping")
    return selected


REQUIRED = {
    *(
        f"Go checks ({m})"
        for m in (
            "pkg",
            "services/auth",
            "services/problem",
            "services/submission",
            "workers/judge",
        )
    ),
    *(
        f"Build image ({i})"
        for i in (
            "website",
            "auth-service",
            "problem-service",
            "submission-service",
            "judge-worker",
            "sandbox",
        )
    ),
    "PostgreSQL integration suites",
    "Frontend checks",
    "Envoy routing and authentication",
    "Compose configuration",
    "Deployment script checks",
    "Judge benchmark harness",
    "openspec validate",
    "Record exact release verification",
}


def rehearsal_evidence(run, jobs, sha, repository, contract_version=1):
    profile=profiles.version(contract_version)
    required=REQUIRED | ({"Go checks (services/notification)", "Build image (notification-service)", "Notification foundation contracts"} if profile==3 else set())
    if (
        not SHA.fullmatch(sha)
        or run["head_sha"] != sha
        or run["event"] != "pull_request"
        or run["path"] != ".github/workflows/rehearsal-checks.yml"
        or run["conclusion"] != "success"
        or run["repository"]["full_name"] != repository
    ):
        raise Refused("passing exact-head rehearsal checks required")
    for name in required:
        matching = [
            j for j in jobs if j["name"] == name or j["name"].endswith(" / " + name)
        ]
        if len(matching) != 1 or matching[0]["conclusion"] != "success":
            raise Refused("missing required rehearsal check: " + name)
    return dict(
        **({"contract_version":3} if profile==3 else {}),
        source=sha,
        run=str(run["id"]),
        attempt=str(run["run_attempt"]),
        repository=repository,
        run_url=run["html_url"] + "/attempts/" + str(run["run_attempt"]),
        checks=dict.fromkeys(profiles.checks(profile), "success"),
    )
