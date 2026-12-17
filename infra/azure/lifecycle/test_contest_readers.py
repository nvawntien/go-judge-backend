"""V4 package and reader isolation. No live node or credential access."""
import base64
import copy
import json
import os
from pathlib import Path
import tempfile
import unittest

from node_state import RecoveryRequired
import reader_capabilities
import release_profile as profiles
from release_catalog import unpack_migrations
import test_activation_record as records
import reader_install
import reader_package as package

ROOT = Path(__file__).resolve().parents[3]
SOURCE = "1" * 40


def encode():
    return package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=3)


class ContestReaders(unittest.TestCase):
    def test_versioned_migration_paths(self):
        for version in range(1, 15):
            owners = profiles.owners(version)
            sql = {owner + "/00001_initial.sql": "" for owner in owners}
            files = {owner + suffix: "" for owner in owners
                     for suffix in (".version", ".0.catalog", ".1.catalog")}
            release = dict(contract_version=version, versions=dict.fromkeys(owners, 1),
                           migration_files=sql, migration_package={**files, **sql})
            with self.subTest(version=version), tempfile.TemporaryDirectory() as root:
                unpack_migrations(release, root)
                self.assertEqual((Path(root) / "contest").exists(), version >= 4)
                self.assertEqual((Path(root) / "learning").exists(), version >= 5)
            for path in ("../00001_initial.sql", "contest/../00001_initial.sql",
                         ("contest" if version < 4 else "unknown") + "/00002_extra.sql"):
                bad = copy.deepcopy(release)
                bad["migration_files"][path] = bad["migration_package"][path] = ""
                with tempfile.TemporaryDirectory() as root, self.assertRaises(RecoveryRequired):
                    unpack_migrations(bad, root)

    def check_fallback(self, candidate):
        fixture = records.LocalJournal()
        fixture.setUp()
        self.addCleanup(fixture.doCleanups)
        journal = fixture.journal
        journal.slot = "s2"
        journal.initialize()
        fixture.open()
        fallback = copy.deepcopy(candidate)
        fallback["digest"] = "sha256:" + "e" * 64
        fixture.catalog.load = lambda digest, source: candidate if digest == candidate["digest"] else fallback

        def submit():
            return journal.submit("deploy", candidate["source"], candidate["digest"],
                                  fallback["source"], fallback["digest"], "123", "1", None)

        def refused():
            before = journal.read()
            with self.assertRaises(RecoveryRequired):
                submit()
            self.assertEqual(journal.read(), before)

        refused()  # Even the first v4 deployment needs reviewed fallback history.
        fixture.settings["reviewed_forward_rollback"] = [fallback["digest"]]
        for field in ("migration_files", "migration_package", "versions", "release_format"):
            original = fallback[field]
            fallback[field] = profiles.FORMATS[2] if field == "release_format" else {}
            with self.subTest(field=field):
                refused()
            fallback[field] = original
        contest_version = candidate["versions"]["contest"]
        fallback["versions"]["contest"] -= 1
        refused()
        fallback["versions"]["contest"] = contest_version
        state = journal.read()
        prior = "sha256:" + "f" * 64
        state["last_verified"] = prior
        state["verified_releases"][prior] = dict(versions=dict(candidate["versions"]))
        journal.save(state)
        for item in (candidate, fallback):
            item["release_format"] = profiles.FORMATS[2]
            item["contract_version"] = 3
            item["versions"].pop("contest")
        refused()  # Matching v3 maps cannot erase a retained Contest owner.
        for item in (candidate, fallback):
            item.update(release_format=profiles.FORMATS[3], contract_version=4)
            item["versions"]["contest"] = contest_version - 1
        refused()
        for item in (candidate, fallback):
            item["versions"]["contest"] = contest_version
        state["verified_releases"][prior]["versions"].pop("contest")
        journal.save(state)
        submit()
        op = journal.read()["operation"]
        self.assertEqual(op["expected"]["contract_version"], 4)
        self.assertEqual(op["expected"]["source"], candidate["source"])
        self.assertEqual(op["migration"]["rollback_versions"], candidate["versions"])

    def test_v4_fallback(self):
        self.check_fallback(dict(source=SOURCE, digest="sha256:" + "d" * 64,
                                 contract_version=4, release_format=profiles.FORMATS[3],
                                 versions=dict.fromkeys(profiles.owners(4), 2),
                                 images={}, environments={"s2": dict(workloads={}, digest="fixture")},
                                 migration_files={"contest/00001_initial.sql": "digest"},
                                 migration_package={"contest.2.catalog": "fixture"}))

    @unittest.skipUnless(os.getenv("CONTEST_RECEIPT"), "requires protected PR 250 publication")
    def test_protected_v4_receipt(self):
        from policy import verify_record
        record = json.loads(Path(os.environ["CONTEST_RECEIPT"]).read_text())
        source = "d19b6f56325b098e5aae7dbdf4898e49b45a6dbf"
        self.assertEqual(record["bundle"], "sha256:4617f006b731d25382c4e47de5b5b68ccf37c950c9e4ed6555e104998b0775b9")
        release = verify_record(record, source)
        release.update(digest=record["bundle"], release_format=profiles.FORMATS[3])
        with tempfile.TemporaryDirectory() as tmp:
            unpack_migrations(release, tmp)
            for name, encoded in release["migration_package"].items():
                self.assertEqual((Path(tmp) / name).read_bytes(), base64.b64decode(encoded, validate=True))
            self.assertEqual(len(list(Path(tmp).glob("*/*.sql"))), 23)
        self.check_fallback(release)

    def test_learning_requires_format_four_and_preserves_contest(self):
        raw = package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=4)
        manifest, files = package.decode(raw, package.sha(raw), SOURCE)
        self.assertEqual(manifest["formats"], package.FORMATS_V5)
        self.assertEqual(set(files), set(package.inventory(3)) | {"app/learning-bootstrap.sql"})

    @unittest.skipUnless(os.geteuid() == 0, "isolated root mirror required")
    def test_learning_installer_upgrade(self):
        raw = package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=4)
        for role in ("app", "judge"):
            with self.subTest(role=role), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                (root / "etc/astracode").mkdir(parents=True)
                (root / "etc/astracode/node-role").write_text(role)
                prior = encode()
                reader_install.install(prior, package.sha(prior), SOURCE, role,
                                       root=root, observe=lambda _: None)
                with self.assertRaises(RecoveryRequired):
                    reader_capabilities.require_v5(root=root, role=role)
                reader_install.install(raw, package.sha(raw), SOURCE, role,
                                       root=root, observe=lambda _: None)
                reader_capabilities.require_v4(root=root, role=role)
                reader_capabilities.require_v5(root=root, role=role)
                with self.assertRaises(RecoveryRequired):
                    reader_capabilities.require_v6(root=root, role=role)
                premium = package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=5)
                reader_install.install(premium, package.sha(premium), SOURCE, role,
                                       root=root, observe=lambda _: None)
                reader_capabilities.require_v6(root=root, role=role)

                with self.assertRaises(RecoveryRequired):
                    reader_capabilities.require_v7(root=root, role=role)
                activity = package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=6)
                reader_install.install(activity, package.sha(activity), SOURCE, role,
                                       root=root, observe=lambda _: None)
                reader_capabilities.require_v7(root=root, role=role)
                with self.assertRaises(RecoveryRequired):
                    reader_capabilities.require_v8(root=root, role=role)
                social = package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=7)
                reader_install.install(social, package.sha(social), SOURCE, role,
                                       root=root, observe=lambda _: None)
                reader_capabilities.require_v8(root=root, role=role)
                reader_capabilities.require_v6(root=root, role=role)

                with self.assertRaises(RecoveryRequired):
                    reader_capabilities.require_v9(root=root, role=role)
                community = package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=8)
                reader_install.install(community, package.sha(community), SOURCE, role,
                                       root=root, observe=lambda _: None)
                reader_capabilities.require_v9(root=root, role=role)
                reader_capabilities.require_v8(root=root, role=role)

                with self.assertRaises(RecoveryRequired):
                    reader_capabilities.require_v10(root=root, role=role)
                reference = package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=9)
                reader_install.install(reference, package.sha(reference), SOURCE, role,
                                       root=root, observe=lambda _: None)
                reader_capabilities.require_v10(root=root, role=role)
                reader_capabilities.require_v9(root=root, role=role)

                with self.assertRaises(RecoveryRequired):
                    reader_capabilities.require_v11(root=root, role=role)
                template = package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=10)
                reader_install.install(template, package.sha(template), SOURCE, role,
                                       root=root, observe=lambda _: None)
                reader_capabilities.require_v11(root=root, role=role)
                reader_capabilities.require_v10(root=root, role=role)
                with self.assertRaises(RecoveryRequired):
                    reader_capabilities.require_v12(root=root, role=role)
                notices = package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=11)
                reader_install.install(notices, package.sha(notices), SOURCE, role,
                                       root=root, observe=lambda _: None)
                reader_capabilities.require_v12(root=root, role=role)
                reader_capabilities.require_v11(root=root, role=role)
                with self.assertRaises(RecoveryRequired):
                    reader_capabilities.require_v13(root=root, role=role)
                analytics = package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=12)
                reader_install.install(analytics, package.sha(analytics), SOURCE, role,
                                       root=root, observe=lambda _: None)
                reader_capabilities.require_v13(root=root, role=role)
                reader_capabilities.require_v12(root=root, role=role)

                with self.assertRaises(RecoveryRequired):
                    reader_capabilities.require_v14(root=root, role=role)
                design = package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=13)
                reader_install.install(design, package.sha(design), SOURCE, role,
                                       root=root, observe=lambda _: None)
                reader_capabilities.require_v14(root=root, role=role)
                reader_capabilities.require_v13(root=root, role=role)

    def test_reference_requires_new_reader(self):
        def old_reader(path):
            data = (ROOT / path).read_bytes()
            return data.replace(b'def require_v10(', b'def unsupported(')
        with self.assertRaisesRegex(ValueError, 'v10 readers missing'):
            package.encode(SOURCE, old_reader, format=9)

    def test_community_requires_new_reader(self):
        def old_reader(path):
            data = (ROOT / path).read_bytes()
            return data.replace(b'def require_v9(', b'def unsupported(')
        with self.assertRaisesRegex(ValueError, 'v9 readers missing'):
            package.encode(SOURCE, old_reader, format=8)

    def test_activity_requires_new_reader(self):
        def old_reader(path):
            data = (ROOT / path).read_bytes()
            return data.replace(b'def require_v7(', b'def unsupported(')
        with self.assertRaisesRegex(ValueError, 'v7 readers missing'):
            package.encode(SOURCE, old_reader, format=6)

    def test_social_requires_new_reader(self):
        def old_reader(path):
            data = (ROOT / path).read_bytes()
            return data.replace(b'def require_v8(', b'def unsupported(')
        with self.assertRaisesRegex(ValueError, 'v8 readers missing'):
            package.encode(SOURCE, old_reader, format=7)

    def test_premium_requires_new_capabilities_without_more_files(self):
        raw = package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=5)
        manifest, files = package.decode(raw, package.sha(raw), SOURCE)
        self.assertEqual(manifest["formats"], package.FORMATS_V6)
        self.assertEqual(set(files), set(package.inventory(4)))
        def old_reader(path):
            data = (ROOT / path).read_bytes()
            return data.replace(b'def require_v6(', b'def unsupported(')
        with self.assertRaisesRegex(ValueError, 'v6 readers missing'):
            package.encode(SOURCE, old_reader, format=5)

    def test_v4_exact_inventory(self):
        raw = encode()
        manifest, files = package.decode(raw, package.sha(raw), SOURCE)
        self.assertEqual(manifest["formats"], package.FORMATS_V4)
        self.assertEqual(set(files), set(package.inventory(2)) | {"app/contest-bootstrap.sql"})
        self.assertEqual(raw, encode())
        self.assertEqual(files["node/release_profile.py"], files["app/release_profile.py"])
        with self.assertRaises(ValueError):
            package.decode(raw, package.sha(raw), "2" * 40)

    def test_v3_cannot_be_relabelled(self):
        def read(path):
            if path.endswith("reader_capabilities.py"):
                return b"def require_v3(): pass"
            return (ROOT / path).read_bytes()

        with self.assertRaises(ValueError):
            package.encode(SOURCE, read, format=3)

    @unittest.skipUnless(os.geteuid() == 0, "isolated root mirror required")
    def test_both_roles_upgrade_and_detect_tampering(self):
        prior = (ROOT / "docs/evidence/m0-14-delivery-recovery/host-readers.tar").read_bytes()
        raw = encode()
        for role in ("app", "judge"):
            with self.subTest(role=role), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                (root / "etc/astracode").mkdir(parents=True)
                (root / "etc/astracode/node-role").write_text(role)
                reader_install.install(prior, package.sha(prior), "1a8bebcc5e8214e9a048244e06bdd44ccfe9d307",
                                       role, root=root, observe=lambda _: None)
                with self.assertRaises(RecoveryRequired):
                    reader_capabilities.require_v4(root=root, role=role)
                reader_install.install(raw, package.sha(raw), SOURCE, role,
                                       root=root, observe=lambda _: None)
                value = reader_capabilities.require_v4(root=root, role=role)
                self.assertEqual(value["package_sha256"], package.sha(raw))
                (root / package.PREFIX / "release_profile.py").write_text("changed")
                with self.assertRaises(RecoveryRequired):
                    reader_capabilities.require_v4(root=root, role=role)


if __name__ == "__main__":
    unittest.main()
