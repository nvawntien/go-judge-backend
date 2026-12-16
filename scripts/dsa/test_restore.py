import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import bundle
from pack import digest


class Restore(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.base = Path(folder.name)
        self.tar = self.base / "candidate.tar"
        self.target = self.base / "clean"
        (self.base / "sample.md").write_bytes(b"sample")
        self.sha = bundle.build(self.base, self.tar, {"sample.md": digest(b"sample")})

    def test_verify_before_restore_and_preserve_existing_ledger(self):
        with patch("release_check.check") as check:
            with self.assertRaisesRegex(ValueError, "outer digest"):
                bundle.restore(self.tar, "0" * 64, self.target)
            self.assertFalse(self.target.exists())
            check.assert_not_called()
            self.assertEqual(bundle.restore(self.tar, self.sha, self.target), 1)
            check.assert_called_once()
            payload = self.target / "payload"
            self.assertEqual((payload / "sample.md").read_bytes(), b"sample")
            ledger = payload / "ledger.json"
            ledger.write_bytes(b"preserve")
            with self.assertRaises(FileExistsError):
                bundle.restore(self.tar, self.sha, self.target)
            self.assertEqual(ledger.read_bytes(), b"preserve")

    def test_incomplete_release_leaves_no_payload(self):
        with self.assertRaises(FileNotFoundError):
            bundle.restore(self.tar, self.sha, self.target)
        self.assertFalse(self.target.exists())

    def test_refuse_shared_parent(self):
        self.base.chmod(0o755)
        with self.assertRaisesRegex(ValueError, "private parent"):
            bundle.restore(self.tar, self.sha, self.target)
        self.assertFalse(self.target.exists())
