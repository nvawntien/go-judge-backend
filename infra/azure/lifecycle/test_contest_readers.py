"""V4 package and reader isolation. No live node or credential access."""
import os
from pathlib import Path
import tempfile
import unittest

from node_state import RecoveryRequired
import reader_capabilities
import reader_install
import reader_package as package

ROOT = Path(__file__).resolve().parents[3]
SOURCE = "1" * 40


def encode():
    return package.encode(SOURCE, lambda path: (ROOT / path).read_bytes(), format=3)


class ContestReaders(unittest.TestCase):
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
