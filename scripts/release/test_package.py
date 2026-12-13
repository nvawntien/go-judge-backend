"""Offline packaging/consumer integration with real renders and extracted SQL; no publication."""

import base64
import json
from pathlib import Path
import subprocess
import sys
import tempfile

import yaml

from build import DOCKERFILES, ROOT, assemble, source_tree
from policy import ARTIFACT, ARTIFACT_V2, ARTIFACT_V3, CHECKS, Refused, envelope, verify_record
import release_profile as profiles

sys.path.insert(0, str(ROOT / "infra/azure/lifecycle"))
sys.path.insert(0, str(ROOT / "infra/postgres/managed"))
from release_catalog import Catalog, unpack_migrations
from coordinator import inspect_package


def main(package):
    with tempfile.TemporaryDirectory() as tmp:
        repo = Path(tmp) / "repo"
        repo.mkdir()
        subprocess.run(["git", "init", "-q", str(repo)], check=True)
        (repo / "tracked").write_text("reviewed")
        subprocess.run(["git", "add", "tracked"], cwd=repo, check=True)
        subprocess.run(
            [
                "git",
                "-c",
                "user.name=Fixture",
                "-c",
                "user.email=fixture@example.invalid",
                "commit",
                "-qm",
                "fixture",
            ],
            cwd=repo,
            check=True,
        )
        sha = subprocess.check_output(
            ["git", "rev-parse", "HEAD"], cwd=repo, text=True
        ).strip()
        (repo / ".env").write_text("synthetic fixture credential")
        context = source_tree(repo, sha, Path(tmp))
        assert (context / "tracked").read_text() == "reviewed"
        assert not (context / ".env").exists() and not (context / ".git").exists()
    objects = list(
        yaml.safe_load_all(
            subprocess.check_output(
                ["kustomize", "build", "infra/kubernetes/overlays/testing"], cwd=ROOT
            )
        )
    )
    images = {
        c["name"]: c["image"]
        for obj in objects
        if obj["kind"] in {"Deployment", "Job"}
        for c in obj["spec"]["template"]["spec"]["containers"]
        if c["name"] in DOCKERFILES
    }
    # The overlay has an offline placeholder. The publisher derives Grafana
    # under the application registry, which the V3 policy validates.
    if "grafana" in images:
        images["grafana"] = "ghcr.io/fixture/grafana@sha256:" + "3" * 64
    profile=int((package/'release.version').read_text()) if (package/'release.version').exists() else 1
    if profile==3:
        stage=list(yaml.safe_load_all(subprocess.check_output(['kustomize','build','infra/kubernetes/overlays/staging'],cwd=ROOT)))
        notify=next(o for o in stage if o['kind']=='Deployment' and o['metadata']['name']=='notification-service')
        images['notification-service']=notify['spec']['template']['spec']['containers'][0]['image']
    sha = "a" * 40
    ci = dict(
        **({"contract_version":3} if profile==3 else {}),
        source=sha,
        run="0",
        attempt="1",
        checks=dict.fromkeys(profiles.checks(profile), "success"),
        repository="fixture/repo",
        run_url="https://github.com/fixture/repo/actions/runs/0/attempts/1",
    )
    record = assemble(
        ROOT, "rehearsal", ci, dict(source=sha, rehearsal=True), sha, images, package
    )
    verify_record(record, sha)

    class Controller:
        operation = "offline-fixture"

        def call(self, *args, **kwargs):
            return record

    catalog = Catalog(Controller(), images["go-judge"].split("@")[1])
    # This is an offline package-content probe; actual installed reader proofs
    # remain mandatory in runtime admission and separate installation tests.
    from unittest.mock import patch
    capability_patch=patch('reader_capabilities.require_v3' if profile==3 else 'reader_capabilities.require_v2',return_value={})
    capability_patch.start()
    release = catalog.verified_bundle(record["bundle"], "s3")
    payload = json.loads(base64.b64decode(record["payload"]))
    payload["source"] = payload["configuration_revision"] = "b" * 40
    payload["ci"]["source"] = payload["merge"]["source"] = "b" * 40
    payload["images"]["website"] = "ghcr.io/fixture/website@sha256:" + "2" * 64
    media=ARTIFACT_V3 if profile==3 else ARTIFACT_V2 if "observability" in payload else ARTIFACT
    successor = envelope(payload,media)

    class SuccessorController:
        operation = "offline-successor"

        def call(self, *args, **kwargs):
            return successor

    next_release = Catalog(
        SuccessorController(), images["go-judge"].split("@")[1]
    ).verified_bundle(successor["bundle"], "s3")
    assert next_release["images"]["go-judge"] == release["images"]["go-judge"]
    assert next_release["versions"] == release["versions"]
    assert next_release["migration_package"] == release["migration_package"]
    with tempfile.TemporaryDirectory() as tmp:
        unpack_migrations(release, tmp)
        prefixes = inspect_package(Path(tmp), release["migration_files"],profile)
        assert {o: len(p) - 1 for o, p in prefixes.items()} == release["versions"]
    try:
        catalog.verified_bundle(record["bundle"], "s2")
    except RuntimeError:
        pass
    else:
        raise Refused("fixture rehearsal accepted by S2")
    capability_patch.stop()
    print(
        "PASS offline package: sealed Git context excludes credentials, real overlays/SQL match host reader, S2 rejects rehearsal; CI evidence is synthetic"
    )


if __name__ == "__main__":
    main(Path(sys.argv[1]))
