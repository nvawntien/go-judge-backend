"""Read digest-bound OCI release metadata returned by the protected App operation."""

import base64
import hashlib
import json
from pathlib import Path
import re

import release_profile as profiles
from configuration import content_digest
from kube_rollout import APP, EXECUTION
from node_state import RecoveryRequired
from permits import DIGEST

WORKLOADS = (
    set(APP)
    | set(EXECUTION)
    | {"postgres", "redis", "kafka", "kafka-init", "minio", "migrate"}
)
ARTIFACT = "application/vnd.astracode.release.v1+json"
ARTIFACT_V2 = "application/vnd.astracode.release.v2+json"
ARTIFACT_V3 = "application/vnd.astracode.release.v3+json"
ARTIFACT_V13 = "application/vnd.astracode.release.v13+json"
ARTIFACT_V14 = "application/vnd.astracode.release.v14+json"
ARTIFACT_V12 = "application/vnd.astracode.release.v12+json"
ARTIFACT_V11 = "application/vnd.astracode.release.v11+json"
ARTIFACT_V10 = "application/vnd.astracode.release.v10+json"
ARTIFACT_V9 = "application/vnd.astracode.release.v9+json"
ARTIFACT_V8 = "application/vnd.astracode.release.v8+json"
ARTIFACT_V7 = "application/vnd.astracode.release.v7+json"
ARTIFACT_V6 = "application/vnd.astracode.release.v6+json"
ARTIFACT_V5 = "application/vnd.astracode.release.v5+json"
ARTIFACT_V4 = "application/vnd.astracode.release.v4+json"
MONITORING = {"alloy", "victorialogs", "prometheus", "grafana"}


def digest(data):
    return "sha256:" + hashlib.sha256(data).hexdigest()


def require_reader(media_type):
    if media_type == ARTIFACT_V14:
        from reader_capabilities import require_v14
        return require_v14()
    if media_type == ARTIFACT_V13:
        from reader_capabilities import require_v13
        return require_v13()
    if media_type == ARTIFACT_V12:
        from reader_capabilities import require_v12
        return require_v12()
    if media_type == ARTIFACT_V11:
        from reader_capabilities import require_v11
        return require_v11()
    if media_type == ARTIFACT_V10:
        from reader_capabilities import require_v10
        return require_v10()
    if media_type == ARTIFACT_V9:
        from reader_capabilities import require_v9
        return require_v9()
    if media_type == ARTIFACT_V8:
        from reader_capabilities import require_v8
        return require_v8()
    if media_type == ARTIFACT_V7:
        from reader_capabilities import require_v7
        return require_v7()
    if media_type == ARTIFACT_V6:
        from reader_capabilities import require_v6
        return require_v6()
    if media_type == ARTIFACT_V5:
        from reader_capabilities import require_v5
        return require_v5()
    if media_type == ARTIFACT_V4:
        from reader_capabilities import require_v4
        return require_v4()
    if media_type == ARTIFACT_V3:
        from reader_capabilities import require_v3
        return require_v3()
    if media_type == ARTIFACT_V2:
        from reader_capabilities import require_v2
        return require_v2()
    if media_type != ARTIFACT:
        raise RecoveryRequired('unsupported release descriptor')


class Catalog:
    def __init__(self, activation, approved_executor):
        self.control = activation
        if not DIGEST.fullmatch(approved_executor):
            raise ValueError("platform executor digest required")
        self.approved_executor = approved_executor
        self.cache = {}

    def verified_bundle(self, requested, slot):
        if slot not in {"s2", "s3"} or not DIGEST.fullmatch(requested):
            raise RecoveryRequired("invalid release target")
        # A release ID is resolved only by the activation service within the approved
        # operation. Independent hash checks bind the decoded bytes to that ID.
        key = (self.control.operation, requested, slot)
        if key in self.cache:
            require_reader(self.cache[key]["release_format"])
            return self.cache[key]
        record = self.control.call(
            "bundle", operation=self.control.operation, digest=requested
        )
        manifest = base64.b64decode(record["manifest"], validate=True)
        document = base64.b64decode(record["payload"], validate=True)
        if digest(manifest) != requested:
            raise RecoveryRequired("release manifest digest differs")
        oci = json.loads(manifest)
        media_type = oci.get("artifactType")
        if not isinstance(media_type, str) or media_type not in {ARTIFACT, ARTIFACT_V2, ARTIFACT_V3, ARTIFACT_V4, ARTIFACT_V5, ARTIFACT_V6, ARTIFACT_V7, ARTIFACT_V8, ARTIFACT_V9, ARTIFACT_V10, ARTIFACT_V11, ARTIFACT_V12, ARTIFACT_V13, ARTIFACT_V14}:
            raise RecoveryRequired("unsupported release descriptor")
        if (
            oci["schemaVersion"] != 2
            or len(oci["layers"]) != 1
            or oci["layers"][0]
            != {
                "digest": digest(document),
                "size": len(document),
                "mediaType": media_type,
            }
        ):
            raise RecoveryRequired("invalid OCI release descriptor")
        payload = json.loads(document)
        if profiles.monitoring(media_type):
            from policy import Refused, validate_payload
            try:
                validate_payload(payload, media_type)
            except (Refused, ValueError, KeyError, TypeError) as error:
                raise RecoveryRequired("invalid expanded release inventory") from error
        profile = profiles.version({"release_format": media_type})
        additional = MONITORING if profiles.monitoring(media_type) else set()
        expected = {"s2": "canonical", "s3": "rehearsal"}[slot]
        if (
            payload["kind"] != expected
            or record["origin"] != expected
            or set(payload["images"]) != profiles.images(profile)
            or payload["images"]["go-judge"].partition("@")[2] != self.approved_executor
            or not re.fullmatch("[a-f0-9]{40}", payload["source"])
            or set(payload["versions"]) != set(profiles.owners(profile))
            or any(type(v) is not int or v < 1 for v in payload["versions"].values())
            or not all(
                re.fullmatch(r"[a-z0-9.-]+/[a-z0-9./_-]+@sha256:[a-f0-9]{64}", p)
                for p in payload["images"].values()
            )
        ):
            raise RecoveryRequired("incomplete or ineligible release")
        config = payload["environments"][slot]
        if (
            set(config["workloads"]) != profiles.workloads(profile,slot)
            or not all(DIGEST.fullmatch(v) for v in config["workloads"].values())
            or content_digest(config["workloads"]) != config["digest"]
        ):
            raise RecoveryRequired("missing environment configuration digest")
        require_reader(media_type)
        release = dict(payload, digest=requested, config_digest=config["digest"], release_format=media_type)
        self.cache[key] = release
        return release


def unpack_migrations(release, root):
    # The release payload carries the exact migration image's packaged files.
    # Only the known layout can be materialized, with no archive extraction.
    root = Path(root)
    owners = profiles.owners(release)
    if set(release["versions"]) != set(owners):
        raise RecoveryRequired("migration owners differ from release profile")
    files = release["migration_package"]
    expected = set(release["migration_files"])
    for name in expected:
        match = re.fullmatch(r"([a-z]+)/[0-9]{5}_[a-z0-9_]+\.sql", name)
        if not match or match[1] not in owners:
            raise RecoveryRequired("unrecognized migration package path")
    for owner, version in release["versions"].items():
        expected.add(owner + ".version")
        expected.update(f"{owner}.{i}.catalog" for i in range(version + 1))
    if set(files) != expected:
        raise RecoveryRequired("migration package inventory differs")
    for owner in owners:
        (root / owner).mkdir()
    for name, value in files.items():
        (root / name).write_bytes(base64.b64decode(value, validate=True))


class ReceiptCatalog:
    """Read an immutable receipt in the exact environment and verify its provenance."""

    def __init__(self, settings, slot, token):
        self.settings, self.slot, self.token = settings, slot, token
        self.cache = {}

    def record(self, requested, source):
        from policy import SHA, verify_record
        from transport import Blob

        if not DIGEST.fullmatch(requested) or not SHA.fullmatch(source):
            raise RecoveryRequired("invalid digest or source")
        key = (requested, source)
        if key in self.cache:
            from transport import require_preload
            require_preload(json.loads(base64.b64decode(self.cache[key]["payload"], validate=True)))
            return self.cache[key]
        if self.slot == "s2":
            blob = Blob(
                self.settings["receipt_account"],
                "canonical-releases",
                lambda: self.token(
                    self.settings["receipt_client_id"], "https://storage.azure.com/"
                ),
            )
            raw = blob.read(source + ".json")
            kind = "canonical"
        else:
            if self.settings["rehearsal_sources"].get(requested) != source:
                raise RecoveryRequired("release outside the protected S3 experiment")
            path = Path("/etc/astracode/rehearsal") / (requested[7:] + ".json")
            with path.open("rb") as receipt:
                raw = receipt.read(4 * 1024 * 1024 + 1)
            kind = "rehearsal"
        if not raw or len(raw) > 4 * 1024 * 1024:
            raise RecoveryRequired("missing or oversized immutable receipt")
        record = json.loads(raw)
        if (
            record["bundle"] != requested
            or verify_record(record, source)["kind"] != kind
        ):
            raise RecoveryRequired("immutable receipt differs from approved release")
        from transport import require_preload
        require_preload(verify_record(record, source))
        if len(self.cache) >= 4:
            self.cache.clear()
        self.cache[key] = record
        return record

    def load(self, requested, source):
        record = self.record(requested, source)
        return dict(
            json.loads(
                base64.b64decode(
                    record["payload"], validate=True
                )
            ),
            digest=requested,
            release_format=json.loads(base64.b64decode(record["manifest"], validate=True))["artifactType"],
        )
