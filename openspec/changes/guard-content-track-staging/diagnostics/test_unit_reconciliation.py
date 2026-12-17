"""Real temporary filesystem tests in a disposable root container, no host install."""
import graphlib
import json
import os
from pathlib import Path
import stat
import tempfile
import unittest
from unittest.mock import patch

import unit_reconciliation as m


class FileTransactionTests(unittest.TestCase):
    def setUp(self):
        if os.geteuid() != 0:raise RuntimeError('run this suite in the documented disposable root container')
        self.temp = tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base = Path(self.temp.name);self.units = self.base/'units';self.units.mkdir()
        repo = Path(__file__).resolve().parents[4]
        template = (repo/'infra/azure/cloud-init/astra-k3s.service.tftpl').read_text();lines=[];take=True
        for line in template.splitlines(True):
            if line.startswith('%{ if node == "app"'):take=True;continue
            if line.startswith('%{ endif'):take=True;continue
            if take:lines.append(line)
        current = ''.join(lines).replace('${node}','app').replace('${mode}','server')
        firewall = (repo/'infra/azure/cloud-init/astra-host-firewall.service').read_text()
        for name,data in [('astra-k3s.service',current),('astra-host-firewall.service',firewall)]:
            p=self.units/name;p.write_text(data.replace('After=network-online.target','After=cloud-final.service network-online.target'));p.chmod(0o644)
        self.files=m.UnitFiles('app','a'*32,self.units,self.base/'backups');self.plan='b'*64

    def test_exact_staging_backups_and_atomic_replacements(self):
        old={n:(self.units/n).read_bytes() for n in self.files.expected}
        staged=self.files.stage(self.plan);self.assertEqual(staged['status'],'staged')
        for n in old:
            self.assertEqual((self.units/n).read_bytes(),old[n]);self.assertEqual((self.files.backup/n).read_bytes(),old[n]);self.assertEqual(stat.S_IMODE((self.files.backup/n).stat().st_mode),0o600)
        done=self.files.install(self.plan);self.assertEqual(done['status'],'installed');self.files.verify(new=True)
        for n in old:self.assertEqual((self.units/n).read_bytes(),old[n].replace(b'After=cloud-final.service ',b'After='))

    def test_wrong_hash_mode_and_symlink_stop_before_backups(self):
        n=self.units/'astra-k3s.service';old=n.read_bytes();n.write_bytes(old+b'\n')
        with self.assertRaises(ValueError):self.files.stage(self.plan)
        self.assertFalse(self.files.backup.exists());n.write_bytes(old);n.chmod(0o600)
        with self.assertRaises(ValueError):self.files.stage(self.plan)
        n.chmod(0o644);n.unlink();outside=self.base/'outside';outside.write_bytes(old);n.symlink_to(outside)
        with self.assertRaises(ValueError):self.files.stage(self.plan)
        self.assertEqual(outside.read_bytes(),old)

    def test_staged_tampering_and_duplicate_nonce_never_retry(self):
        self.files.stage(self.plan)
        with self.assertRaises(FileExistsError):self.files.stage(self.plan)
        stage=self.units/('.astra-k3s.service.'+'a'*32+'.stage');stage.write_bytes(b'altered')
        with self.assertRaises(ValueError):self.files.install(self.plan)
        self.files.verify()

    def test_interrupted_second_replace_keeps_exact_partial_state_no_rollback(self):
        self.files.stage(self.plan);real=m.os.replace
        def fail(source,target):
            if str(source).endswith('.stage') and Path(target).name=='astra-host-firewall.service':raise OSError('synthetic interruption')
            return real(source,target)
        with patch.object(m.os,'replace',side_effect=fail):
            with self.assertRaises(OSError):self.files.install(self.plan)
        state=self.files.load();self.assertEqual(state['status'],'partial');self.assertEqual(state['files']['astra-k3s.service']['state'],'installed');self.assertEqual(state['files']['astra-host-firewall.service']['state'],'replace-intent')
        self.assertEqual(m.digest((self.units/'astra-k3s.service').read_bytes()),self.files.expected['astra-k3s.service'][1])
        self.assertEqual(m.digest((self.units/'astra-host-firewall.service').read_bytes()),self.files.expected['astra-host-firewall.service'][0])
        for name in self.files.expected:self.assertEqual(m.digest((self.files.backup/name).read_bytes()),self.files.expected[name][0])
        with self.assertRaises(ValueError):self.files.install(self.plan)

    def test_wrong_plan_or_changed_legacy_bytes_blocks_install(self):
        self.files.stage(self.plan)
        with self.assertRaises(ValueError):self.files.install('c'*64)
        (self.units/'astra-host-firewall.service').write_bytes(b'changed concurrently')
        with self.assertRaises(ValueError):self.files.install(self.plan)

    def test_restrictive_umask_still_creates_exact_staged_mode(self):
        old=os.umask(0o077)
        try:self.files.stage(self.plan);self.files.install(self.plan)
        finally:os.umask(old)
        self.files.verify(new=True)


class FullOrderingTests(unittest.TestCase):
    def test_real_target_edge_inclusion_exposes_old_cycle(self):
        units={'astra-k3s.service':{'After':'astra-host-firewall.service cloud-final.service','Before':'multi-user.target'},'astra-host-firewall.service':{'After':'cloud-final.service'},'cloud-final.service':{'After':'multi-user.target'}}
        with self.assertRaises(graphlib.CycleError):m.ordering_projection(units)
        units['astra-k3s.service']['After']='astra-host-firewall.service';units['astra-host-firewall.service']['After']=''
        self.assertTrue(m.ordering_projection(units))

    def test_guest_command_surface_excludes_restart_and_manual_gate_helpers(self):
        import ast
        tree=ast.parse(Path(m.__file__).read_text());verbs=[]
        for n in ast.walk(tree):
            if isinstance(n,ast.List):
                words=[x.value for x in n.elts if isinstance(x,ast.Constant) and isinstance(x.value,str)]
                if words and words[0]=='systemctl':verbs+=words[1:]
        self.assertIn('daemon-reload',verbs);self.assertIn('start',verbs);self.assertNotIn('restart',verbs);self.assertNotIn('reset-failed',verbs);self.assertNotIn('enable',verbs)


if __name__=='__main__':unittest.main()
