"""Cold-boot storage lock preparation using temporary directories only."""
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import telemetry_storage as storage


@unittest.skipUnless(os.geteuid()==0,'root-owned filesystem mirror in an isolated user namespace')
class RuntimeDirectory(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory();self.addCleanup(self.tmp.cleanup)
        self.root=Path(self.tmp.name);self.runtime=self.root/'astracode'
        self.addCleanup(patch.stopall)
        patch.object(storage,'RUNTIME',self.runtime,create=True).start()
        opened=os.open
        def in_fixture(path,*args,**kwargs):
            self.assertTrue(Path(path).is_relative_to(self.root),'lock escaped temporary fixture')
            return opened(path,*args,**kwargs)
        patch.object(storage.os,'open',side_effect=in_fixture).start()

    def test_cold_boot_prepares_lock_parent_before_any_k3s_epoch_without_global_umask_change(self):
        previous=os.umask(0o077)
        try:
            with storage.locked():
                self.assertEqual(self.runtime.stat().st_mode & 0o777,0o755)
                self.assertEqual((self.runtime/'telemetry-storage.lock').stat().st_mode & 0o777,0o600)
                self.assertFalse((self.runtime/'epoch').exists())
            sentinel=self.root/'private-after-lock';sentinel.write_text('synthetic')
            self.assertEqual(sentinel.stat().st_mode & 0o777,0o600)
        finally:os.umask(previous)
        epoch=self.runtime/'epoch';epoch.write_text('existing epoch');before=epoch.read_bytes()
        with storage.locked():pass
        self.assertEqual(epoch.read_bytes(),before)

    def test_untrusted_or_symlink_runtime_parent_fails_closed(self):
        self.runtime.mkdir();self.runtime.chmod(0o777)
        with self.assertRaises(ValueError):
            with storage.locked():pass
        self.assertFalse((self.runtime/'telemetry-storage.lock').exists())
        self.runtime.rmdir();outside=self.root/'outside';outside.mkdir();self.runtime.symlink_to(outside)
        with self.assertRaises(ValueError):
            with storage.locked():pass
        self.assertEqual(list(outside.iterdir()),[])


if __name__=='__main__':unittest.main()
