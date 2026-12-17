"""Control-plane coordination failures; native mount behavior has a separate fixture."""
from types import SimpleNamespace
import unittest
from unittest.mock import patch
from telemetry_retire import quiet
from configuration import MONITORING


class Retirement(unittest.TestCase):
    def test_quiescence_requires_closed_templates_no_pods_and_no_running_initializers(self):
        data=dict(pods=[],running=False,closed=True,replicas=0)
        def call(*args):
            if args[1]=='pods':return dict(items=data['pods'])
            if args[1].startswith('deployment/'):return dict(spec=dict(replicas=data['replicas']))
            return dict(metadata=dict(annotations={'astracode.io/activation':'closed' if data['closed'] else 'authorized'}))
        def cri(*args):
            if args[0]=='inspectp':return dict(status=dict(labels={'app.kubernetes.io/name':'grafana'}))
            return dict(containers=[dict(labels={'io.kubernetes.pod.namespace':'astracode-app'},state='CONTAINER_RUNNING',podSandboxId='init')] if data['running'] else [])
        cluster=SimpleNamespace(call=call)
        self.assertTrue(quiet(cluster,cri))
        for key,value in [('replicas',1),('closed',False),('pods',[dict(metadata=dict(labels={'app.kubernetes.io/name':'alloy'}))]),('running',True)]:
            before=data[key];data[key]=value
            with self.subTest(key=key):self.assertFalse(quiet(cluster,cri))
            data[key]=before
        with self.assertRaises(RuntimeError):quiet(cluster,lambda *args:(_ for _ in ()).throw(RuntimeError('CRI unavailable')))
