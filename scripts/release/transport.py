"""Bounded HTTPS adapters. No shared storage keys or deployment authority."""

import base64
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import tarfile
import tempfile
from urllib.error import HTTPError
from urllib.parse import urlencode, urlsplit
from urllib.request import Request, build_opener, HTTPRedirectHandler

from policy import Refused, REHEARSAL_MINIO, canonical, digest, rehearsal_preload, verify_record

CONFIG = Path("/etc/astracode")
BOOT = Path("/proc/sys/kernel/random/boot_id")


def verify_archive(path, reference):
    """Hash the original index, selected amd64 manifest, config and every layer.

    Never extract paths or execute archive contents. The archive's whole-file hash
    binds its transport bytes; the reviewed image pin independently binds content.
    """
    if reference != REHEARSAL_MINIO:
        raise Refused("archive exception is limited to the approved rehearsal MinIO pin")
    with Path(path).open("rb") as source:
        archive_hash = hashlib.file_digest(source, "sha256").hexdigest()
        source.seek(0)
        with tarfile.open(fileobj=source, mode="r:") as archive:
            members = {}
            for member in archive:
                if len(members) >= 128 or member.name in members:
                    raise Refused("duplicate or excessive archive inventory")
                if member.isdir() and member.name in {"blobs", "blobs/sha256"}:
                    continue
                if not member.isfile() or not re.fullmatch(
                    r"blobs/sha256/[a-f0-9]{64}|index\.json|oci-layout|manifest\.json",
                    member.name,
                ):
                    raise Refused("unsafe archive member")
                members[member.name] = member

            def document(name):
                member = members[name]
                if member.size > 4 * 1024 * 1024:
                    raise Refused("oversize archive descriptor")
                return json.load(archive.extractfile(member))

            if document("oci-layout") != {"imageLayoutVersion": "1.0.0"}:
                raise Refused("unsupported image archive layout")
            index = document("index.json")
            if index.get("schemaVersion") != 2 or len(index["manifests"]) != 1:
                raise Refused("archive must contain exactly the reviewed image")
            root = index["manifests"][0]
            if root["digest"] != reference.split("@")[1]:
                raise Refused("archive image descriptor differs")
            verified = {}

            def blob(descriptor, as_json=False):
                sha = descriptor["digest"]
                if not re.fullmatch(r"sha256:[a-f0-9]{64}", sha):
                    raise Refused("invalid archive blob digest")
                name = "blobs/sha256/" + sha[7:]
                member = members[name]
                if type(descriptor["size"]) is not int or member.size != descriptor["size"]:
                    raise Refused("archive blob size differs")
                with archive.extractfile(member) as stream:
                    if "sha256:" + hashlib.file_digest(stream, "sha256").hexdigest() != sha:
                        raise Refused("archive blob hash differs")
                verified[sha] = member.size
                return document(name) if as_json else None

            platforms = blob(root, True)
            selected = [d for d in platforms["manifests"]
                        if d.get("platform") == {"os": "linux", "architecture": "amd64"}]
            if len(selected) != 1:
                raise Refused("exactly one linux/amd64 image is required")
            manifest = blob(selected[0], True)
            config = blob(manifest["config"], True)
            if (config.get("os"), config.get("architecture")) != ("linux", "amd64"):
                raise Refused("image config platform differs")
            for layer in manifest["layers"]:
                blob(layer)
            # No hidden images, tags or unverified blobs may reach the importer.
            if {n for n in members if n.startswith("blobs/")} != {
                "blobs/sha256/" + sha[7:] for sha in verified
            }:
                raise Refused("unreviewed archive blobs")
            if any(root.get("annotations", {}).get(k) for k in (
                "org.opencontainers.image.ref.name", "io.containerd.image.name"
            )):
                raise Refused("archive must not introduce mutable image names")
            if "manifest.json" in members:
                legacy = document("manifest.json")
                if len(legacy) != 1 or legacy[0].get("RepoTags"):
                    raise Refused("archive must not introduce legacy tags")
    return dict(image=reference, archive_sha256=archive_hash, platform="linux/amd64",
                blobs=verified)


def require_preload(payload, directory=Path("/etc/astracode/rehearsal"),
                    boot=Path("/proc/sys/kernel/random/boot_id")):
    requirement = rehearsal_preload(payload)
    if requirement is None:
        return
    path = directory / (requirement["archive_sha256"] + ".preload.json")
    # The issuer gains no containerd access. Only protected App root can attest
    # the verified import, and a previous boot's attestation cannot open admission.
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW), "rb") as source:
        info = os.fstat(source.fileno())
        if info.st_uid != 0 or info.st_mode & 0o022 or not stat.S_ISREG(info.st_mode):
            raise Refused("preload proof must be a protected root-owned regular file")
        raw = source.read(65537)
    if len(raw) > 65536 or json.loads(raw) != dict(requirement, boot_id=boot.read_text().strip()):
        raise Refused("verified preload for the current App boot is required")


def preload_archive(receipt, archive):
    """Protected provisioning only. No Azure, registry or workload authority."""
    if (os.geteuid() != 0 or (CONFIG / "node-role").read_text().strip() != "app"
            or (CONFIG / "slot").read_text().strip() != "s3"):
        raise Refused("archive preload requires protected S3 App root")
    record = json.loads(Path(receipt).read_text())
    requirement = rehearsal_preload(verify_record(record, record["source"]))
    if requirement is None:
        raise Refused("receipt does not authorize an archive preload")
    directory = CONFIG / "rehearsal"
    proof_path = directory / (requirement["archive_sha256"] + ".preload.json")
    # A failed repeat must not leave an earlier successful import attested.
    proof_path.unlink(missing_ok=True)
    info = Path(archive).lstat()
    if info.st_uid != 0 or info.st_mode & 0o022 or not stat.S_ISREG(info.st_mode):
        raise Refused("archive must be a protected root-owned regular file")
    if verify_archive(archive, requirement["image"]) != requirement:
        raise Refused("archive differs from reviewed rehearsal receipt")
    k3s = "/usr/local/bin/k3s"
    subprocess.run([k3s, "ctr", "--namespace", "k8s.io", "images", "import",
                    "--local", "--platform", "linux/amd64", "--digests",
                    "--base-name", "docker.io/minio/minio", str(archive)],
                   check=True, timeout=300)
    # Observe actual imported content, not the importer exit code alone.
    for sha, size in requirement["blobs"].items():
        with tempfile.TemporaryFile() as content:
            subprocess.run([k3s, "ctr", "--namespace", "k8s.io", "content", "get", sha],
                           stdout=content, check=True, timeout=60)
            if content.tell() != size:
                raise Refused("imported content size differs")
            content.seek(0)
            if "sha256:" + hashlib.file_digest(content, "sha256").hexdigest() != sha:
                raise Refused("imported content hash differs")
    observed = json.loads(subprocess.check_output(
        [k3s, "crictl", "inspecti", "-o", "json", requirement["image"]], timeout=30))
    if requirement["image"] not in observed["status"].get("repoDigests", []):
        raise Refused("CRI did not resolve the exact reviewed image digest")
    proof = dict(requirement, boot_id=BOOT.read_text().strip())
    directory.mkdir(mode=0o755, exist_ok=True)
    with tempfile.NamedTemporaryFile(dir=directory, delete=False) as target:
        temporary = Path(target.name)
        try:
            target.write(canonical(proof))
            target.flush()
            os.fsync(target.fileno())
            os.fchmod(target.fileno(), 0o644)
            os.replace(temporary, proof_path)
        finally:
            temporary.unlink(missing_ok=True)
    print("Verified protected S3 App preload; workload admission remains closed")


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        # Return the response to the caller for explicit status validation.
        return None


def request(url, method="GET", body=None, headers=None, expected=(200,)):
    if urlsplit(url).scheme != "https":
        raise Refused("HTTPS required")
    try:
        response = build_opener(NoRedirect).open(
            Request(url, data=body, headers=headers or {}, method=method), timeout=20
        )
    except HTTPError as error:
        response = error
    with response:
        if response.code not in expected:
            raise Refused("remote request refused: HTTP " + str(response.code))
        data = response.read(4 * 1024 * 1024 + 1)
        if len(data) > 4 * 1024 * 1024:
            raise Refused("oversize response")
        return response.code, response.headers, data


class Blob:
    def __init__(self, account, container, token):
        if (
            not re.fullmatch("[a-z0-9]{3,24}", account)
            or container != "canonical-releases"
        ):
            raise Refused("unexpected release-records target")
        self.base = f"https://{account}.blob.core.windows.net/{container}/"
        self.token = token

    def call(self, key, method, body=None, extra=None, expected=(200,)):
        if not re.fullmatch("[a-f0-9]{40}[.]json", key):
            raise Refused("invalid receipt key")
        headers = {
            "Authorization": "Bearer " + self.token(),
            "x-ms-version": "2023-11-03",
            "x-ms-date": datetime.now(timezone.utc).strftime(
                "%a, %d %b %Y %H:%M:%S GMT"
            ),
        }
        headers.update(extra or {})
        return request(self.base + key, method, body, headers, expected)

    def read(self, key):
        code, _, raw = self.call(key, "GET", expected=(200, 404))
        return raw if code == 200 else None

    def create(self, key, body):
        code, _, _ = self.call(
            key,
            "PUT",
            body,
            {
                "If-None-Match": "*",
                "x-ms-blob-type": "BlockBlob",
                "Content-Type": "application/json",
            },
            (201, 409, 412),
        )
        return code == 201


def azure_token(resource="https://storage.azure.com/"):
    return subprocess.check_output(
        [
            "az",
            "account",
            "get-access-token",
            "--resource",
            resource,
            "--query",
            "accessToken",
            "-o",
            "tsv",
        ],
        stderr=subprocess.DEVNULL,
        text=True,
    ).strip()


class Registry:
    def __init__(self, repository, user, credential):
        if not re.fullmatch(r"[a-z0-9._-]+/[a-z0-9._/-]+", repository):
            raise Refused("unexpected OCI repository")
        self.repository = repository
        self.user, self.credential = user, credential
        self.base = "https://ghcr.io/v2/" + repository
        auth = base64.b64encode((user + ":" + credential).encode()).decode()
        _, _, raw = request(
            "https://ghcr.io/token?"
            + urlencode(
                dict(service="ghcr.io", scope="repository:" + repository + ":pull,push")
            ),
            headers={"Authorization": "Basic " + auth},
        )
        self.headers = {"Authorization": "Bearer " + json.loads(raw)["token"]}

    def blob(self, raw):
        sha = digest(raw)
        code, _, _ = request(
            self.base + "/blobs/" + sha,
            "HEAD",
            headers=self.headers,
            expected=(200, 404),
        )
        if code == 404:
            _, headers, _ = request(
                self.base + "/blobs/uploads/", "POST", b"", self.headers, (202,)
            )
            location = headers["Location"]
            if location.startswith("/") and not location.startswith("//"):
                location = "https://ghcr.io" + location
            target = urlsplit(location)
            upload_path = re.escape(urlsplit(self.base).path) + r"/blobs/uploads?/[A-Za-z0-9][A-Za-z0-9._-]*"
            if (
                target.scheme != "https"
                or target.netloc != "ghcr.io"
                or target.fragment
                or not re.fullmatch(upload_path, target.path)
            ):
                raise Refused("unexpected upload destination")
            query = target.query + ("&" if target.query else "") + urlencode(dict(digest=sha))
            location = target._replace(query=query).geturl()
            request(
                location,
                "PUT",
                raw,
                dict(self.headers, **{"Content-Type": "application/octet-stream"}),
                (201,),
            )

    def publish(self, record, *, archive=None):
        raw = base64.b64decode(record["payload"], validate=True)
        manifest = base64.b64decode(record["manifest"], validate=True)
        self.blob(b"{}")
        self.blob(raw)
        request(
            self.base + "/manifests/" + record["bundle"],
            "PUT",
            manifest,
            dict(
                self.headers,
                **{"Content-Type": "application/vnd.oci.image.manifest.v1+json"},
            ),
            (201,),
        )
        self.verify(record, archive=archive)

    def verify(self, record, *, archive=None):
        payload = verify_record(record, record["source"])
        preload = rehearsal_preload(payload)
        if archive is not None or preload is not None:
            if archive is None or preload is None or verify_archive(archive, preload["image"]) != preload:
                raise Refused("verified rehearsal archive is required")
        _, _, raw = request(
            self.base + "/manifests/" + record["bundle"],
            headers=dict(
                self.headers, Accept="application/vnd.oci.image.manifest.v1+json"
            ),
        )
        if digest(raw) != record["bundle"] or raw != base64.b64decode(
            record["manifest"], validate=True
        ):
            raise Refused("published OCI manifest differs")
        payload = base64.b64decode(record["payload"], validate=True)
        for body in (b"{}", payload):
            code, headers, actual = request(
                self.base + "/blobs/" + digest(body),
                headers=self.headers,
                expected=(200, 307),
            )
            if code == 307:
                location = headers["Location"]
                host = urlsplit(location).hostname or ""
                if not (
                    host.endswith(".githubusercontent.com")
                    or host.endswith(".blob.core.windows.net")
                ):
                    raise Refused("unexpected public artifact download destination")
                # Registry redirects carry a short-lived download signature.
                # Never forward the registry credential to the storage host.
                _, _, actual = request(location)
            if actual != body:
                raise Refused("published release blob differs")
        for reference in set(json.loads(payload)["images"].values()):
            if preload is not None and reference == preload["image"]:
                continue
            name, expected = reference.rsplit("@", 1)
            if name.startswith("ghcr.io/"):
                image = Registry(name[len("ghcr.io/") :], self.user, self.credential)
                _, _, actual = request(
                    image.base + "/manifests/" + expected,
                    headers=dict(
                        image.headers,
                        Accept="application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json",
                    ),
                )
            else:
                actual = subprocess.check_output(
                    ["docker", "buildx", "imagetools", "inspect", "--raw", reference],
                    timeout=30,
                )
            if digest(actual) != expected and digest(actual.rstrip(b"\n")) != expected:
                raise Refused("release image descriptor unavailable or changed")


if __name__ == "__main__":
    import argparse

    parser = argparse.ArgumentParser(description="Protected S3 App rehearsal preload")
    parser.add_argument("command", choices=("preload",))
    parser.add_argument("--receipt", type=Path, required=True)
    parser.add_argument("--archive", type=Path, required=True)
    args = parser.parse_args()
    preload_archive(args.receipt, args.archive)
