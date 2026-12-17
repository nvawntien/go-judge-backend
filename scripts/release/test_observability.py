"""Production v1/v2 envelope checks against frozen actual historical readers."""
import base64
import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest
from types import SimpleNamespace
from unittest.mock import patch

import policy
from test_policy import fixture
ROOT=Path(__file__).resolve().parents[2]
sys.path.insert(0,str(ROOT/'infra/azure/lifecycle'))
from release_catalog import Catalog
from node_state import RecoveryRequired


def old_module(name,filename):
    directory=ROOT/'tools/observability/fixtures/release-v1'
    source=json.loads((directory/'source.json').read_text())['files'][filename]
    raw=(directory/filename).read_bytes()
    assert hashlib.sha256(raw).hexdigest()==source['sha256']
    spec=importlib.util.spec_from_file_location(name,directory/filename)
    module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
    return module


def expanded():
    payload=copy.deepcopy(fixture())
    lock=policy.observability_lock()
    payload['observability']=dict(plugin=lock['plugin'],grafana_base=lock['components']['grafana_base']['image'])
    for name in policy.OBSERVABILITY:
        payload['images'][name]=('ghcr.io/fixture/observability/grafana@'+policy.digest(b'local derived grafana') if name=='grafana' else 'docker.io/'+lock['components'][name]['image'])
    for env in payload['environments'].values():
        env['render']=policy.digest(b'sealed native render')
        for name,files in policy.OBSERVABILITY_FILES.items():
            env['files'][name]={key:'fixed production fixture '+key for key in files}
            env['workloads'][name]=policy.digest(policy.canonical({k:hashlib.sha256(v.encode()).hexdigest() for k,v in env['files'][name].items()}))
            env['configmaps'][name]=name+'-config-1234567890'
        env['digest']=policy.digest(policy.canonical(env['workloads']))
    return payload


class VersionedObservability(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.old=old_module('frozen_policy_v1','policy.py')
        cls.old_host=old_module('frozen_host_v1','release_catalog.py')

    def test_historical_v1_bytes_and_exact_inventory_unchanged(self):
        payload=fixture();before=self.old.envelope(payload);after=policy.envelope(payload)
        self.assertEqual(before,after)
        self.assertEqual(self.old.verify_record(after),policy.verify_record(before))
        self.assertEqual(len(policy.WORKLOADS),13)
        for name in policy.OBSERVABILITY:
            candidate=copy.deepcopy(payload);candidate['images'][name]='ghcr.io/fixture/'+name+'@'+policy.digest(name.encode())
            for reader in [self.old,policy]:
                with self.assertRaises(ValueError):reader.envelope(candidate)

    def test_actual_v2_roundtrip_exactly17_images12_configurations(self):
        payload=expanded();record=policy.envelope(payload,policy.ARTIFACT_V2)
        self.assertEqual(policy.verify_record(record),payload)
        self.assertEqual(len(payload['images']),17)
        self.assertEqual(len(payload['environments']['s2']['workloads']),12)
        with self.assertRaises(ValueError):self.old.verify_record(record)
        with self.assertRaises(ValueError):policy.envelope(payload)

    def test_old_host_rejects_v2_before_any_mutation(self):
        record=policy.envelope(expanded(),policy.ARTIFACT_V2)
        calls=[]
        control=SimpleNamespace(operation='fixture',call=lambda action,**kw:(calls.append(action),record)[1])
        executor=expanded()['images']['go-judge'].partition('@')[2]
        catalog=self.old_host.Catalog(control,executor)
        with self.assertRaises(RecoveryRequired):catalog.verified_bundle(record['bundle'],'s2')
        self.assertEqual(calls,['bundle']);self.assertEqual(catalog.cache,{})

    def test_new_host_v1_without_v2_capability(self):
        record=policy.envelope(fixture());calls=[]
        control=SimpleNamespace(operation='fixture',call=lambda action,**kw:(calls.append(action),record)[1])
        catalog=Catalog(control,fixture()['images']['go-judge'].partition('@')[2])
        with patch('reader_capabilities.require_v2',side_effect=AssertionError('v1 must not require v2 installation')):
            result=catalog.verified_bundle(record['bundle'],'s2')
        self.assertEqual(result['release_format'],policy.ARTIFACT);self.assertEqual(calls,['bundle'])

    def test_new_host_v2_refuses_missing_capability_including_cached_selection(self):
        payload=expanded();record=policy.envelope(payload,policy.ARTIFACT_V2)
        control=SimpleNamespace(operation='fixture',call=lambda *args,**kw:record)
        catalog=Catalog(control,payload['images']['go-judge'].partition('@')[2])
        with patch('reader_capabilities.require_v2',side_effect=RecoveryRequired('not installed')):
            with self.assertRaises(RecoveryRequired):catalog.verified_bundle(record['bundle'],'s2')
        self.assertEqual(catalog.cache,{})
        # Capability filesystem tests are separate; this isolates dispatch/cache.
        with patch('reader_capabilities.require_v2',return_value={}):catalog.verified_bundle(record['bundle'],'s2')
        with patch('reader_capabilities.require_v2',side_effect=RecoveryRequired('interrupted upgrade')):
            with self.assertRaises(RecoveryRequired):catalog.verified_bundle(record['bundle'],'s2')

    def test_v2_inventory_lock_and_provisioning_mutation_refusal(self):
        def change_image(p):p['images']['alloy']='docker.io/grafana/alloy@'+policy.digest(b'other image')
        def change_plugin(p):p['observability']['plugin']['sha256']='0'*64
        def change_base(p):p['observability']['grafana_base']='grafana/grafana@'+policy.digest(b'other base')
        def add_image(p):p['images']['unapproved']='ghcr.io/fixture/unapproved@'+policy.digest(b'extra')
        def remove_image(p):p['images'].pop('prometheus')
        def change_config(p):p['environments']['s2']['files']['alloy']['config.alloy']='altered'
        def add_config(p):p['environments']['s2']['files']['grafana']['unapproved']='extra'
        def remove_render(p):p['environments']['s2'].pop('render')
        for mutate in [change_image,change_plugin,change_base,add_image,remove_image,change_config,add_config,remove_render]:
            with self.subTest(mutation=mutate.__name__):
                payload=expanded();mutate(payload)
                with self.assertRaises(ValueError):policy.envelope(payload,policy.ARTIFACT_V2)

    def test_receipt_manifest_layer_unknown_version_and_digest_tampering(self):
        record=policy.envelope(expanded(),policy.ARTIFACT_V2)
        for field in ['source','origin','bundle','manifest','payload']:
            candidate=dict(record);candidate[field]='changed'
            with self.subTest(field=field),self.assertRaises((ValueError,KeyError,TypeError)):
                policy.verify_record(candidate)
        for kind in ['application/vnd.astracode.release.v3+json',policy.ARTIFACT]:
            candidate=dict(record);manifest=json.loads(base64.b64decode(candidate['manifest']));manifest['artifactType']=kind
            candidate['manifest']=base64.b64encode(policy.canonical(manifest)).decode();candidate['bundle']=policy.digest(policy.canonical(manifest))
            with self.assertRaises(ValueError):policy.verify_record(candidate)
        candidate=dict(record);manifest=json.loads(base64.b64decode(candidate['manifest']));manifest['layers'][0]['mediaType']=policy.ARTIFACT
        candidate['manifest']=base64.b64encode(policy.canonical(manifest)).decode();candidate['bundle']=policy.digest(policy.canonical(manifest))
        with self.assertRaises(ValueError):policy.verify_record(candidate)

if __name__=='__main__':unittest.main()
