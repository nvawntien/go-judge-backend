import base64
import copy
from concurrent.futures import ThreadPoolExecutor
from fnmatch import fnmatchcase
import json
import io
from pathlib import Path
import subprocess
import threading
import tarfile
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch
from urllib.error import HTTPError
from urllib.request import Request

from policy import (
    APPLICATIONS,
    CHECKS,
    WORKLOADS,
    Refused,
    canonical,
    digest,
    eligible,
    envelope,
    evidence,
    provenance,
    publication_context,
    publish_once,
    verify_record,
    rehearsal_evidence,
    REQUIRED,
    mapped_release,
    rehearsal_executor,
    reusable_executor,
)
from transport import (Blob, NoRedirect, Registry, request as https_request,
                       verify_archive, preload_archive, require_preload)
import catalog
from promotion import check_run, review


def fixture():
    source = "a" * 40
    files = {
        o + "/00001_initial.sql": base64.b64encode(b"SELECT 1;").decode()
        for o in ("auth", "problem", "submission")
    }
    hashes = {n: digest(b"SELECT 1;")[7:] for n in files}
    for owner in ("auth", "problem", "submission"):
        files[owner + ".version"] = base64.b64encode(b"1\n").decode()
        for i in (0, 1):
            files[f"{owner}.{i}.catalog"] = base64.b64encode(
                ("a" * 64 + "\n").encode()
            ).decode()
    configured = {
        "auth-service",
        "problem-service",
        "submission-service",
        "judge-worker",
        "envoy",
    }
    config = {n: {"config.yaml": "fixture"} for n in configured}
    work = {
        n: digest(
            canonical({k: digest(v.encode())[7:] for k, v in config.get(n, {}).items()})
        )
        for n in APPLICATIONS | {"envoy", "migrate"}
    }
    env = dict(
        workloads=work,
        files=config,
        configmaps={n: n + "-config-1111111111" for n in configured},
        digest=digest(canonical(work)),
    )
    return dict(
        kind="canonical",
        source=source,
        ci=dict(
            source=source,
            run="42",
            attempt="1",
            checks=dict.fromkeys(CHECKS, "success"),
            repository="fixture/repo",
            run_url="https://github.com/fixture/repo/actions/runs/42/attempts/1",
        ),
        merge=dict(source=source, pull_request=12, base="develop"),
        configuration_revision=source,
        versions=dict(auth=1, problem=1, submission=1),
        migration_files=hashes,
        migration_package=files,
        environments=dict(s2=env, s3=env),
        images={
            n: "ghcr.io/fixture/" + n + "@" + digest(n.encode()) for n in WORKLOADS
        },
    )


class Store:
    def __init__(self):
        self.rows, self.lock = {}, threading.Lock()

    def create(self, key, value):
        with self.lock:
            if key in self.rows:
                return False
            self.rows[key] = value
            return True

    def read(self, key):
        return self.rows[key]


class Publication(unittest.TestCase):
    def test_rehearsal_archive_integrity_and_platform(self):
        config = canonical(dict(os="linux", architecture="amd64"))
        layer = b"fixture layer"
        blobs = {digest(config): config, digest(layer): layer}
        def descriptor(raw):
            return dict(digest=digest(raw), size=len(raw))
        manifest = canonical(dict(config=descriptor(config), layers=[descriptor(layer)]))
        blobs[digest(manifest)] = manifest
        root = canonical(dict(manifests=[dict(descriptor(manifest),
                          platform=dict(os="linux", architecture="amd64"))]))
        blobs[digest(root)] = root
        reference = "docker.io/minio/minio@" + digest(root)
        members = {"blobs/sha256/" + sha[7:]: raw for sha, raw in blobs.items()}
        members.update({"oci-layout": canonical(dict(imageLayoutVersion="1.0.0")),
                        "index.json": canonical(dict(schemaVersion=2, manifests=[descriptor(root)]))})
        with tempfile.TemporaryDirectory() as tmp, patch("transport.REHEARSAL_MINIO", reference):
            path = Path(tmp) / "image.tar"
            def write(values, extra=None):
                with tarfile.open(path, "w") as tar:
                    for name, raw in values.items():
                        info = tarfile.TarInfo(name)
                        info.size = len(raw)
                        tar.addfile(info, io.BytesIO(raw))
                    if extra:
                        tar.addfile(extra)
            write(members)
            proof = verify_archive(path, reference)
            self.assertEqual(proof["blobs"], {sha: len(raw) for sha, raw in blobs.items()})
            self.assertEqual(proof["archive_sha256"], digest(path.read_bytes())[7:])
            for target in (config, layer, manifest, root):
                corrupt = dict(members)
                corrupt["blobs/sha256/" + digest(target)[7:]] = b"x" * len(target)
                write(corrupt)
                with self.subTest(blob=digest(target)), self.assertRaises(Refused):
                    verify_archive(path, reference)
            for bad in ("../escape", "/absolute", "blobs/sha256/not-a-digest"):
                write(dict(members, **{bad: b"bad"}))
                with self.subTest(member=bad), self.assertRaises(Refused):
                    verify_archive(path, reference)
            link = tarfile.TarInfo("link")
            link.type, link.linkname = tarfile.SYMTYPE, "/etc/passwd"
            write(members, link)
            with self.assertRaises(Refused):
                verify_archive(path, reference)
            missing = dict(members)
            del missing["blobs/sha256/" + digest(layer)[7:]]
            write(missing)
            with self.assertRaises(KeyError):
                verify_archive(path, reference)
            for extra in ({"manifest.json": b'[{"RepoTags":["other:latest"]}]'},
                          {"blobs/sha256/" + digest(b"extra")[7:]: b"extra"}):
                write(dict(members, **extra))
                with self.assertRaises(Refused):
                    verify_archive(path, reference)
            # A correctly hashed root that selects only arm64 is still refused.
            arm = canonical(dict(manifests=[dict(descriptor(manifest),
                            platform=dict(os="linux", architecture="arm64"))]))
            arm_ref = "docker.io/minio/minio@" + digest(arm)
            altered = dict(members)
            del altered["blobs/sha256/" + digest(root)[7:]]
            altered["blobs/sha256/" + digest(arm)[7:]] = arm
            altered["index.json"] = canonical(dict(schemaVersion=2, manifests=[descriptor(arm)]))
            write(altered)
            with patch("transport.REHEARSAL_MINIO", arm_ref), self.assertRaises(Refused):
                verify_archive(path, arm_ref)

    def test_archive_never_relaxes_canonical_or_ordinary_registry_checks(self):
        from policy import REHEARSAL_MINIO
        payload = fixture()
        payload["images"]["minio"] = REHEARSAL_MINIO
        proof = dict(image=REHEARSAL_MINIO, archive_sha256="a" * 64,
                     platform="linux/amd64", blobs={REHEARSAL_MINIO.split("@")[1]: 1})
        payload["rehearsal_preload"] = proof
        with self.assertRaisesRegex(Refused, "invalid rehearsal preload"):
            envelope(payload)
        payload["kind"] = "rehearsal"
        record = envelope(payload)
        client = object.__new__(Registry)
        for archive, observed in ((None, proof), ("fixture.tar", dict(proof, archive_sha256="b" * 64))):
            with patch("transport.verify_archive", return_value=observed), patch("transport.request") as remote:
                with self.assertRaises(Refused):
                    client.verify(record, archive=archive)
                remote.assert_not_called()
        with self.assertRaises(Refused):
            client.verify(envelope(fixture()), archive="fixture.tar")
        # Only MinIO uses the explicit archive; every other descriptor is still
        # fetched and checked. There is no implicit offline fallback.
        payload["images"].update({n: "registry.invalid/fixture/" + n + "@" + digest(n.encode())
                                  for n in WORKLOADS if n != "minio"})
        record = envelope(payload)
        client.base, client.headers = "https://ghcr.io/v2/fixture/rehearsal/release", {}
        responses = [(200, {}, base64.b64decode(record["manifest"])),
                     (200, {}, b"{}"), (200, {}, base64.b64decode(record["payload"]))]
        with patch("transport.verify_archive", return_value=proof), \
             patch("transport.request", side_effect=responses), \
             patch("transport.subprocess.check_output", side_effect=lambda args, **kw:
                   args[-1].split("/fixture/")[1].split("@")[0].encode()) as inspect:
            client.verify(record, archive="fixture.tar")
            self.assertEqual(inspect.call_count, len(WORKLOADS) - 1)
            self.assertTrue(all("minio@" not in call.args[0][-1] for call in inspect.call_args_list))

    def test_protected_preload_attests_only_observed_content_in_current_boot(self):
        from policy import REHEARSAL_MINIO
        import transport
        payload = fixture()
        payload.update(kind="rehearsal")
        payload["images"]["minio"] = REHEARSAL_MINIO
        raw = b"verified content"
        sha = REHEARSAL_MINIO.split("@")[1]
        proof = dict(image=REHEARSAL_MINIO, archive_sha256="a" * 64,
                     platform="linux/amd64", blobs={sha: len(raw)})
        payload["rehearsal_preload"] = proof
        with tempfile.TemporaryDirectory() as tmp:
            config = Path(tmp)
            (config / "node-role").write_text("app")
            (config / "slot").write_text("s3")
            boot = config / "boot"
            boot.write_text("current-boot")
            receipt, archive = config / "receipt.json", config / "image.tar"
            receipt.write_bytes(canonical(envelope(payload)))
            archive.write_bytes(b"archive")
            info = SimpleNamespace(st_uid=0, st_mode=0o100600)
            def execute(args, **kwargs):
                if "content" in args:
                    kwargs["stdout"].write(raw)
            with patch("transport.CONFIG", config), patch("transport.BOOT", boot), \
                 patch("transport.os.geteuid", return_value=0), \
                 patch("transport.Path.lstat", return_value=info), \
                 patch("transport.verify_archive", return_value=proof), \
                 patch("transport.subprocess.run", side_effect=execute) as run, \
                 patch("transport.subprocess.check_output", return_value=canonical(
                     dict(status=dict(repoDigests=[REHEARSAL_MINIO])))), \
                 patch("transport.hashlib.file_digest") as file_digest:
                file_digest.return_value.hexdigest.return_value = sha[7:]
                preload_archive(receipt, archive)
                self.assertIn("--platform", run.call_args_list[0].args[0])
                self.assertNotIn("--all-platforms", run.call_args_list[0].args[0])
                with patch("transport.os.fstat", return_value=info):
                    require_preload(payload, config / "rehearsal", boot)
                    boot.write_text("replacement-boot")
                    with self.assertRaises(Refused):
                        require_preload(payload, config / "rehearsal", boot)
                for unsafe in (SimpleNamespace(st_uid=1000, st_mode=0o100644),
                               SimpleNamespace(st_uid=0, st_mode=0o100666)):
                    with patch("transport.os.fstat", return_value=unsafe), self.assertRaises(Refused):
                        require_preload(payload, config / "rehearsal", boot)
                target = config / "rehearsal" / (proof["archive_sha256"] + ".preload.json")
                target.unlink()
                for failure in (subprocess.CalledProcessError(1, "import"), RuntimeError("interrupted")):
                    target.write_bytes(canonical(dict(proof, boot_id=boot.read_text())))
                    run.side_effect = failure
                    with self.assertRaises(type(failure)):
                        preload_archive(receipt, archive)
                    self.assertFalse(target.exists())
                run.side_effect = execute
                file_digest.return_value.hexdigest.return_value = "b" * 64
                with self.assertRaisesRegex(Refused, "content hash"):
                    preload_archive(receipt, archive)
                self.assertFalse(target.exists())
                with patch("transport.os.geteuid", return_value=1000), self.assertRaises(Refused):
                    preload_archive(receipt, archive)
                for name, value in (("slot", "s2"), ("node-role", "judge")):
                    original = (config / name).read_text()
                    (config / name).write_text(value)
                    with self.assertRaises(Refused):
                        preload_archive(receipt, archive)
                    (config / name).write_text(original)

    def test_registry_signed_blob_download_omits_registry_credential(self):
        record = envelope(fixture())
        client = object.__new__(Registry)
        client.base = "https://ghcr.io/v2/fixture/release"
        client.headers = {"Authorization": "Bearer fixture-only"}
        location = "https://pkg-containers.githubusercontent.com/fixture?signature=fixture"
        with patch("transport.request", side_effect=[
            (200, {}, base64.b64decode(record["manifest"])),
            (307, {"Location": location}, b""),
            (200, {}, b"{}"),
            RuntimeError("fixture complete"),
        ]) as request:
            with self.assertRaisesRegex(RuntimeError, "fixture complete"):
                client.verify(record)
            self.assertEqual(request.call_args_list[2].args, (location,))
            self.assertEqual(request.call_args_list[2].kwargs, {})
        with patch("transport.request", side_effect=[
            (200, {}, base64.b64decode(record["manifest"])),
            (307, {"Location": "https://other.invalid/blob"}, b""),
        ]) as request:
            with self.assertRaisesRegex(Refused, "unexpected public artifact"):
                client.verify(record)
            self.assertEqual(request.call_count, 2)

    def test_registry_download_redirect_requires_explicit_handling(self):
        headers = {"Location": "https://pkg-containers.githubusercontent.com/fixture"}
        req = Request("https://ghcr.io/v2/fixture/blobs/sha256:fixture",
                      headers={"Authorization": "Bearer fixture-only"})
        self.assertIsNone(NoRedirect().redirect_request(
            req, None, 307, "Temporary Redirect", headers, headers["Location"]
        ))
        for expected in ((200,), (200, 307)):
            with self.subTest(expected=expected):
                error = HTTPError(req.full_url, 307, "Temporary Redirect", headers, io.BytesIO(b""))
                with patch("transport.build_opener") as opener:
                    opener.return_value.open.side_effect = error
                    if 307 in expected:
                        code, actual, body = https_request(
                            req.full_url, headers={"Authorization":"Bearer fixture-only"},
                            expected=expected,
                        )
                        self.assertEqual(code, 307)
                        self.assertEqual(actual["Location"], headers["Location"])
                    else:
                        with self.assertRaisesRegex(Refused, "HTTP 307"):
                            https_request(req.full_url, headers={"Authorization":"Bearer fixture-only"})
                    opener.return_value.open.assert_called_once()

    def test_registry_upload_accepts_ghcr_paths_and_preserves_credential_scope(self):
        client = object.__new__(Registry)
        client.base = "https://ghcr.io/v2/fixture/repo/rehearsal/release"
        client.headers = {"Authorization": "Bearer fixture-only"}
        for location in (
            "/v2/fixture/repo/rehearsal/release/blobs/upload/2.fixture-id",
            client.base + "/blobs/uploads/fixture-id?_state=fixture",
        ):
            with self.subTest(location=location):
                with patch("transport.request", side_effect=[
                    (404, {}, b""),
                    (202, {"Location": location}, b""),
                    (201, {}, b""),
                ]) as request:
                    client.blob(b"{}")
                call = request.call_args_list[2]
                self.assertTrue(call.args[0].startswith(client.base + "/blobs/upload"))
                self.assertIn("digest=sha256%3A", call.args[0])
                self.assertEqual(call.args[3]["Authorization"], "Bearer fixture-only")
                if "_state=" in location:
                    self.assertIn("_state=fixture&digest=", call.args[0])
        for location in (
            "https://other.invalid/v2/fixture/repo/rehearsal/release/blobs/upload/id",
            "/v2/fixture/repo/canonical/release/blobs/upload/id",
            "//other.invalid/v2/fixture/repo/rehearsal/release/blobs/upload/id",
            client.base + "/blobs/upload/..",
            client.base + "/blobs/upload/id/../../other",
            client.base + "/blobs/upload/id%2fother",
            client.base + "/blobs/upload/id#fragment",
        ):
            with self.subTest(refused_location=location):
                with patch("transport.request", side_effect=[
                    (404, {}, b""), (202, {"Location": location}, b""),
                ]) as request:
                    with self.assertRaisesRegex(Refused, "unexpected upload"):
                        client.blob(b"{}")
                    self.assertEqual(request.call_count, 2)

    def test_canonical_builder_reuses_verified_pin_without_executor_build(self):
        import build
        a = fixture()
        pin = digest(b"approved executor")
        a["images"]["go-judge"] = "ghcr.io/fixture/repo/go-judge@" + pin
        dockerfile = b"FROM fixture/base@sha256:" + b"1" * 64 + b"\nRUN echo fixed\n"
        b = copy.deepcopy(a)
        b["source"] = b["ci"]["source"] = b["merge"]["source"] = "b" * 40
        record = envelope(a)
        for approved_pin in (pin, digest(b"unapproved")):
            with self.subTest(pin=approved_pin), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                descriptor = b'{"synthetic":"migrator"}'
                (root / "migrate.metadata.json").write_text(json.dumps({"containerimage.digest": digest(descriptor)}))
                with patch.dict("os.environ", dict(GITHUB_RUN_ID="42", GITHUB_RUN_ATTEMPT="1",
                                GITHUB_REPOSITORY="fixture/repo", GITHUB_ACTOR="fixture", GH_TOKEN="synthetic")), \
                     patch.object(build, "output", side_effect=[b["source"], "", "1", "timestamp", "donor"]), \
                     patch.object(build.subprocess, "check_output", side_effect=lambda args, **kw: dockerfile if args[0] == "git" else descriptor), \
                     patch.object(build.subprocess, "run") as command, \
                     patch.object(build, "source_tree", return_value=root), \
                     patch.object(build, "Registry") as registry, \
                     patch.dict(build.DOCKERFILES, {"go-judge": (".", "build/sandbox/Dockerfile"), "migrate": (".", "infra/postgres/managed/Dockerfile")}, clear=True), \
                     patch.object(build, "assemble") as assemble:
                    if approved_pin != pin:
                        with self.assertRaisesRegex(Refused, "reviewed platform digest"):
                            build.build(root, "canonical", b["ci"], b["merge"], "fixture/repo", root,
                                        executor_record=record, executor_source=a["source"], executor_digest=approved_pin)
                        command.assert_not_called()
                        assemble.assert_not_called()
                    else:
                        build.build(root, "canonical", b["ci"], b["merge"], "fixture/repo", root,
                                    executor_record=record, executor_source=a["source"], executor_digest=approved_pin)
                        registry.return_value.verify.assert_called_once_with(record, archive=None)
                        self.assertEqual(assemble.call_args.args[5]["go-judge"], a["images"]["go-judge"])
                        self.assertFalse(any("build/sandbox/Dockerfile" in call.args[0] for call in command.call_args_list))

    def test_canonical_executor_reuse_deploy_successor_and_rollback(self):
        import build  # installs the existing host catalog import path
        from release_catalog import Catalog
        from node_state import RecoveryRequired

        a = fixture()
        pin = digest(b"approved executor")
        a["images"]["go-judge"] = "ghcr.io/fixture/repo/go-judge@" + pin
        dockerfile = b"FROM fixture/base@sha256:" + b"1" * 64 + b"\nRUN echo fixed\n"
        approved = envelope(a)
        b = copy.deepcopy(a)
        b["source"] = b["configuration_revision"] = b["ci"]["source"] = b["merge"]["source"] = "b" * 40
        b["images"]["website"] = "ghcr.io/fixture/website@" + digest(b"successor")
        b["images"]["go-judge"] = reusable_executor(
            approved, a["source"], dockerfile, dockerfile, "fixture/repo", "canonical")
        successor = envelope(b)
        verify_record(approved, a["source"])
        verify_record(successor, b["source"])
        self.assertNotEqual(approved["bundle"], successor["bundle"])
        control = SimpleNamespace(operation="offline-deploy", call=lambda *args, **kwargs: approved)
        catalog = Catalog(control, pin)
        self.assertEqual(catalog.verified_bundle(approved["bundle"], "s2")["images"]["go-judge"], a["images"]["go-judge"])
        control.operation = "offline-successor"
        control.call = lambda *args, **kwargs: successor
        catalog.verified_bundle(successor["bundle"], "s2")
        control.operation = "offline-rollback"
        control.call = lambda *args, **kwargs: approved
        catalog.verified_bundle(approved["bundle"], "s2")
        # Reproduce the old source-labelled rebuild: a different digest is refused.
        wrong = copy.deepcopy(b)
        wrong["images"]["go-judge"] = "ghcr.io/fixture/repo/go-judge@" + digest(b"rebuilt with B revision")
        control.call = lambda *args, **kwargs: envelope(wrong)
        with self.assertRaises(RecoveryRequired):
            catalog.verified_bundle(envelope(wrong)["bundle"], "s2")
        for changed in (dockerfile + b"RUN echo changed\n",
                        dockerfile + b"COPY compiler /compiler\n"):
            with self.assertRaises(Refused):
                reusable_executor(approved, a["source"], dockerfile, changed, "fixture/repo", "canonical")
        for change in ("kind", "registry", "source", "tamper"):
            bad = copy.deepcopy(a)
            source = a["source"]
            if change == "kind": bad["kind"] = "rehearsal"
            if change == "registry": bad["images"]["go-judge"] = "ghcr.io/other/go-judge@" + pin
            if change == "source": source = "c" * 40
            record = envelope(bad)
            if change == "tamper": record["bundle"] = digest(b"tamper")
            with self.subTest(change=change), self.assertRaises(Refused):
                reusable_executor(record, source, dockerfile, dockerfile, "fixture/repo", "canonical")

    def test_rehearsal_executor_requires_identical_inputs_and_verified_source(self):
        payload = fixture()
        payload["kind"] = "rehearsal"
        reference = "ghcr.io/fixture/repo/rehearsal/go-judge@" + digest(b"executor")
        payload["images"]["go-judge"] = reference
        record = envelope(payload)
        source = payload["source"]
        dockerfile = (
            b"FROM fixture/executor@sha256:" + b"1" * 64
            + b"\nRUN echo fixed-build\n"
        )
        self.assertEqual(
            rehearsal_executor(record, source, dockerfile, dockerfile, "fixture/repo"),
            reference,
        )
        for previous, current in (
            (dockerfile, dockerfile + b"ENV CHANGED=1\n"),
            (dockerfile + b"COPY compiler /compiler\n", dockerfile + b"COPY compiler /compiler\n"),
            (dockerfile + b"ADD compiler /compiler\n", dockerfile + b"ADD compiler /compiler\n"),
            (dockerfile + b"ARG VERSION\n", dockerfile + b"ARG VERSION\n"),
            (dockerfile + b"RUN --mount=type=bind echo input\n", dockerfile + b"RUN --mount=type=bind echo input\n"),
            (b"FROM fixture/executor:latest\n", b"FROM fixture/executor:latest\n"),
        ):
            with self.subTest(inputs=current):
                with self.assertRaises(Refused):
                    rehearsal_executor(record, source, previous, current, "fixture/repo")
        for wrong_source in ("", "b" * 40):
            with self.assertRaises(Refused):
                rehearsal_executor(record, wrong_source, dockerfile, dockerfile, "fixture/repo")
        for kind, image in (
            ("canonical", reference),
            ("rehearsal", "ghcr.io/other/rehearsal/go-judge@" + digest(b"executor")),
        ):
            altered = copy.deepcopy(payload)
            altered.update(kind=kind)
            altered["images"]["go-judge"] = image
            with self.assertRaises(Refused):
                rehearsal_executor(envelope(altered), source, dockerfile, dockerfile, "fixture/repo")
        with self.assertRaises(Refused):
            rehearsal_executor(dict(record, bundle=digest(b"tampered")), source, dockerfile, dockerfile, "fixture/repo")

    def test_premerge_rehearsal_requires_every_exact_head_check(self):
        run = dict(
            head_sha="a" * 40,
            event="pull_request",
            path=".github/workflows/rehearsal-checks.yml",
            conclusion="success",
            repository=dict(full_name="fixture/repo"),
            id=42,
            run_attempt=1,
            html_url="https://github.com/fixture/repo/actions/runs/42",
        )
        jobs = [
            dict(name="verify / " + name, conclusion="success") for name in REQUIRED
        ]
        ci = rehearsal_evidence(run, jobs, "a" * 40, "fixture/repo")
        evidence(ci, "a" * 40, "42", "1")
        for altered in (
            dict(run, head_sha="b" * 40),
            dict(run, conclusion="failure"),
            dict(run, path=".github/workflows/ci.yml"),
        ):
            with self.assertRaises(Refused):
                rehearsal_evidence(altered, jobs, "a" * 40, "fixture/repo")
        with self.assertRaises(Refused):
            rehearsal_evidence(run, jobs[:-1], "a" * 40, "fixture/repo")
        for outcome in ("skipped", "failure", "cancelled"):
            with self.subTest(release_record=outcome):
                altered_jobs = [
                    dict(job, conclusion=outcome)
                    if job["name"].endswith(" / Record exact release verification")
                    else job
                    for job in jobs
                ]
                with self.assertRaisesRegex(Refused, "Record exact release verification"):
                    rehearsal_evidence(run, altered_jobs, "a" * 40, "fixture/repo")

    def test_v3_rehearsal_requires_notification_module_image_and_contract_checks(self):
        run=dict(head_sha="a"*40,event="pull_request",path=".github/workflows/rehearsal-checks.yml",
                 conclusion="success",repository=dict(full_name="fixture/repo"),id=42,run_attempt=1,
                 html_url="https://github.com/fixture/repo/actions/runs/42")
        additional={"Go checks (services/notification)","Build image (notification-service)","Notification foundation contracts"}
        jobs=[dict(name="verify / "+name,conclusion="success") for name in REQUIRED|additional]
        ci=rehearsal_evidence(run,jobs,"a"*40,"fixture/repo",3)
        self.assertEqual(ci["contract_version"],3)
        self.assertEqual(ci["checks"]["notification-contracts"],"success")
        evidence(ci,"a"*40,"42","1")
        for name in additional:
            with self.subTest(missing=name),self.assertRaises(Refused):
                rehearsal_evidence(run,[j for j in jobs if not j["name"].endswith(" / "+name)],"a"*40,"fixture/repo",3)

    def test_distinct_passing_merges_and_same_revision_retry(self):
        store = Store()
        records = []
        for sha in ("a" * 40, "b" * 40):
            value = fixture()
            value["source"] = value["ci"]["source"] = value["merge"]["source"] = sha
            value["configuration_revision"] = sha
            records.append(envelope(value))
        with ThreadPoolExecutor(max_workers=4) as pool:
            list(pool.map(lambda r: publish_once(store, r), records * 3))
        self.assertEqual(len(store.rows), 2)
        changed = fixture()
        changed["images"]["website"] = "ghcr.io/fixture/website@" + digest(b"different")
        with self.assertRaises(Refused):
            publish_once(store, envelope(changed))
        self.assertEqual(json.loads(store.read("a" * 40 + ".json")), records[0])

    def test_failed_checks_unapproved_revision_and_legacy_ref(self):
        f = fixture()
        for field, wrong in (("source", "b" * 40), ("run", "other"), ("attempt", "2")):
            bad = copy.deepcopy(f["ci"])
            bad[field] = wrong
            with self.assertRaises(Refused):
                evidence(bad, "a" * 40, "42", "1")
        for outcome in ("failure", "skipped", "cancelled"):
            bad = copy.deepcopy(f["ci"])
            bad["checks"]["images"] = outcome
            with self.assertRaises(Refused):
                evidence(bad, "a" * 40, "42", "1")
        for event, ref in (
            ("push", "refs/tags/v1.0.0"),
            ("pull_request", "refs/heads/develop"),
            ("workflow_dispatch", "refs/heads/feature"),
        ):
            with self.assertRaises(Refused):
                publication_context(event, ref, "canonical")
        prs = [
            dict(
                merged_at="date",
                merge_commit_sha="a" * 40,
                base=dict(ref="develop"),
                number=1,
            )
        ]
        self.assertEqual(provenance("a" * 40, prs, ["a" * 40])["pull_request"], 1)
        for sha, history in (("b" * 40, ["a" * 40]), ("a" * 40, [])):
            with self.assertRaises(Refused):
                provenance(sha, prs, history)

    def test_incomplete_or_mismatched_bundle_has_no_receipt(self):
        for target in (
            "images",
            "migration_package",
            "migration_files",
            "environments",
        ):
            value = fixture()
            value[target].pop(next(iter(value[target])))
            with self.assertRaises((Refused, KeyError)):
                envelope(value)
        record = envelope(fixture())
        record["bundle"] = digest(b"mismatch")
        with self.assertRaises(Refused):
            publish_once(Store(), record)
        value = fixture()
        value["environments"]["s2"]["files"]["auth-service"]["config.yaml"] = "changed"
        with self.assertRaises(Refused):
            envelope(value)

    def test_rehearsal_and_promotion(self):
        value = fixture()
        record = envelope(value)
        staged = dict(
            environment="s2",
            bundle=record["bundle"],
            images=value["images"],
            versions=value["versions"],
            configuration=value["environments"]["s2"]["digest"],
            smoke="passed",
            operation="deployment",
        )
        approval = dict(approved=True, reviewer="reviewer", bundle=record["bundle"])
        mapping = dict(schemaVersion=1, tags={"v1.0.0": record["bundle"]})
        self.assertEqual(mapped_release("v1.0.0", mapping, "a" * 40), record["bundle"])
        for tag in ("develop", "a" * 40, "v2.0.0"):
            with self.assertRaises(Refused):
                mapped_release(tag, mapping, "a" * 40)
        self.assertFalse(eligible(record, staged, approval, False)["deploy"])
        for bad, auth, freeze in (
            (dict(staged, environment="s3"), approval, False),
            (dict(staged, smoke="failed"), approval, False),
            (dict(staged, bundle=digest(b"other")), approval, False),
            (staged, {}, False),
            (staged, approval, True),
        ):
            with self.assertRaises(Refused):
                eligible(record, bad, auth, freeze)
        value["kind"] = "rehearsal"
        rehearsal = envelope(value)
        with self.assertRaises(Refused):
            publish_once(Store(), rehearsal)
        with self.assertRaises(Refused):
            eligible(rehearsal, staged, approval, False)

    def test_conditional_storage_adapter_and_interruption(self):
        blob = Blob("syntheticcatalog", "canonical-releases", lambda: "synthetic")
        with patch("transport.request", return_value=(412, {}, b"")) as http:
            self.assertFalse(blob.create("a" * 40 + ".json", b"{}"))
            self.assertEqual(http.call_args.args[3]["If-None-Match"], "*")
            self.assertEqual(http.call_args.args[3]["x-ms-blob-type"], "BlockBlob")
        store = Store()
        record = envelope(fixture())
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "record.json"
            path.write_bytes(canonical(record))
            args = SimpleNamespace(
                command="publish",
                kind="canonical",
                sha="a" * 40,
                root=Path(tmp),
                file=path,
            )
            with patch.dict(
                "os.environ", GITHUB_EVENT_NAME="push", GITHUB_REF="refs/heads/develop"
            ), patch("catalog.merge", return_value=fixture()["merge"]), patch(
                "catalog.registry"
            ) as registry, patch(
                "catalog.store", return_value=store
            ):
                registry.return_value.publish.side_effect = OSError(
                    "interrupted OCI upload"
                )
                with self.assertRaises(OSError):
                    catalog.main(args)
                self.assertFalse(store.rows)
                registry.return_value.publish.side_effect = None
                catalog.main(args)
                catalog.main(args)
        self.assertEqual(
            verify_record(json.loads(store.read("a" * 40 + ".json")))["source"],
            "a" * 40,
        )

    def test_workflow_credentials_and_entry_points(self):
        root = Path(__file__).resolve().parents[2]
        workflow = (root / ".github/workflows/publish-canonical.yml").read_text()
        self.assertIn("  workflow_dispatch:\n    inputs:\n      verify_receipts:", workflow)
        self.assertIn("        type: boolean\n        required: true\n        default: true", workflow)
        self.assertNotIn("source:", workflow.partition("\njobs:")[0])
        self.assertIn("if: github.ref == 'refs/heads/develop' && (github.event_name == 'push' || inputs.verify_receipts)", workflow)
        self.assertIn("uses: nvawntien/astracode/.github/workflows/release-candidate.yml@main", workflow)
        self.assertIn("verify_receipts: ${{ github.event_name == 'workflow_dispatch' && inputs.verify_receipts }}", workflow)
        self.assertNotIn("tags:", workflow)
        self.assertIn("publish-canonical-${{ github.sha }}", workflow)
        legacy_publish = (root / ".github/workflows/release-images.yml").read_text()
        self.assertNotIn("workflow_dispatch:", legacy_publish)
        self.assertNotIn("push:", legacy_publish)
        self.assertNotIn("packages: write", legacy_publish)
        legacy = (root / ".github/workflows/deploy-production.yml").read_text()
        self.assertNotIn("workflow_dispatch", legacy)
        self.assertNotIn("secrets.", legacy)
        publish = (root / ".github/workflows/release-candidate.yml").read_text()
        self.assertIn("needs: [context, verify, strict]", publish)
        self.assertIn("if: inputs.kind == 'canonical'", publish)
        self.assertIn("vars.RECEIPT_PUBLISHER_CLIENT_ID", publish)
        self.assertNotIn("STAGING_CLIENT_ID", publish)
        discovery = (root / ".github/workflows/reconcile-releases.yml").read_text()
        normal, _, probe = discovery.partition("\n  probe-publisher:")
        self.assertIn("verify_receipts:", normal)
        self.assertNotIn("source:", normal.partition("\njobs:")[0])
        self.assertIn("vars.RECEIPT_READER_CLIENT_ID", normal)
        self.assertNotIn("RECEIPT_PUBLISHER", normal)
        self.assertIn("!inputs.verify_receipts", normal)
        self.assertIn("!inputs.verify_receipts && vars.M013_PUBLICATION_ENABLED", publish)
        self.assertIn("vars.M013_PUBLICATION_ENABLED != 'true'", probe)
        self.assertIn("vars.M013_DELIVERY_ENABLED != 'true'", probe)
        publisher_call, _, reader_job = probe.partition("\n  probe-reader:")
        for permission in ("actions: read", "packages: write"):
            self.assertIn(permission, publisher_call)
            self.assertNotIn(permission, reader_job)
            self.assertNotIn(permission, publish.partition("\n  probe-receipt:")[2])
        self.assertNotIn("steps:", publisher_call)
        promotion = (root / ".github/workflows/promotion-eligibility.yml").read_text()
        self.assertNotIn("packages: write", promotion)
        self.assertNotIn("docker", promotion)
        self.assertNotIn("RECEIPT_PUBLISHER", promotion)

    def test_publisher_federation_requires_the_reviewed_reusable_workflow(self):
        config = json.loads(Path(__file__).with_name("federation.json").read_text())
        self.assertEqual(
            config["subject_template"], ["repository_id", "context", "ref", "workflow_ref"]
        )
        workflow_path = "nvawntien/astracode/.github/workflows"
        callee = f"{workflow_path}/release-candidate.yml@refs/heads/main"
        callers = {
            "canonical-develop": ("develop", "publish-canonical"),
            "canonical-reconcile": ("main", "reconcile-releases"),
        }
        self.assertEqual(config["publisher"].keys(), callers.keys())
        for name, (branch, workflow) in callers.items():
            with self.subTest(credential=name):
                ref = f"refs/heads/{branch}"
                subject = (
                    f"repository_id:1157203560:environment:canonical-publication:"
                    f"ref:{ref}:workflow_ref:{workflow_path}/{workflow}.yml@{ref}"
                )
                pattern = (
                    f"repository_id:*:environment:canonical-publication:"
                    f"ref:{ref}:workflow_ref:*/{workflow}.yml@{ref}"
                )
                self.assertLessEqual(len(pattern), 128)
                self.assertEqual(config["publisher"][name]["properties"], {
                    "issuer": "https://token.actions.githubusercontent.com",
                    "audiences": ["api://AzureADTokenExchange"],
                    "claimsMatchingExpression": {
                        "value": (
                            f"claims['sub'] matches '{pattern}' and "
                            "claims['repository_id'] eq '1157203560' and "
                            f"claims['job_workflow_ref'] eq '{callee}'"
                        ),
                        "languageVersion": 1,
                    },
                })
                def accepts(sub, repository_id="1157203560", job_workflow_ref=callee):
                    return (
                        fnmatchcase(sub, pattern)
                        and repository_id == "1157203560"
                        and job_workflow_ref == callee
                    )

                self.assertTrue(accepts(subject))
                self.assertFalse(accepts(subject, job_workflow_ref=None))
                self.assertFalse(accepts(subject, job_workflow_ref=callee.replace("/main", "/feature")))
                self.assertFalse(accepts(subject, job_workflow_ref=callee.replace("release-candidate", "other")))
                other_repo = subject.replace("1157203560", "123456", 1).replace(
                    "nvawntien/astracode", "another/repo"
                )
                self.assertFalse(accepts(other_repo, repository_id="123456"))
                for wrong_subject in (
                    subject.replace("canonical-publication", "testing-rehearsal"),
                    subject.replace(f"ref:{ref}", "ref:refs/heads/feature"),
                    subject.replace(f"@{ref}", "@refs/tags/main"),
                    subject.replace(f"/{workflow}.yml", "/other.yml"),
                    subject.replace(f"/{workflow}.yml", f"/evil-{workflow}.yml"),
                ):
                    self.assertFalse(accepts(wrong_subject), wrong_subject)
                if name == "canonical-reconcile":
                    self.assertEqual(
                        config["reader"]["reconcile-main"]["properties"]["subject"], subject
                    )



class M013OwnerReviewPolicy(unittest.TestCase):
    def setUp(self):
        self.run = dict(
            id=47125861058,
            head_sha="e8f4c190e1c27650b8cbc47f2ab1fdb162889b12",
            actor=dict(id=200005493, login="nvawntien"),
            repository=dict(full_name="nvawntien/astracode"),
            path=".github/workflows/staging-deploy.yml",
            head_branch="main", event="workflow_dispatch", run_attempt=1,
            conclusion="success",
        )
        self.staged = dict(
            run="47125861058", environment="s2",
            source="a72fb5ba40162e6bdba34276846125b90d73c131",
            bundle="sha256:7c6b2602128242e68ab15f5e86e3017d5b1cf199090dcc5a5654e876cc612179",
            operation="fe61fd98-ea76-4a57-9095-df6085225098", smoke="passed",
        )
        self.approved = dict(
            environments=[dict(name="s2-delivery")], state="approved",
            user=dict(id=200005493),
        )
        self.ids = {"200005493", "173561157"}
        self.tag = "v0.0.0-m013-acceptance"
        self.promotion = dict(
            self.run, id=47147741726,
            head_sha="a1af80c574c7ccea4abc4df1116739a3c39b1673",
            path=".github/workflows/promotion-eligibility.yml", conclusion=None,
        )

    def test_exact_owner_authorized_run_and_real_native_approval(self):
        check_run(self.run, "nvawntien/astracode", "staging-deploy.yml", True)
        self.assertEqual(review(self.run, [self.approved], "s2-delivery",
                                self.ids, self.staged, self.tag), "200005493")
        # The ordinary independent path still works without an exception.
        self.assertEqual(review(self.run, [dict(self.approved, user=dict(id=173561157))],
                                "s2-delivery", self.ids), "173561157")

    def test_changed_binding_and_missing_or_rejected_review_denied(self):
        for key in self.staged:
            with self.subTest(staged=key), self.assertRaises(Refused):
                review(self.run, [self.approved], "s2-delivery", self.ids,
                       dict(self.staged, **{key: "changed"}), self.tag)
        for key, value in (
            ("id", 47125861059), ("head_sha", "f" * 40),
            ("actor", dict(id=200005493, login="other")),
            ("actor", dict(id=173561157, login="bmngxn")),
        ):
            changed = dict(self.run, **{key: value})
            row = dict(self.approved, user=dict(id=changed["actor"]["id"]))
            with self.subTest(run=key), self.assertRaises(Refused):
                review(changed, [row], "s2-delivery", self.ids, self.staged, self.tag)
        for rows, ids, staged, tag in (
            ([], self.ids, self.staged, self.tag),
            ([dict(self.approved, state="rejected")], self.ids, self.staged, self.tag),
            ([self.approved], {"173561157"}, self.staged, self.tag),
            ([self.approved], self.ids, None, self.tag),
            ([self.approved], self.ids, self.staged, "v0.0.1"),
        ):
            with self.subTest(tag=tag, staged=staged), self.assertRaises(Refused):
                review(self.run, rows, "s2-delivery", ids, staged, tag)
        for change in ({"run_attempt": 2}, {"conclusion": "failure"},
                       {"head_branch": "develop"}, {"event": "push"},
                       {"path": ".github/workflows/other.yml"},
                       {"repository": dict(full_name="other/repo")}):
            with self.subTest(context=change), self.assertRaises(Refused):
                check_run(dict(self.run, **change), "nvawntien/astracode",
                          "staging-deploy.yml", True)

    def test_m013_owner_may_approve_bound_eligibility_with_real_native_review(self):
        row = dict(self.approved, environments=[dict(name="promotion-eligibility")])
        check_run(self.promotion, "nvawntien/astracode", "promotion-eligibility.yml", False)
        self.assertEqual(review(self.promotion, [row], "promotion-eligibility",
                                self.ids, self.staged, self.tag), "200005493")
        for key in self.staged:
            with self.subTest(binding=key), self.assertRaises(Refused):
                review(self.promotion, [row], "promotion-eligibility", self.ids,
                       dict(self.staged, **{key: "changed"}), self.tag)
        for change in (
            {"head_branch": "develop"}, {"event": "push"}, {"run_attempt": 2},
            {"path": ".github/workflows/staging-deploy.yml"},
            {"repository": dict(full_name="other/repo")},
            {"actor": dict(id=173561157, login="bmngxn")},
            {"actor": dict(id=200005493, login="other")},
        ):
            with self.subTest(context=change), self.assertRaises(Refused):
                review(dict(self.promotion, **change), [row], "promotion-eligibility",
                       self.ids, self.staged, self.tag)
        for rows, ids in (
            ([], self.ids), ([dict(row, state="rejected")], self.ids),
            ([self.approved], self.ids), ([row], {"173561157"}),
            ([dict(row, user=dict(id=173561157))], self.ids),
        ):
            with self.subTest(rows=rows), self.assertRaises(Refused):
                review(self.promotion, rows, "promotion-eligibility", ids,
                       self.staged, self.tag)

    def test_m013_owner_is_sole_reviewer_for_bound_staging(self):
        with self.assertRaises(Refused):
            review(self.run, [dict(self.approved, user=dict(id=173561157))],
                   "s2-delivery", self.ids, self.staged, self.tag)

    def test_other_milestones_and_unrelated_releases_keep_independent_review(self):
        for env, run in (("s2-delivery", self.run),
                         ("promotion-eligibility", self.promotion)):
            row = dict(self.approved, environments=[dict(name=env)])
            for tag in ("v0.0.1-m014-acceptance", "v1.2.3",
                        self.tag + "-other", None):
                with self.subTest(environment=env, tag=tag):
                    with self.assertRaisesRegex(Refused, "native independent approval missing"):
                        review(run, [row], env, self.ids, self.staged, tag)
                    self.assertEqual(
                        review(run, [dict(row, user=dict(id=173561157))],
                               env, self.ids, self.staged, tag), "173561157")


if __name__ == "__main__":
    unittest.main()
