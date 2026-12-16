"""Exercise the actual GitOps renderer with a pinned, data-only v14 fixture."""
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import promote_gitops as gate
from policy import Refused, digest
from production import ACCEPTANCE, FILES


class Eligibility(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        folder = Path(os.getenv("S2_FIXTURE", "infra/kubernetes/gitops/staging"))
        cls.snaps = {f: (folder/f).read_bytes() for f in (*FILES, "release.json")}
        cls.release = json.loads(cls.snaps["release.json"])
        cls.sha = cls.release["source"]

    def publication(self, number):
        return dict(id=123, run_attempt=number, repository=dict(full_name=gate.REPO),
            head_repository=dict(full_name=gate.REPO), head_sha=self.sha, head_branch="develop",
            path=".github/workflows/publish-canonical.yml", event="push", conclusion="success")

    def test_adoption(self):
        def jobs(status):
            return dict(total_count=1, jobs=[dict(name="candidate / Publish verified revision",
                conclusion="success", steps=[
                    dict(name="Adopt a verified existing receipt or resolve merge provenance", conclusion="success"),
                    dict(name="Publish OCI bundle then conditionally write the canonical receipt", conclusion=status)])])
        for status in ("skipped", "success"):
            with patch.object(gate, "github", side_effect=[self.publication(2), self.publication(1),
                                                         jobs("failure"), jobs(status)]):
                check = lambda: gate.publication_attempt(dict(run="123", attempt="1"), self.sha)
                if status == "skipped":
                    self.assertEqual(check(), 2)
                else:
                    with self.assertRaises(Refused):
                        check()

    def test_candidate(self):
        for case in ("valid", "different-tag", "moved", "inventory"):
            with self.subTest(case=case):
                self.candidate(case)

    def candidate(self, case):
        base, selection, head = "a"*40, "b"*40, "c"*40
        snaps = self.snaps.copy()
        if case == "inventory":
            snaps[FILES[0]] += b"\n---\napiVersion: v1\nkind: Pod\n"
        images = self.release["images"]
        evidence = dict(selection=selection, observed=selection, release=self.release,
            snapshots={n:digest(b) for n,b in snaps.items()}, profile="production-compatible",
            applications={n:dict(revision=selection,health="Healthy",sync="Synced")
                          for n in ("astracode-staging","astracode-staging-notification")},
            running={k:v for k,v in images.items() if k not in ("migrate","kafka-init")},
            hooks={k:images[k] for k in ("migrate","kafka-init")}, checks=dict.fromkeys(ACCEPTANCE,"PASS"),
            limitations=[], verified_at=datetime.now(timezone.utc).isoformat())
        env = dict(TAG="v1.0.0", GITHUB_RUN_ID="456", GITHUB_SHA=base, STAGING_REVIEWER_IDS="1",
                   PROMOTION_REVIEWER_IDS="2", RELEASE_RECORDS_ACCOUNT="fixture", CONTEST_WINDOWS="[]",
                   ACCEPTANCE=json.dumps(evidence))
        run = dict(actor=dict(id=1), repository=dict(full_name=gate.REPO), run_attempt=1, head_sha=base,
                   head_branch="main", path=".github/workflows/promotion-eligibility.yml",
                   event="workflow_dispatch", url="https://api.github.com/repos/example")
        calls = [run, dict(commit=dict(sha=base)),
                 [dict(user=dict(id=2), state="approved", environments=[dict(name="promotion-eligibility")])],
                 dict(commit=dict(sha=head)), self.publication(1)]
        def git(command,*args):
            if command == "rev-parse":
                return (head if case == "different-tag" else self.sha).encode()
            return b"spiffe://astracode/s1/analytics-gateway bootstrap requires all pristine S1 owners /first-install.py"
        def snapshot(sha):
            return {} if case == "moved" and sha == head else snaps
        with (tempfile.TemporaryDirectory() as temp, patch.dict(os.environ,env),
              patch.object(gate,"github",side_effect=calls), patch.object(gate,"git",git),
              patch.object(gate,"snapshot",snapshot), patch.object(gate,"Blob") as store,
              patch.object(gate,"verify_selection",return_value=dict(ci=dict(run="123",attempt="1"),
                                                                     migration_package={})),
              patch.object(gate,"Path",return_value=Path(temp)/"candidate")):
            store.return_value.read.return_value=json.dumps(dict(bundle=self.release["bundle"]))
            if case != "valid":
                with self.assertRaises(Refused):
                    gate.prepare()
                return
            with patch("builtins.print"):
                gate.prepare()
            folder=Path(temp)/"candidate"
            record=json.loads((folder/"promotion.json").read_bytes())
            self.assertEqual(record["desired"],{f:digest((folder/f).read_bytes()) for f in (*FILES,"release.json")})
            self.assertEqual(json.loads((folder/"release.json").read_bytes()),self.release)


if __name__ == "__main__":
    unittest.main()
