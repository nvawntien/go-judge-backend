"""Exercise the canonical assembler without any registry or environment access."""

import copy
import hashlib
from pathlib import Path
import shutil
import tempfile
import unittest
from unittest.mock import patch

import yaml

import build
import contest_candidate
import gitops
import policy


class ContestPublication(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.sha = "a" * 40
        cls.ci = dict(contract_version=4, source=cls.sha, run="1", attempt="1",
                      repository="fixture/repo", checks=dict.fromkeys(build.profiles.checks(4), "success"),
                      run_url="https://github.com/fixture/repo/actions/runs/1/attempts/1")
        tmp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(tmp.cleanup)
        cls.package = package = Path(tmp.name)
        (package / "release.version").write_text("4\n")
        for owner, version in policy.V4_VERSIONS.items():
            (package / owner).mkdir()
            (package / (owner + ".version")).write_text(f"{version}\n")
            for i in range(version + 1):
                (package / f"{owner}.{i}.catalog").write_text("b" * 64 + "\n")
            migrations = build.ROOT / "services" / owner / "migrations"
            for path in migrations.rglob("*.sql"):
                shutil.copyfile(path, package / owner / path.name)
        (package / "sha256sums").write_text("".join(
            f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.relative_to(package)}\n"
            for p in sorted(package.glob("*/*.sql"))))
        cls.plan = contest_candidate.build_plan(build.ROOT, build.DOCKERFILES)
        images = {name: "ghcr.io/fixture/" + name + "@" + policy.digest(name.encode())
                  for name in cls.plan}
        cls.record = build.assemble(build.ROOT, "canonical", cls.ci,
                                    dict(source=cls.sha, base="develop", pull_request=1),
                                    cls.sha, images, package)
        cls.payload = policy.verify_record(cls.record, cls.sha)

    def test_standard_build_and_s2_only_configuration(self):
        self.assertEqual(self.plan["contest-service"]["extra_args"], ["--build-arg", "CONTEST_BUILD_TAGS="])
        self.assertEqual(self.plan["migrate"]["extra_args"], ["--build-arg", "RELEASE_PROFILE=4"])
        self.assertIn("NEXT_PUBLIC_NOTIFICATION_REVIEW_DETAILS=true", self.plan["website"]["extra_args"])
        self.assertEqual(set(self.payload["images"]), build.profiles.images(4))
        self.assertIn("notification/00006_inapp_admission.sql", self.payload["migration_files"])
        env = self.payload["environments"]
        self.assertIn("contest-service", env["s2"]["workloads"])
        self.assertNotIn("contest-service", env["s3"]["workloads"])
        gateway = env["s2"]["files"]["envoy"]["envoy.yaml"]
        for marker in ("sha-" + self.sha, "contest-service", "content-reviews"):
            self.assertIn(marker, gateway)

    def test_publication_cannot_select_staging(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(gitops, "latest_source", return_value=self.sha):
            self.assertFalse(gitops.select(Path(tmp), self.record, self.sha))
            self.assertEqual(list(Path(tmp).iterdir()), [])

    def test_reject_mixed_or_incomplete_receipts(self):
        with self.assertRaises(policy.Refused):
            policy.envelope(self.payload, policy.ARTIFACT_V3)
        for path in (("ci", "contract_version"), ("ci", "checks", "notification-contracts"),
                     ("images", "contest-service"), ("versions", "contest"),
                     ("migration_files", "notification/00006_inapp_admission.sql")):
            with self.subTest(path=path), self.assertRaises(policy.Refused):
                payload = copy.deepcopy(self.payload)
                target = payload
                for field in path[:-1]:
                    target = target[field]
                del target[path[-1]]
                policy.envelope(payload, policy.ARTIFACT_V4)

    def test_learning_can_resolve_only_cluster_dns(self):
        component = build.ROOT / "infra/kubernetes/components/learning/network.yaml"
        policy, = [item for item in yaml.safe_load_all(component.read_text())
                   if item["metadata"]["name"] == "learning-learning-service"]
        rules = policy["spec"]["egress"]
        dns, = [rule for rule in rules if any(port["port"] == 53 for port in rule["ports"])]
        self.assertEqual(dns["to"], [{
            "namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "kube-system"}},
            "podSelector": {"matchLabels": {"k8s-app": "kube-dns"}},
        }])
        self.assertCountEqual(dns["ports"], [{"port": 53, "protocol": p} for p in ("UDP", "TCP")])
        self.assertEqual(len(rules), 6)
        for rule in rules:
            self.assertTrue(rule["to"])
            for peer in rule["to"]:
                self.assertTrue(peer["podSelector"]["matchLabels"])

    def test_learning_inventory_and_held_selection(self):
        self.check_practice_publication(5, policy.V5_VERSIONS)

    def test_activity_inventory_and_held_selection(self):
        self.check_practice_publication(7, policy.V7_VERSIONS)

    def test_premium_inventory_and_held_selection(self):
        self.check_practice_publication(6, policy.V6_VERSIONS)

    def test_social_publication(self):
        self.check_practice_publication(8, policy.V8_VERSIONS)

    def test_design_publication_and_hold(self):
        self.check_practice_publication(14, policy.V14_VERSIONS)

    def test_analytics_publication_and_hold(self):
        self.check_practice_publication(13, policy.V13_VERSIONS)

    def test_dashboard_publication_and_hold(self):
        self.check_practice_publication(12, policy.V12_VERSIONS)

    def test_template_publication_and_hold(self):
        self.check_practice_publication(11, policy.V11_VERSIONS)

    def test_reference_publication_and_hold(self):
        self.check_practice_publication(10, policy.V10_VERSIONS)

    def test_community_publication_and_hold(self):
        self.check_practice_publication(9, policy.V9_VERSIONS)

    def check_practice_publication(self, profile, versions):
        with tempfile.TemporaryDirectory() as tmp:
            package = shutil.copytree(self.package, Path(tmp) / "package")
            (package / "release.version").write_text(f"{profile}\n")
            for owner in versions if profile >= 8 else ("learning", "problem", "submission"):
                version = versions[owner]
                (package / owner).mkdir(exist_ok=True)
                (package / (owner + ".version")).write_text(f"{version}\n")
                for i in range(version + 1):
                    (package / f"{owner}.{i}.catalog").write_text("a" * 64 + "\n")
                source = build.ROOT / "services" / owner
                directories = ["migrations", "migrations-learning"]
                if profile >= 8 and owner in ("auth", "contest", "notification"):
                    directories.append("migrations-focus" if owner == "contest" else "migrations-social")
                if profile in (7, 8, 9, 10, 11, 12, 13, 14) and owner in ("problem", "learning"):
                    directories.append("migrations-gamification")
                if profile in (6, 7, 8, 9, 10, 11, 12, 13, 14) and owner in ("problem", "submission"):
                    directories.append("migrations-premium")
                if profile >= 12 and owner in ("auth", "notification"):
                    directories.append("migrations-notices")
                if profile == 14 and owner in ("learning", "notification"):
                    directories.append("migrations-design")
                    if owner == "notification":
                        directories.append("migrations-premium-mail")
                if profile >= 13 and owner == "auth":
                    directories.append("migrations-signup")
                if profile >= 11 and owner == "problem":
                    directories.append("migrations-template")
                if profile >= 10 and owner == "problem":
                    directories.append("migrations-reference")
                if profile in (9, 10, 11, 12, 13, 14) and owner == "notification":
                    directories.append("migrations-community")
                for directory in directories:
                    for path in (source / directory).glob("*.sql"):
                        shutil.copyfile(path, package / owner / path.name)
            (package / "sha256sums").write_text("".join(
                f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.relative_to(package)}\n"
                for p in sorted(package.glob("*/*.sql"))))
            plan = contest_candidate.build_plan(build.ROOT, build.DOCKERFILES, profile)
            self.assertEqual(plan["migrate"]["extra_args"], ["--build-arg", f"RELEASE_PROFILE={profile}"])
            images = {name: "ghcr.io/fixture/" + name + "@" + policy.digest(name.encode()) for name in plan}
            record = build.assemble(build.ROOT, "canonical", dict(self.ci, contract_version=profile),
                                    dict(source=self.sha, base="develop", pull_request=1), self.sha, images, package)
            payload = policy.verify_record(record, self.sha)
            self.assertEqual(payload["versions"], versions)
            self.assertEqual(set(payload["images"]), build.profiles.images(profile))
            self.assertIn("learning-service", payload["environments"]["s2"]["files"]["envoy"]["envoy.yaml"])
            self.assertNotIn("learning-service", payload["environments"]["s3"]["workloads"])
            with self.assertRaises(policy.Refused):
                policy.envelope(payload, policy.ARTIFACT_V4)
            with patch.object(gitops, "latest_source", return_value=self.sha):
                self.assertFalse(gitops.select(Path(tmp), record, self.sha))

            self.assertEqual("NEXT_PUBLIC_FOLLOW_ENABLED=true" in plan["website"]["extra_args"], profile >= 8)
            gateway = payload["environments"]["s2"]["files"]["envoy"]["envoy.yaml"]
            for audience in ("", "me/"):
                for metric in ("elo", "xp", "solved"):
                    self.assertEqual(f"/api/v1/{audience}leaderboards/{metric}" in gateway, profile >= 8)
            self.assertEqual("discussion-service" in gateway, profile >= 9)
            self.assertEqual("/api/v1/moderation/interview-reviews" in gateway, profile >= 10)
            self.assertNotIn("discussion-service", payload["environments"]["s3"]["workloads"])
            self.assertEqual("NEXT_PUBLIC_CPP_TEMPLATE=true" in plan["website"]["extra_args"], profile >= 11)
            self.assertEqual("NEXT_PUBLIC_ADMIN_DASHBOARD=true" in plan["website"]["extra_args"], profile >= 12)
            self.assertEqual("/api/v1/admin/kpi/auth" in gateway, profile >= 12)
            self.assertEqual("NEXT_PUBLIC_ACTIVITY_REPORT=true" in plan["website"]["extra_args"], profile >= 13)
            self.assertEqual("/api/v1/admin/kpi/activity" in gateway, profile >= 13)
            self.assertEqual("/api/v1/me/learning/designs" in gateway, profile == 14)
            if profile == 14:
                self.assertEqual(versions, dict(policy.V13_VERSIONS, learning=4, notification=11))
                with self.assertRaises(policy.Refused):
                    policy.envelope(payload, policy.ARTIFACT_V13)
                return
            if profile == 13:
                self.assertEqual(versions, dict(policy.V12_VERSIONS, auth=8, analytics=1))
                with self.assertRaises(policy.Refused):
                    policy.envelope(payload, policy.ARTIFACT_V12)
                return
            if profile == 12:
                self.assertEqual(versions, dict(policy.V11_VERSIONS, auth=7, notification=9))
                with self.assertRaises(policy.Refused):
                    policy.envelope(payload, policy.ARTIFACT_V11)
                return
            if profile == 11:
                self.assertEqual(versions, dict(policy.V10_VERSIONS, problem=15))
                self.assertIn("NEXT_PUBLIC_CODING_REFERENCE=true", plan["website"]["extra_args"])
                with self.assertRaises(policy.Refused):
                    policy.envelope(payload, policy.ARTIFACT_V10)
                return
            if profile == 10:
                self.assertEqual(versions, dict(policy.V9_VERSIONS, problem=14))
                self.assertIn("NEXT_PUBLIC_CODING_REFERENCE=true", plan["website"]["extra_args"])
                with self.assertRaises(policy.Refused):
                    policy.envelope(payload, policy.ARTIFACT_V9)
                return
            if profile == 9:
                self.assertEqual(versions, dict(policy.V8_VERSIONS, notification=8, discussion=1))
                self.assertIn("discussion-service", payload["images"])
                with self.assertRaises(policy.Refused):
                    policy.envelope(payload, policy.ARTIFACT_V8)
                return
            if profile == 8:
                self.assertEqual(versions, dict(policy.V7_VERSIONS, auth=5, notification=7, contest=3))
                with self.assertRaises(policy.Refused):
                    policy.envelope(payload, policy.ARTIFACT_V7)
                return
            if profile == 7:
                self.assertEqual(versions, dict(policy.V6_VERSIONS, problem=13, learning=3))
                with self.assertRaises(policy.Refused):
                    policy.envelope(payload, policy.ARTIFACT_V6)
                return
            if profile == 6:
                self.assertEqual(versions, dict(policy.V5_VERSIONS, problem=12, submission=4))
                with self.assertRaises(policy.Refused):
                    policy.envelope(payload, policy.ARTIFACT_V5)
                return
            # A future profile cannot silently extend a verified v5 bundle.
            candidate = build.ROOT / "services/submission/migrations-premium/00004_practice_tracks.sql"
            shutil.copyfile(candidate, package / "submission" / candidate.name)
            with self.assertRaisesRegex(ValueError, "unexpected migration package entries"):
                contest_candidate.publication_inputs(package, profile=5)

    def test_changed_sql_cannot_be_published(self):
        with tempfile.TemporaryDirectory() as tmp:
            package = shutil.copytree(self.package, Path(tmp) / "package")
            (package / "notification/00006_inapp_admission.sql").write_text("SELECT 1;")
            with self.assertRaisesRegex(RuntimeError, "migration file differs"):
                contest_candidate.publication_inputs(package)


if __name__ == "__main__":
    unittest.main()
