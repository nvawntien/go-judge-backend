import copy
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from native_cluster import Cluster
from native_startup import snapshot, wait_stable, REQUIRED, NAMESPACES


class Startup(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory();self.addCleanup(self.tmp.cleanup)
        self.base=Path(self.tmp.name);self.proc=self.base/'proc';self.groups=self.base/'cgroup'
        self.identity='a'*64;self.scope='/system.slice/docker-'+self.identity+'.scope'
        self.root=self.groups/self.scope.lstrip('/');self.root.mkdir(parents=True)
        self.info=dict(Id=self.identity,State=dict(Pid=42,Running=True),HostConfig=dict(CgroupnsMode='private'),Config=dict(Labels={'astracode.fixture':'m014-task51'}))
        for pid in ['1','42']:
            (self.proc/pid/'ns').mkdir(parents=True)
            for ns in NAMESPACES:(self.proc/pid/'ns'/ns).symlink_to(ns+':['+pid+']')
        (self.proc/'42/root/sys/fs').mkdir(parents=True)
        (self.proc/'42/root/sys/fs/cgroup').symlink_to(self.root)
        (self.proc/'42/stat').write_text('42 (test process) '+' '.join(['0']*19+['123']+['0']*10))
        self.member=self.proc/'42/cgroup'
        self.member.write_text('0::'+self.scope+'/init\n')
        for name,value in {'cgroup.controllers':' '.join(sorted(REQUIRED)), 'cgroup.subtree_control':' '.join(sorted(REQUIRED)), 'cgroup.type':'domain','cgroup.procs':''}.items():
            (self.root/name).write_text(value)

    def observe(self):return snapshot(self.info,proc=self.proc,cgroups=self.groups)

    def wait(self,observe,timeout=5):
        now=[0.0]
        return wait_stable(observe,timeout=timeout,clock=lambda:now[0],pause=lambda interval:now.__setitem__(0,now[0]+interval))

    def test_stable_valid_delegation_requires_repeated_observations(self):
        calls=[]
        result=self.wait(lambda:(calls.append(1),self.observe())[1])
        self.assertTrue(result['ready']);self.assertGreaterEqual(len(calls),9)
        self.assertEqual(result['root_inode'],result['private_root_inode'])

    def test_delegation_initially_incomplete_then_root_process_migrates_to_init(self):
        calls=[0]
        def observe():
            calls[0]+=1
            pending=calls[0]<4
            self.member.write_text('0::'+self.scope+('' if pending else '/init'))
            (self.root/'cgroup.subtree_control').write_text('' if pending else ' '.join(REQUIRED))
            (self.root/'cgroup.procs').write_text('42' if pending else '')
            return self.observe()
        self.assertTrue(self.wait(observe)['ready']);self.assertGreaterEqual(calls[0],12)

    def test_mid_snapshot_membership_transition_is_pending_not_false_root_mismatch(self):
        read=Path.read_text;calls=[0]
        def text(path,*args,**kw):
            if path==self.member:
                calls[0]+=1
                return '0::'+self.scope+('' if calls[0]==1 else '/init')
            return read(path,*args,**kw)
        with patch.object(Path,'read_text',text):value=self.observe()
        self.assertFalse(value['ready']);self.assertIn('migrating',value['reason'])
        self.assertTrue(self.observe()['ready'])

    def test_wrong_scope_private_mode_and_missing_controller_refuse(self):
        self.member.write_text('0::/system.slice/docker-'+'b'*64+'.scope/init')
        with self.assertRaisesRegex(ValueError,'scope'):self.observe()
        self.member.write_text('0::'+self.scope+'/init')
        self.info['HostConfig']['CgroupnsMode']='host'
        with self.assertRaises(ValueError):self.observe()
        self.info['HostConfig']['CgroupnsMode']='private'
        (self.root/'cgroup.controllers').write_text('cpu memory')
        with self.assertRaisesRegex(ValueError,'controllers unavailable'):self.observe()

    def test_timeout_and_unavailable_outer_observation_never_bypass(self):
        (self.root/'cgroup.procs').write_text('42')
        with self.assertRaises(TimeoutError):self.wait(self.observe,timeout=1)
        with patch.object(Path,'read_text',side_effect=PermissionError('outer permission unavailable')):
            with self.assertRaises(PermissionError):self.observe()

    def test_no_in_node_exec_before_ready_and_same_node_startup_order(self):
        cluster=Cluster.__new__(Cluster);cluster.nodes=dict(app='owned');cluster.delegated=set()
        with patch.object(cluster,'docker') as docker:
            with self.assertRaisesRegex(RuntimeError,'prohibited'):cluster.exec('app','true')
            docker.assert_not_called()
            cluster.delegated.add('app');cluster.exec('app','true')
            self.assertEqual(docker.call_args.args[:3],('exec','-i','owned'))
        for role in ['app','judge']:
            events=[]
            cluster.prefix='owned';cluster.work=self.base;cluster.image='sha256:'+'a'*64;cluster.rotation=None
            cluster.docker=lambda *a:events.append(a[0]) or self.identity
            cluster.observe_startup=lambda *a:events.append('outer-stable')
            cluster.capture_runtime=lambda *a:events.append('first-exec')
            cluster.node(role)
            self.assertEqual(events,['run','outer-stable','first-exec'])


if __name__=='__main__':unittest.main()
