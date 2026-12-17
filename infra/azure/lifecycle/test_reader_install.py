"""Actual protected file operations in an isolated root mirror; services are fixtures."""
import io
import json
import os
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

import reader_install as installer
import reader_package as package

ROOT = Path(__file__).resolve().parents[3]
SOURCE = '1' * 40


@unittest.skipUnless(os.geteuid() == 0, 'protected native filesystem fixture runs as container root')
class Installation(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(); self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        (self.root/'etc/astracode').mkdir(parents=True)
        self.raw = package.encode(SOURCE, lambda name: (ROOT/name).read_bytes())
        self.sha = package.sha(self.raw)
        self.calls = []

    def install(self, role='app', checkpoint=lambda step: None):
        return installer.install(self.raw, self.sha, SOURCE, role, root=self.root,
                                 observe=self.calls.append, checkpoint=checkpoint)

    def role(self, value):
        (self.root/'etc/astracode/node-role').write_text(value)

    def test_roles_exact_hashes_idempotency_and_unrelated_state_preserved(self):
        for role in ['app', 'judge']:
            with self.subTest(role=role):
                self.role(role)
                sentinel=self.root/'etc/astracode/executor-and-schemas.json'
                sentinel.write_text('unchanged executor and schema fixture')
                before=sentinel.read_bytes()
                if (self.root/package.CAP).exists():
                    # Each role is a separate host, never mutate one host's role.
                    self.setUp();self.role(role);sentinel=self.root/'etc/astracode/executor-and-schemas.json';sentinel.write_bytes(before)
                first=self.install(role)
                timestamps={name:(self.root/name).stat().st_mtime_ns for name in first['files']}
                self.assertEqual(self.install(role),first)
                self.assertEqual(timestamps,{name:(self.root/name).stat().st_mtime_ns for name in first['files']})
                self.assertEqual(sentinel.read_bytes(),before)
                self.assertEqual(package.capability(self.root,role)['formats'],package.FORMATS_V3)

    def test_restrictive_umask_keeps_public_readers_traversable_and_private_files_private(self):
        self.role('app')
        private = self.root/'etc/astracode/private-fixture'
        private.write_text('synthetic private settings');private.chmod(0o600)
        previous = os.umask(0o077)
        try:
            value = self.install()
            sentinel = self.root/'private-after-install'
            sentinel.write_text('synthetic')
            self.assertEqual(sentinel.stat().st_mode & 0o777,0o600)
        finally:
            os.umask(previous)
        directories = [self.root/package.PREFIX,
                       *(self.root/package.PREFIX/(group+'-'+self.sha) for group in ['app','node']),
                       *(self.root/('etc/systemd/system/'+unit+'.service.d') for unit in package.SERVICES['app'])]
        for directory in directories:
            for path in [directory,*directory.parents]:
                if path==self.root:break
                self.assertEqual(path.stat().st_mode & 0o777,0o755,str(path))
        self.assertEqual(private.stat().st_mode & 0o777,0o600)
        self.assertEqual(private.read_text(),'synthetic private settings')
        self.assertEqual(package.capability(self.root,'app'),value)

    def test_same_package_repairs_only_known_public_directory_modes(self):
        self.role('app');value=self.install()
        generation=self.root/package.PREFIX/('app-'+self.sha)
        guard=self.root/'etc/systemd/system/astra-poller.service.d'
        generation.chmod(0o700);guard.chmod(0o700)
        before={name:(self.root/name).read_bytes() for name in value['files']}
        self.assertEqual(self.install(),value)
        self.assertEqual(generation.stat().st_mode & 0o777,0o755)
        self.assertEqual(guard.stat().st_mode & 0o777,0o755)
        self.assertEqual(before,{name:(self.root/name).read_bytes() for name in before})
        generation.chmod(0o700)
        unexpected=generation/'unexpected-private-file';unexpected.write_text('synthetic');unexpected.chmod(0o600)
        with self.assertRaises(ValueError):self.install()
        self.assertEqual(generation.stat().st_mode & 0o777,0o700)

    def test_interruptions_close_admission_and_resume_exact_package(self):
        self.role('app')
        for stage in ['admission-closed','generations-written','node-readers-written','capability-written']:
            with self.subTest(stage=stage):
                def stop(step):
                    if step==stage:raise RuntimeError('fixture interruption')
                with self.assertRaises(RuntimeError):self.install(checkpoint=stop)
                self.assertTrue((self.root/package.PENDING).exists())
                with self.assertRaises(ValueError):package.capability(self.root)
                for service in package.SERVICES['app']:
                    self.assertEqual((self.root/('etc/systemd/system/'+service+'.service.d/20-reader-maintenance.conf')).read_text(),package.GUARD)
                other=package.encode('2'*40,lambda name:(ROOT/name).read_bytes())
                with self.assertRaises(ValueError):installer.install(other,package.sha(other),'2'*40,'app',root=self.root,observe=self.calls.append)
                self.install()
                # Remove only capability to exercise the next interrupted reinstall.
                (self.root/package.CAP).unlink()

    def test_wrong_hash_source_role_and_unknown_entry_do_not_mutate_readers(self):
        self.role('app')
        for raw,sha,source,role in [(self.raw,'0'*64,SOURCE,'app'),(self.raw,self.sha,'2'*40,'app'),(self.raw,self.sha,SOURCE,'judge')]:
            with self.assertRaises(ValueError):installer.install(raw,sha,source,role,root=self.root,observe=self.calls.append)
        self.assertFalse((self.root/package.PENDING).exists())
        self.assertFalse((self.root/package.PREFIX).exists())
        manifest,files=package.decode(self.raw,self.sha,SOURCE)
        for name,kind in [('../escape',tarfile.REGTYPE),('app/authority.py',tarfile.SYMTYPE)]:
            out=io.BytesIO()
            with tarfile.open(fileobj=out,mode='w') as archive:
                info=tarfile.TarInfo(name);info.type=kind;archive.addfile(info)
            bad=out.getvalue()
            with self.assertRaises(ValueError):package.decode(bad,package.sha(bad),SOURCE)
        with self.assertRaises(ValueError):package.manifest_check(dict(manifest,formats=package.FORMATS[:1]))

    @unittest.skipUnless(os.environ.get('M014_READER_CONTAINER') == '1', 'disposable container only')
    def test_legacy_installer_refuses_reader_downgrade_before_mutation(self):
        import subprocess
        directory=Path('/etc/astracode')
        self.assertTrue(Path('/.dockerenv').exists())
        self.assertEqual(list(directory.iterdir()),[])
        for leaf in ['reader-capabilities.json','reader-installation.pending']:
            path=directory/leaf
            path.symlink_to('/fixture-deliberately-missing')
            try:
                result=subprocess.run(['bash',str(ROOT/'infra/azure/lifecycle/install-platform.sh')],capture_output=True,text=True)
                self.assertEqual(result.returncode,1)
                self.assertIn('hash-bound reader installer',result.stderr)
                self.assertTrue(path.is_symlink())
            finally:path.unlink()

    def test_owning_activation_record_and_extracted_runtime_remain_quiescent(self):
        record=self.root/'activation.json';record.write_text(json.dumps(dict(in_flight=None,clean_drain=False)));record.chmod(0o600)
        before=record.read_bytes();installer.idle_record(record,0);self.assertEqual(record.read_bytes(),before)
        for value in [{},dict(in_flight='interrupted-migration')]:
            record.write_text(json.dumps(value))
            with self.assertRaises(ValueError):installer.idle_record(record,0)
        for executable in ['/var/lib/rancher/k3s/data/fixture/bin/k3s-server','/var/lib/rancher/k3s/data/fixture/bin/containerd','/usr/local/libexec/astra/launch-guard']:
            with patch('reader_install.subprocess.check_output',return_value='LoadState=loaded\nActiveState=inactive\n'),patch.object(Path,'iterdir',return_value=iter([Path('/proc/42')])),patch('reader_install.os.readlink',return_value=executable),patch.object(Path,'exists',return_value=False):
                with self.assertRaises(ValueError):installer.quiescent('judge')

    def test_corruption_symlink_and_inactive_service_requirement(self):
        self.role('app');value=self.install()
        path=self.root/next(iter(value['files']))
        path.chmod(0o644);path.write_bytes(b'corrupt')
        with self.assertRaises(ValueError):package.capability(self.root)
        with self.assertRaises(ValueError):self.install()
        with patch('reader_install.subprocess.check_output',return_value='LoadState=loaded\nActiveState=active\n'):
            with self.assertRaises(ValueError):installer.quiescent('app')
        (self.root/package.CAP).unlink();(self.root/package.CAP).symlink_to('/does-not-exist')
        with self.assertRaises(ValueError):package.capability(self.root)


if __name__=='__main__':unittest.main()
