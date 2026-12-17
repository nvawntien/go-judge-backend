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


OWNER = dict(id=17, login=gate.REPO.split("/")[0], type="User")


class Eligibility(unittest.TestCase):
    def test_production_approval(self):
        run = dict(id=456, actor=OWNER, repository=dict(owner=OWNER))
        designated = [str(OWNER["id"]), "2"]
        row = dict(user=OWNER, state="approved", environments=[dict(name="promotion-eligibility")])
        def check(dispatch, decisions, allowed):
            return gate.production_approval(dispatch, decisions, allowed, "17")

        with self.assertRaises(Refused):
            gate.production_approval(run, [row], designated, "42")
        self.assertEqual(check(run, [row], designated)["mode"], "owner-self")
        other = dict(id=2, type="User")
        self.assertEqual(check(dict(run, actor=other), [row], designated)["mode"], "owner")
        for dispatch, reviews, allowed in (
            (run, [], designated),
            (run, [dict(row, environments=[dict(name="s2-delivery")])], designated),
            (run, [row, dict(row, state="rejected")], designated),
            (run, [row], ["2"]),
            (run, [dict(row, user=dict(OWNER, login="different"))], designated),
            (run, [dict(row, user=dict(OWNER, type="Bot"))], designated),
            (dict(run, repository=dict(owner=other)), [row], designated),
            (dict(run, actor=other), [dict(row, user=other)], designated),
        ):
            with self.assertRaises(Refused):
                check(dispatch, reviews, allowed)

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
        for case in ("valid", "owner", "wrong-run", "different-tag", "moved", "inventory"):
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
        env = dict(GITHUB_REPOSITORY_OWNER_ID="17", TAG="v1.0.0", GITHUB_RUN_ID="456", GITHUB_SHA=base, STAGING_REVIEWER_IDS="1",
                   PROMOTION_REVIEWER_IDS="2", RELEASE_RECORDS_ACCOUNT="fixture", CONTEST_WINDOWS="[]",
                   ACCEPTANCE=json.dumps(evidence))
        run = dict(id=456, actor=dict(id=1), repository=dict(full_name=gate.REPO, owner=OWNER), run_attempt=1, head_sha=base,
                   head_branch="main", path=".github/workflows/promotion-eligibility.yml",
                   event="workflow_dispatch", url="https://api.github.com/repos/example")
        if case == "owner":
            run["actor"] = OWNER
            env["PROMOTION_REVIEWER_IDS"] = env["STAGING_REVIEWER_IDS"] = str(OWNER["id"])
        if case == "wrong-run":
            run["id"] = 789
        calls = [run, dict(commit=dict(sha=base)),
                 [dict(user=OWNER if case == "owner" else dict(id=2, type="User"), state="approved", environments=[dict(name="promotion-eligibility")])],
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
            if case not in ("valid", "owner"):
                with self.assertRaises(Refused):
                    gate.prepare()
                return
            with patch("builtins.print"):
                gate.prepare()
            folder=Path(temp)/"candidate"
            record=json.loads((folder/"promotion.json").read_bytes())
            self.assertEqual(record["approval"], dict(run=456, environment="promotion-eligibility",
                reviewer=OWNER["id"] if case == "owner" else 2,
                mode="owner-self" if case == "owner" else "independent"))
            self.assertEqual(record["desired"],{f:digest((folder/f).read_bytes()) for f in (*FILES,"release.json")})
            self.assertEqual(json.loads((folder/"release.json").read_bytes()),self.release)


if __name__ == "__main__":
    unittest.main()
