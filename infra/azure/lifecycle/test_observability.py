"""Contract regressions; native policy/storage/browser acceptance is a separate fixture."""
import base64
import copy
from datetime import datetime, timedelta, timezone
from email.message import Message
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest
from unittest.mock import patch
import uuid
from types import SimpleNamespace

from activation_record import APP, JUDGE, V2
from configuration import MONITORING
from kube_rollout import Issuer
from node_state import RecoveryRequired
from observer_proxy import TRAEFIK_DIGEST
from operator_access import permitted, OperatorLease
from telemetry_runtime import bindings, mount_current, activate
sys.path.insert(0,str(Path(__file__).resolve().parents[2]/'postgres/managed'))
from host_services import observe_nodes
import test_activation_record as journal_fixture


def headers(certificate=b'unit fixture public certificate'):
    value=Message()
    for key,item in {'X-Forwarded-Tls-Client-Cert':base64.b64encode(certificate).decode(),
                     'X-Forwarded-Host':'grafana.testing.invalid','X-Forwarded-Proto':'https',
                     'X-Forwarded-Method':'POST','X-Forwarded-Uri':'/api/ds/query'}.items():value[key]=item
    return value


class OperatorContracts(unittest.TestCase):
    def setUp(self):
        self.fixture=journal_fixture.LocalJournal()
        self.fixture.setUp();self.addCleanup(self.fixture.doCleanups)
        f=self.fixture
        f.release['release_format']=V2
        names=APP|JUDGE|set(MONITORING)|{'postgres','redis','kafka','minio','migrate'}
        f.release['images']={name:'ghcr.io/fixture/'+name+'@sha256:'+'a'*64 for name in names}
        for name in MONITORING:f.release['environments']['s3']['workloads'][name]='sha256:'+'1'*64
        f.journal.initialize();f.open();self.ticket=f.submit()
        f.journal.act('begin',operation=self.ticket,release=f.digest)
        observed={role:dict(epoch=f.views[role]['epoch'],boot=f.views[role]['boot'],containers={name:dict(uid=name,container='c-'+name,workload=name,image=f.release['images'][name],config=f.release['environments']['s3']['workloads'][name]) for name in group}) for role,group in [('app',APP),('judge',JUDGE)]}
        observed['app']['backing']={name:f.release['images'][name] for name in ['postgres','redis','kafka','minio']}
        f.journal.act('complete',operation=self.ticket,versions=f.release['versions'],observed=observed)
        f.journal.act('open',operation=self.ticket)
        self.certificate=b'unit fixture public certificate'
        self.fingerprint=hashlib.sha256(self.certificate).hexdigest()
        self.session=str(uuid.uuid4())
        self.roster=patch('operator_access.roster',return_value={self.fingerprint});self.roster.start();self.addCleanup(self.roster.stop)
        f.views['app']['telemetry']=dict(mount=dict(uuid=str(uuid.uuid4()),image_bytes=4294967296,verified_at=f.now.timestamp(),expires=f.now.timestamp()+5,mount_id=1),containers=[dict(workload=name,uid=name,container='c-'+name,image=f.release['images'][name],config=f.release['environments']['s3']['workloads'][name],pid_namespace='pid:[1]') for name in MONITORING])
        f.views['app']['operator_proxy']=dict(peers=['10.42.0.20'],reported_at=f.now.timestamp(),image=TRAEFIK_DIGEST)
        for view in f.views.values():view['reported_at']=f.now.timestamp()
        f.journal.observe_current(**f.views)

    def production_observations(self):
        f = self.fixture
        raw = {role:dict(epoch=view['epoch'],boot_id=view['boot'],exited=[],
                         reported_at=f.now.timestamp()) for role,view in f.views.items()}
        raw['app'].update(telemetry=copy.deepcopy(f.views['app']['telemetry']),
                          operator_proxy=copy.deepcopy(f.views['app']['operator_proxy']))
        clients = {role:SimpleNamespace(observation=lambda role=role:raw[role]) for role in raw}
        f.journal.observe = lambda:observe_nodes(clients['app'],clients['judge'])
        return raw

    def test_actual_journal_adapter_keeps_monitoring_and_operator_evidence(self):
        f = self.fixture
        raw = self.production_observations()
        adapted = f.journal.observe()
        self.assertEqual(adapted['app']['telemetry'],raw['app']['telemetry'])
        self.assertEqual(adapted['app']['operator_proxy'],raw['app']['operator_proxy'])
        for role in raw:self.assertEqual(adapted[role]['reported_at'],raw[role]['reported_at'])
        f.journal.observe_current(**adapted)
        self.grant()
        f.journal.admit_testers('123',self.ticket,f.digest)
        self.assertTrue(f.journal.act('operator')['observability_operator'])
        raw['app']['telemetry']['containers'].clear()
        self.assertEqual(len(f.journal.observations['app']['telemetry']['containers']),4)
        del raw['app']['operator_proxy']
        f.journal.observe_current(**f.journal.observe())
        self.assertFalse(f.journal.act('operator')['observability_operator'])
        self.assertTrue(f.journal.act('tester')['tester'])

    def test_production_adapter_epoch_changes_close_both_roles(self):
        for role in ['app','judge']:
            with self.subTest(role=role):
                self.setUp()
                f=self.fixture;raw=self.production_observations()
                f.journal.observe_current(**f.journal.observe());self.grant()
                raw[role]['epoch']='new-boot-epoch'
                f.journal.observe_current(**f.journal.observe())
                self.assertEqual(f.journal.read()['phase'],'draining')
                self.assertFalse(f.journal.act('operator')['observability_operator'])

    def test_original_node_timestamp_is_not_refreshed_by_adapter_reads(self):
        f=self.fixture;raw=self.production_observations()
        f.journal.observe_current(**f.journal.observe());self.grant()
        for role in ['app','judge']:
            for age in [-1,10,11]:
                with self.subTest(role=role,age=age):
                    old=raw[role]['reported_at'];raw[role]['reported_at']=f.now.timestamp()-age
                    f.journal.observe_current(**f.journal.observe())
                    self.assertFalse(f.journal.act('operator')['observability_operator'])
                    raw[role]['reported_at']=old
        raw['judge']['reported_at']=f.now.timestamp()-9.75
        f.journal.observe_current(**f.journal.observe())
        value=f.journal.act('operator')
        self.assertTrue(value['observability_operator'])
        self.assertLessEqual((datetime.fromisoformat(value['until'])-f.now).total_seconds(),.25)

    def grant(self):
        f=self.fixture
        f.journal.act('monitoring',operation=self.ticket,status='ready')
        return f.journal.grant_operator('123',self.ticket,f.digest,self.session,(f.now+timedelta(minutes=1)).isoformat(),[self.fingerprint])

    def test_tester_admission_never_grants_operator_scope(self):
        f=self.fixture
        f.journal.admit_testers('123',self.ticket,f.digest)
        self.assertTrue(f.journal.act('tester')['tester'])
        self.assertFalse(f.journal.act('operator')['observability_operator'])
        self.grant()
        snapshot=f.journal.act('operator')
        self.assertTrue(permitted(snapshot,headers(),'10.42.0.20',f.now))
        self.assertFalse(permitted(snapshot,headers(),'10.42.0.21',f.now))

    def test_separate_grant_rejects_unready_release_wrong_run_and_overlong_window(self):
        f=self.fixture
        with self.assertRaises(RecoveryRequired):f.journal.grant_operator('123',self.ticket,f.digest,self.session,(f.now+timedelta(minutes=1)).isoformat(),[self.fingerprint])
        self.grant()
        for values in [dict(run='124'),dict(release='sha256:'+'b'*64),dict(ticket=str(uuid.uuid4())),dict(expires=(f.now+timedelta(days=1)).isoformat()),dict(fingerprints=['0'*64])]:
            args=dict(run='123',ticket=self.ticket,release=f.digest,session=self.session,expires=(f.now+timedelta(minutes=1)).isoformat(),fingerprints=[self.fingerprint]);args.update(values)
            with self.subTest(values=values),self.assertRaises(RecoveryRequired):f.journal.grant_operator(**args)

    def test_stale_epoch_release_recovery_and_restart_fail_closed(self):
        self.grant();f=self.fixture
        pristine=f.journal.read()
        for change in ['epoch','release','recovery','closing','generation','restart','proxy_image','proxy_age']:
            with self.subTest(change=change):
                state=copy.deepcopy(pristine);generation=f.journal.generation;views=copy.deepcopy(f.views)
                if change=='epoch':state['epochs']['judge']='changed'
                elif change=='release':state['last_verified']='sha256:'+'b'*64
                elif change=='recovery':state['operation']['phase']='recovery-required'
                elif change=='closing':state['phase']='draining'
                elif change=='generation':state['generation']='changed'
                elif change=='restart':f.journal.generation=None
                elif change=='proxy_image':f.views['app']['operator_proxy']['image']='sha256:'+'b'*64
                else:f.views['app']['operator_proxy']['reported_at']-=6
                f.journal.save(state)
                f.journal.observe_current(**f.views)
                self.assertFalse(f.journal.act('operator')['observability_operator'])
                f.journal.generation=generation;f.views.clear();f.views.update(views)
        f.journal.save(pristine)
        f.journal.act('close',operation=self.ticket)
        self.assertFalse(f.journal.act('operator')['observability_operator'])

    def test_expiry_roster_removal_and_revocation(self):
        self.grant();f=self.fixture
        with patch('operator_access.roster',return_value=set()):self.assertFalse(f.journal.act('operator')['observability_operator'])
        f.journal.revoke_operator('123',self.session)
        self.assertFalse(f.journal.act('operator')['observability_operator'])
        self.grant();f.now+=timedelta(minutes=2)
        f.journal.observe_current(**f.views)
        self.assertFalse(f.journal.act('operator')['observability_operator'])

    def test_all_resources_share_identity_and_upgrade_denial(self):
        self.grant();f=self.fixture;snapshot=f.journal.act('operator')
        for path in ['/login','/d/system-overview','/explore','/public/build/file.js','/api/ds/query','/api/datasources/proxy/uid/victorialogs/select/logsql/query']:
            h=headers();h.replace_header('X-Forwarded-Uri',path)
            self.assertTrue(permitted(snapshot,h,'10.42.0.20',f.now))
            self.assertFalse(permitted(snapshot,h,'10.42.0.21',f.now))
        for key,value in [('X-Forwarded-Host','other.invalid'),('X-Forwarded-Proto','http'),('X-Forwarded-Method','CONNECT'),('X-Forwarded-Tls-Client-Cert','forged')]:
            h=headers();h.replace_header(key,value);self.assertFalse(permitted(snapshot,h,'10.42.0.20',f.now))
        h=headers();h['X-Forwarded-Tls-Client-Cert']=h['X-Forwarded-Tls-Client-Cert'];self.assertFalse(permitted(snapshot,h,'10.42.0.20',f.now))
        for path,upgrade in [('/api/live/ws',None),('/api/ds/query','websocket')]:
            h=headers();h.replace_header('X-Forwarded-Uri',path)
            if upgrade:h['Upgrade']=upgrade
            self.assertFalse(permitted(snapshot,h,'10.42.0.20',f.now))

    def test_actual_journal_retirement_closes_warm_lease_at_original_two_second_bound(self):
        f=self.fixture;self.production_observations();f.journal.observe_current(**f.journal.observe());self.grant()
        wall=f.now;elapsed=[0.]
        clock=SimpleNamespace(now=lambda tz:wall+timedelta(seconds=elapsed[0]),fromisoformat=datetime.fromisoformat)
        lease=OperatorLease(lambda:SimpleNamespace(call=lambda method:f.journal.act('operator')))
        with patch('operator_access.datetime',clock),patch('operator_access.time.monotonic',lambda:elapsed[0]):
            self.assertTrue(lease.permits(headers(),'10.42.0.20'))
            core=copy.deepcopy(f.journal.read())
            f.journal.act('monitoring',operation=self.ticket,status='retired')
            self.assertNotIn('operator',f.journal.read())
            self.assertFalse(f.journal.act('operator')['observability_operator'])
            elapsed[0]=1.99;self.assertTrue(lease.permits(headers(),'10.42.0.20'))
            elapsed[0]=2.;self.assertFalse(lease.permits(headers(),'10.42.0.20'))
            for key in ['last_verified','in_flight','clean_drain','phase']:
                self.assertEqual(f.journal.read()[key],core[key])
            with self.assertRaises(RecoveryRequired):f.journal.act('monitoring',operation=self.ticket,status='ready')

    def test_retirement_is_terminal_for_current_operation_and_preserves_core(self):
        self.grant();f=self.fixture
        before=f.journal.read()
        f.journal.act('monitoring',operation=self.ticket,status='retired')
        after=f.journal.read()
        for key in ['last_verified','in_flight','clean_drain']:
            self.assertEqual(after[key],before[key])
        self.assertEqual(after['operation']['phase'],'verified')
        self.assertFalse(f.journal.act('operator')['observability_operator'])
        self.assertEqual(f.journal.act('authorization',operation=self.ticket)['allowed_monitoring'],[])
        with self.assertRaises(RecoveryRequired):f.journal.act('monitoring',operation=self.ticket,status='ready')
        with self.assertRaises(RecoveryRequired):f.journal.act('monitoring',operation=str(uuid.uuid4()),status='retired')

    def test_monitoring_failure_preserves_verified_core_and_never_reports_success(self):
        f=self.fixture
        f.journal.act('monitoring',operation=self.ticket,status='failed')
        state=f.journal.read()
        self.assertEqual(state['last_verified'],f.digest);self.assertEqual(state['operation']['phase'],'verified')
        self.assertIsNone(state['in_flight'])
        with self.assertRaisesRegex(RecoveryRequired,'core verification is retained'):f.journal.status(self.ticket)
        self.assertFalse(f.journal.act('operator')['observability_operator'])
        self.assertEqual(f.journal.act('authorization',operation=self.ticket)['allowed_monitoring'],[])
        with self.assertRaises(RecoveryRequired):f.journal.act('monitoring',operation=self.ticket,status='ready')


class TelemetryContracts(unittest.TestCase):
    def test_unknown_mount_never_blocks_core_signed_permits(self):
        now=datetime.now(timezone.utc)
        image='ghcr.io/fixture/auth-service@sha256:'+'a'*64
        row=dict(workload='auth-service',uid='pod',image=image,pid_namespace='pid:[1]')
        views={'app':dict(epoch='a',containers=[row],telemetry=dict(mount=None,containers=[])), 'judge':dict(epoch='j',containers=[])}
        approved=dict(environment='s3',session='session',operation='operation',app_epoch='a',judge_epoch='j',until=now+timedelta(seconds=15),workloads={'auth-service':dict(uid='pod',image=image,pid_namespace='pid:[1]',config='sha256:'+'b'*64)},monitoring={})
        class Node:
            def __init__(self,role):self.role=role;self.grants=None
            def observation(self):return views[self.role]
            def publish(self,value):self.grants=value
        nodes={role:Node(role) for role in views}
        with tempfile.TemporaryDirectory() as folder:
            key=Path(folder)/'issuer.key'
            subprocess.run(['openssl','genpkey','-algorithm','ED25519','-out',str(key)],check=True,capture_output=True)
            issuer=Issuer(nodes,key,'s3')
            issuer.refresh(approved,now)
            self.assertEqual(set(nodes['app'].grants),{'auth-service'})
            for invalid in [dict(image_bytes=4294967296,uuid=4),dict(image_bytes=4294967296,uuid=str(uuid.uuid4()),verified_at=now.timestamp()-20,expires=now.timestamp()-15)]:
                views['app']['telemetry']['mount']=invalid;issuer.refresh(approved,now)
                self.assertEqual(set(nodes['app'].grants),{'auth-service'})

    def test_native_mount_state_contract_and_invalid_binding_are_unknown(self):
        now=time.time();mount=dict(uuid=str(uuid.uuid4()),image_bytes=4294967296,verified_at=now,expires=now+5,mount_id=1)
        self.assertTrue(mount_current(dict(telemetry=dict(mount=mount)),now))
        self.assertFalse(mount_current(dict(telemetry=dict(mount=mount)),now+6))
        self.assertFalse(mount_current(dict(telemetry=dict(mount={})),now))
        self.assertEqual(bindings({},dict(release_format=V2),'s3',MONITORING,now),{})

    def test_fractional_mount_expiry_cannot_round_signed_permit_past_attestation(self):
        now=datetime.now(timezone.utc)
        image='ghcr.io/fixture/alloy@sha256:'+'a'*64
        row=dict(workload='alloy',uid='pod',image=image,pid_namespace='pid:[1]')
        expires=now.timestamp()+4.1234567
        mount=dict(uuid=str(uuid.uuid4()),image_bytes=4294967296,verified_at=now.timestamp(),expires=expires,mount_id=1)
        views={'app':dict(epoch='a',containers=[],telemetry=dict(mount=mount,containers=[row])), 'judge':dict(epoch='j',containers=[])}
        approved=dict(environment='s3',session='session',operation='operation',app_epoch='a',judge_epoch='j',until=now+timedelta(seconds=15),workloads={},monitoring={'alloy':dict(uid='pod',image=image,pid_namespace='pid:[1]',config='sha256:'+'b'*64)})
        class Node:
            def __init__(self,role):self.role=role;self.grants=None
            def observation(self):return views[self.role]
            def publish(self,value):self.grants=value
        nodes={role:Node(role) for role in views}
        with tempfile.TemporaryDirectory() as folder:
            key=Path(folder)/'issuer.key'
            subprocess.run(['openssl','genpkey','-algorithm','ED25519','-out',str(key)],check=True,capture_output=True)
            Issuer(nodes,key,'s3').refresh(approved,now)
            grant=json.loads(base64.b64decode(nodes['app'].grants['alloy']['payload']))
            signed_expiry=datetime.fromisoformat(grant['expires']).timestamp()
            self.assertLessEqual(signed_expiry,expires)
            self.assertGreater(signed_expiry,now.timestamp())


class ReaderAdmission(unittest.TestCase):
    def test_both_exact_installed_reader_observations_required_before_v2_activation(self):
        from authority import Authority
        from types import SimpleNamespace
        installed=dict(source='1'*40,package_sha256='a'*64,formats=['v1','v2'])
        views={role:dict(reader=dict(installed,role=role)) for role in ['app','judge']}
        authority=Authority.__new__(Authority)
        authority.clients={role:SimpleNamespace(observation=lambda role=role:views[role]) for role in views}
        release=dict(release_format=V2)
        authority.release=lambda _:release
        with patch('reader_capabilities.require_v2',return_value=installed):
            self.assertTrue(authority.verify_release(dict(release='fixture'),release))
            for bad in [None,dict(installed,role='app'),dict(installed,role='judge',source='2'*40)]:
                views['judge']['reader']=bad
                with self.assertRaises(RecoveryRequired):authority.verify_release(dict(release='fixture'),release)
        # Historical v1 selection remains independent of v2 reader admission.
        release['release_format']='application/vnd.astracode.release.v1+json'
        self.assertTrue(authority.verify_release(dict(release='fixture'),release))
