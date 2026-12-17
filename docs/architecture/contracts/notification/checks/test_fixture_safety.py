"""Supervisor tests use fake commands/clock; one short Python child tests UTF-8 draining.
No Docker/container/database or performance measurement is started.
"""
import hashlib,importlib.util,json,shutil,subprocess,tempfile,unittest
from pathlib import Path
from unittest import mock
from repository import ROOT
spec=importlib.util.spec_from_file_location('fixture_supervisor',ROOT/'scripts/notification/postgres_fixture.py');module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
def synthetic_c06_log():
    # Parser/supervisor unit fixture ONLY; never a real measurement or lifecycle receipt.
    lines=['C06 process pid=1234','C06 listener node=0 address=127.0.0.1:32101','C06 listener node=1 address=127.0.0.1:32102']
    for owner in range(2):
        for round in range(10):
            for tab in range(3):lines.append(f'C06 sample owner={owner} tab={tab} round={round} version={[100,1000][owner]+round+1} status=received latency=2s commit_ack=1ms observation_window=0s')
    lines.append('C06 nearest-rank expected=60 received=60 timed_out=0 round_cut_short=0 missing=0 failed=0 over_target=0 p95=2s max_observed=2s')
    for node in range(2):lines.append(f'C06 node={node} owners=2 tabs_per_owner=3 duration=20s polls=10 pgx_queries=20 poll_duration_total=10ms max_batch=2 peak_poll_reads=1 peak_query_connections=2 pool_total=2 pool_acquired=0')
    lines.extend(['C06 in-process Go heap sampled at load boundaries: baseline=1000 peak=1100 growth=100 budget=33554432','C06 process_memory heap_baseline=1000 heap_peak_sampled=1200 heap_drain=1050 rss_baseline=2000 rss_peak_sampled=3000 rss_kernel_hwm=4000 sampler_interval=100ms','C06 wrapper_cleanup_checked=true backend_segment_only=true browser_nfr_p05_accepted=false'])
    return '\n'.join(lines)+'\n'

class Clock:
    def __init__(self):self.value=0
    def __call__(self):return self.value
class Fake:
    def __init__(self,clock):self.clock=clock;self.calls=[];self.supervisor=None;self.exists=False;self.fail=None;self.started=False;self.foreign=False;self.timeout=None;self.create_uncertain_absent=False;self.create_args=[];self.test_envs=[];self.image_observation=None
    def __call__(self,args,*,timeout,env,cwd,input=None):
        self.calls.append((args,timeout));self.clock.value+=0.1
        if len(args)>2 and args[1]=='-c' and 'C06 test process still exists' in args[2] and self.fail=='c06_cleanup':raise module.FixtureFailure('synthetic live C06 process')
        if self.timeout and self.timeout in args:
            self.clock.value+=timeout;raise subprocess.TimeoutExpired(args,timeout)
        if args[:3]==['git','rev-parse','HEAD']:return 'a'*40+'\n'
        if args[:3]==['git','status','--porcelain']:return ''
        if args[:3]==['docker','context','inspect']:return 'unix:///var/run/docker.sock\n'
        command=args[3] if args[:3]==['docker','--context','default'] else ''
        if command=='create':
            self.create_args=list(args)
            intent=json.loads((self.supervisor.state/'intent.json').read_text());assert intent['fixture_name']==self.supervisor.name and intent['owner_token']==self.supervisor.token
            self.exists=not self.create_uncertain_absent
            if self.fail=='create':raise KeyboardInterrupt()
            return 'b'*64
        if command=='start':
            self.started=True
            if self.fail=='start':raise KeyboardInterrupt()
        if command=='container':return json.dumps({'ID':'b'*64}) if self.exists else ''
        if command=='inspect':
            return json.dumps([{'Config':{'Labels':{'astracode.notification.owner':'foreign' if self.foreign else self.supervisor.token,'astracode.notification.fixture':'a'*40}},'HostConfig':{'NanoCpus':1000000000,'Memory':536870912,'MemorySwap':536870912,'Tmpfs':dict([self.create_args[self.create_args.index('--tmpfs')+1].split(':',1)]),'Binds':None,'PidsLimit':128,'ShmSize':67108864},'Mounts':[{'Type':'tmpfs'}]}])
        if command=='image':
            if module.KAFKA_IMAGE in args:return json.dumps([{'Id':'sha256:'+'c'*64}])
            if self.image_observation is not None:return json.dumps(self.image_observation)
            if self.supervisor.performance and self.fail=='c06_image':return json.dumps([{'Id':'sha256:'+'c'*64}])
            return json.dumps([json.loads((ROOT/'scripts/notification/testdata/postgres-15.6/index-inspect.json').read_text())])
        if command=='port':return '127.0.0.1:'+('54322' if self.fail=='port' else '54321')
        if command=='rm':
            if self.fail=='cleanup':raise module.FixtureFailure('synthetic removal failure')
            self.exists=False;return ''
        if '-test.run' in args:
            self.test_envs.append(dict(env))
            if self.fail in ('diagnostics_failure','diagnostics_timeout','timeout_no_output'):
                # Earlier sample records must survive a >16KiB diagnostic tail.
                out=synthetic_c06_log()+'diagnostic-start\n'+'x'*20000+'\nlast-output\u03bc '+env['NOTIFICATION_TEST_PASSWORD']
                err='stderr-start\n'+'y'*17000+'\nlast-error '+env['POSTGRES_PASSWORD']
                self.diagnostic_streams=(out,err)
                if self.fail=='diagnostics_failure':raise module.CommandFailure(1,out,err)
                self.clock.value+=timeout
                if self.fail=='timeout_no_output':raise subprocess.TimeoutExpired(args,timeout)
                raise subprocess.TimeoutExpired(args,timeout,output=out.encode(),stderr=err.encode())
            if self.fail=='test':raise module.CommandFailure(1,'synthetic failed test','')
            name=args[args.index('-test.run')+1].strip('^$')
            if self.fail=='skip':return '--- SKIP: '+name+' (0.01s)\n'
            return (synthetic_c06_log() if name=='TestRealtimePerformanceAcceptance' else '')+'--- PASS: '+name+' (0.01s)\n'
        return ''
class Safety(unittest.TestCase):
    def execute(self,fail=None,timeout=None,foreign=False,uncertain=False,plan="foundation",root=ROOT,image=None):
        temp=tempfile.TemporaryDirectory(prefix='m110-supervisor-unit-');self.addCleanup(temp.cleanup);p=Path(temp.name);clock=Clock();fake=Fake(clock);fake.fail=fail;fake.timeout=timeout;fake.foreign=foreign;fake.create_uncertain_absent=uncertain;fake.image_observation=image
        env={'NOTIFICATION_FIXTURE_ALLOW':'1','NOTIFICATION_RESOURCE_AUTH_REF':'synthetic-test-only','SLICE':plan}
        if plan=='email-delivery':env.update(NOTIFICATION_EMAIL_SOURCE_SHA='a'*40,NOTIFICATION_EMAIL_RESOURCE_AUTH_REF='synthetic-test-only')
        if plan=='auth-directory-candidate':env.update(AUTH_DIRECTORY_FIXTURE_ALLOW='1',AUTH_DIRECTORY_RESOURCE_AUTH_REF='synthetic-test-only')
        if plan=='realtime-performance':env.update(NOTIFICATION_C06_MEASUREMENT_ALLOW='1',NOTIFICATION_C06_MEASUREMENT_AUTH_REF='synthetic-test-only')
        supervisor=module.Supervisor(env,runner=fake,clock=clock,state=p/'evidence',lock_path=p/'lock',root=root);fake.supervisor=supervisor
        with mock.patch.object(module,'local_broker_port',return_value='54321'):code=supervisor.run()
        return code,supervisor,fake
    def test_success_observes_resources_and_records_elapsed(self):
        code,s,f=self.execute();self.assertEqual(code,0);self.assertEqual(s.receipt['fixture_result'],'passed');self.assertTrue(s.receipt['cleanup_verified']);self.assertFalse(f.exists);self.assertGreater(s.receipt['elapsed_seconds'],0);self.assertEqual(s.receipt['resource_observation']['Memory'],536870912)
        create=next(c for c,_ in f.calls if c[:4]==['docker','--context','default','create']);self.assertIn('--name',create);self.assertEqual(create[create.index('--name')+1],s.name)
    def test_failed_test_still_has_independent_successful_cleanup(self):
        code,s,f=self.execute(fail='test');self.assertNotEqual(code,0);self.assertEqual(s.receipt['fixture_result'],'failed');self.assertTrue(s.receipt['cleanup_verified']);self.assertFalse(f.exists)
    def test_start_interrupted_before_id_response_still_removes_known_identity(self):
        code,s,f=self.execute(fail='start');self.assertNotEqual(code,0);self.assertTrue(s.receipt['cleanup_verified']);self.assertFalse(f.exists)
    def test_uncertain_create_can_be_resolved_by_owned_name(self):
        code,s,f=self.execute(fail='create');self.assertNotEqual(code,0);self.assertTrue(s.receipt['cleanup_verified']);self.assertFalse(f.exists)
    def test_uncertain_create_absence_is_not_fabricated_cleanup_proof(self):
        code,s,f=self.execute(fail='create',uncertain=True);self.assertNotEqual(code,0);self.assertFalse(s.receipt['cleanup_verified']);self.assertIn('uncertain',s.receipt['cleanup_result'])
    def test_cleanup_failure_independent_from_passing_tests(self):
        code,s,f=self.execute(fail='cleanup');self.assertNotEqual(code,0);self.assertEqual(s.receipt['fixture_result'],'passed');self.assertFalse(s.receipt['cleanup_verified'])
    def test_foreign_identity_never_removed(self):
        code,s,f=self.execute(foreign=True);self.assertNotEqual(code,0);self.assertFalse(s.receipt['cleanup_verified']);self.assertFalse(any(c[:4]==['docker','--context','default','rm'] for c,_ in f.calls))
    def test_timeout_reserves_cleanup_and_does_not_retry(self):
        code,s,f=self.execute(timeout='start');self.assertNotEqual(code,0);self.assertEqual(s.receipt['fixture_result'],'timed_out');self.assertTrue(s.receipt['cleanup_verified']);self.assertLessEqual(s.receipt['elapsed_seconds'],300);self.assertEqual(sum(c[:4]==['docker','--context','default','create'] for c,_ in f.calls),1)
    def test_enrollment_environment_cannot_bypass_lock_timeout(self):
        for key in ['NOTIFICATION_FIXTURE_ENROLLED','NOTIFICATION_FIXTURE_STATE']:
            for value in ['0','1','/tmp/foreign']:
                calls=[];s=module.Supervisor({'NOTIFICATION_FIXTURE_ALLOW':'1','NOTIFICATION_RESOURCE_AUTH_REF':'synthetic',key:value},runner=lambda *a,**k:calls.append(a))
                with self.assertRaises(module.FixtureFailure):s.run()
                self.assertEqual(calls,[])
    def test_lock_contention_never_starts_container(self):
        import fcntl
        with tempfile.TemporaryDirectory() as t:
            p=Path(t);lock=open(p/'lock','w');self.addCleanup(lock.close);fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
            calls=[];s=module.Supervisor({'NOTIFICATION_FIXTURE_ALLOW':'1','NOTIFICATION_RESOURCE_AUTH_REF':'synthetic'},runner=lambda *a,**k:calls.append(a),state=p/'state',lock_path=p/'lock')
            self.assertNotEqual(s.run(),0);self.assertEqual(calls,[]);self.assertTrue(s.receipt['cleanup_verified'])

    def test_every_public_entry_rejects_inherited_enrollment_before_engine_access(self):
        import os
        env=dict(os.environ,NOTIFICATION_FIXTURE_ALLOW='1',NOTIFICATION_RESOURCE_AUTH_REF='synthetic',NOTIFICATION_FIXTURE_ENROLLED='1')
        for args in [['bash','scripts/test-notification-postgres.sh'],['python3','scripts/notification/postgres_fixture.py'],['bash','scripts/test-notification-kafka.sh'],['bash','scripts/test-postgres-integration.sh','TestFoundationSchemaInvariants']]:
            result=subprocess.run(args,cwd=ROOT,env=env,capture_output=True,text=True,timeout=5)
            self.assertEqual(result.returncode,2);self.assertIn('Inherited fixture enrollment/state is forbidden',result.stderr)
    def test_generic_wrapper_rejects_mixed_notification_window(self):
        result=subprocess.run(['bash','scripts/test-postgres-integration.sh','TestFoundationSchemaInvariants','OtherSuite'],cwd=ROOT,capture_output=True,text=True,timeout=5)
        self.assertEqual(result.returncode,2);self.assertIn('exclusive bounded invocation',result.stderr)

    def test_managed_plan_executes_only_new_role_sql(self):
        if not (ROOT/module.POSTGRES_PACKAGE/'managed_live_test.go').is_file():
            # DEV-READY member branches intentionally do not import R10's managed
            # implementation. Test its absence as refusal, not SKIP or success.
            calls=[];s=module.Supervisor({'SLICE':'managed','NOTIFICATION_FIXTURE_ALLOW':'1','NOTIFICATION_RESOURCE_AUTH_REF':'synthetic'},runner=lambda *a,**k:calls.append(a))
            with self.assertRaisesRegex(module.FixtureFailure,'Missing actual managed'):s.run()
            self.assertEqual(calls,[]);return
        code,s,f=self.execute(plan='managed');self.assertEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
        names=[args[args.index('-test.run')+1] for args,_ in f.calls if '-test.run' in args]
        self.assertEqual(names,['^TestManagedRuntimeRoleSQL$'])

    def feature_root(self,plan):
        temp=tempfile.TemporaryDirectory(prefix='m110-selector-synthetic-');self.addCleanup(temp.cleanup);root=Path(temp.name)
        package,flags,groups=module.PLANS[plan]
        for name,file in groups.items():
            path=root/package/file;path.parent.mkdir(parents=True,exist_ok=True)
            path.write_text((path.read_text() if path.exists() else 'package fixture\n')+'func '+name+'(t *testing.T) {}\n')
        if plan=='realtime-performance':
            for file,function in [('performance_live_fixture_test.go','runC06OwningRealtimePerformanceFixture'),('performance_measurement_test.go','summarizeC06'),('replica_live_fixture_test.go','validateC04Enrollment'),('replica_live_transport_test.go','startC04HTTP')]:
                (root/package/file).write_text('package fixture\nfunc '+function+'() {}\n')
            ledger=root/'docs/architecture/notification/ledger.json';ledger.parent.mkdir(parents=True)
            ledger.write_text(json.dumps({'foundation':{'published':True,'ready_commit':'b'*40}}))
            child=root/'docs/architecture/notification/children/add-notification-realtime.json';child.parent.mkdir(parents=True)
            child.write_text(json.dumps({'tasks':{'C05':{'status':'complete','evidence':'synthetic-c05-only'}}}))
            validator=root/'docs/architecture/contracts/notification/checks/validate-lifecycle.py';validator.parent.mkdir(parents=True)
            validator.write_text('# Fake runner never executes this; not lifecycle proof\n')
        if plan=='realtime':
            (root/package/'replica_live_fixture_test.go').write_text('package fixture\nfunc runC04OwningReplicaFixture(t *testing.T) {}\n')
            (root/package/'replica_live_transport_test.go').write_text('package fixture\n')
        for path in ['scripts/notification/image_identity.py',*[str(p.relative_to(ROOT)) for p in (ROOT/'scripts/notification/testdata/postgres-15.6').glob('*.json')],'scripts/notification/postgres_fixture.py','scripts/test-notification-kafka.sh','scripts/notification/fixture-roles.sql',*[str(p.relative_to(ROOT)) for p in (ROOT/'services/notification/migrations').glob('*.sql')]]:
            target=root/path;target.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(ROOT/path,target)
        return root

    def test_inbox_runs_actual_feature_groups_never_foundation_or_version_probes(self):
        root=self.feature_root('inbox');code,s,f=self.execute(plan='inbox',root=root)
        self.assertEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
        names=[a[a.index('-test.run')+1] for a,_ in f.calls if '-test.run' in a]
        self.assertEqual(names,['^TestInboxSnapshotConsistency$','^TestReadRetryAfterMutation$'])
        self.assertFalse(any('down' in a for a,_ in f.calls))
        self.assertEqual(s.receipt['artifact_sha256']['scripts/notification/postgres_fixture.py'],hashlib.sha256((ROOT/'scripts/notification/postgres_fixture.py').read_bytes()).hexdigest())

    def test_realtime_registers_owning_member_helper_with_explicit_tag(self):
        code,s,f=self.execute(plan='realtime',root=self.feature_root('realtime'))
        self.assertEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
        compile=next(a for a,_ in f.calls if a[:2]==['go','test'])
        self.assertIn('-tags=notification_fixture',compile);self.assertEqual(compile[-1],module.REALTIME_PACKAGE)
        names=[a[a.index('-test.run')+1] for a,_ in f.calls if '-test.run' in a]
        self.assertEqual(names,['^TestRealtimeReplicaAcceptance$'])

    def test_realtime_revision_registers_four_actual_groups_without_c04(self):
        code,s,f=self.execute(plan='realtime-revision',root=self.feature_root('realtime-revision'))
        self.assertEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
        compile=next(a for a,_ in f.calls if a[:2]==['go','test'])
        self.assertEqual(compile[-1],module.POSTGRES_PACKAGE)
        self.assertNotIn('-tags=notification_fixture',compile)
        names=[a[a.index('-test.run')+1] for a,_ in f.calls if '-test.run' in a]
        self.assertEqual(names,['^'+name+'$' for name in module.PLANS['realtime-revision'][2]])
        self.assertEqual(s.receipt['slice'],'realtime-revision')
        self.assertEqual(s.env['SLICE'],'realtime')

    def test_missing_feature_source_rejected_before_engine_or_lock(self):
        for plan in ['inbox','inbox-realtime','realtime','realtime-revision','moderation','moderation-kafka','realtime-performance']:
            root=self.feature_root(plan);package,_,groups=module.PLANS[plan];(root/package/next(iter(groups.values()))).unlink()
            calls=[];s=module.Supervisor({'SLICE':plan,'NOTIFICATION_FIXTURE_ALLOW':'1','NOTIFICATION_RESOURCE_AUTH_REF':'synthetic'},root=root,runner=lambda *a,**k:calls.append(a))
            with self.assertRaisesRegex(module.FixtureFailure,'Missing actual'):s.run()
            self.assertEqual(calls,[])

    def test_missing_moderation_source_never_claims_foundation_coverage(self):
        root=self.feature_root('moderation');(root/module.POSTGRES_PACKAGE/'moderation_live_test.go').unlink()
        calls=[];s=module.Supervisor({'SLICE':'moderation','NOTIFICATION_FIXTURE_ALLOW':'1','NOTIFICATION_RESOURCE_AUTH_REF':'synthetic'},root=root,runner=lambda *a,**k:calls.append(a))
        with self.assertRaisesRegex(module.FixtureFailure,'Missing actual moderation'):s.run()
        self.assertEqual(calls,[])

    def test_realtime_missing_member_helper_rejected_before_resources(self):
        root=self.feature_root('realtime');(root/module.REALTIME_PACKAGE/'replica_live_fixture_test.go').unlink()
        with self.assertRaisesRegex(module.FixtureFailure,'Missing actual member C04'):module.resolve_plan(root,'realtime')

    def test_legacy_member_baseline_does_not_require_managed_implementation(self):
        root=self.feature_root('inbox');code,_,_=self.execute(plan='inbox',root=root);self.assertEqual(code,0)
        with self.assertRaisesRegex(module.FixtureFailure,'Missing actual managed'):module.resolve_plan(root,'managed')

    def test_moderation_runs_only_the_actual_registered_groups(self):
        root=self.feature_root('moderation');code,s,f=self.execute(plan='moderation',root=root)
        self.assertEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
        names=[args[args.index('-test.run')+1] for args,_ in f.calls if '-test.run' in args]
        self.assertEqual(names,['^TestModerationSQLAtomicity$','^TestModerationSQLReplayAndConflict$','^TestModerationSQLPrivacy$'])
        self.assertFalse(any('TestFoundation' in n for n in names))

    def test_moderation_kafka_runs_only_actual_broker_group_with_shared_limits(self):
        code,s,f=self.execute(plan='moderation-kafka',root=self.feature_root('moderation-kafka'))
        self.assertEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
        self.assertEqual(s.receipt['fixture_kind'],'kafka')
        names=[a[a.index('-test.run')+1] for a,_ in f.calls if '-test.run' in a]
        self.assertEqual(names,['^TestModerationKafkaRebalanceReplayAndHold$'])
        self.assertEqual(sum(a[:4]==['docker','--context','default','create'] for a,_ in f.calls),1)
        self.assertFalse(any('psql' in a or 'createdb' in a or 'up' in a for a,_ in f.calls))
        self.assertFalse(any('prepare-goose.py' in ' '.join(a) for a,_ in f.calls))
        self.assertIn(module.KAFKA_IMAGE,next(a for a,_ in f.calls if a[:5]==['docker','--context','default','image','inspect']))
        self.assertIn('KAFKA_CFG_OFFSETS_TOPIC_REPLICATION_FACTOR=1',f.create_args)
        self.assertIn('KAFKA_CFG_ADVERTISED_LISTENERS=INTERNAL://127.0.0.1:9092,EXTERNAL://127.0.0.1:54321',f.create_args)
        self.assertIn('/bitnami/kafka:rw,nosuid,nodev,size=268435456,uid=1001,gid=0',f.create_args)
        self.assertEqual(s.receipt['resource_observation']['Memory'],536870912)
        self.assertEqual(f.test_envs[0]['NOTIFICATION_TEST_KAFKA_PORT'],'54321')
        self.assertEqual(f.test_envs[0]['NOTIFICATION_TEST_KAFKA_CLUSTER_ID'],s.receipt['cluster_id'])
        self.assertEqual(f.test_envs[0]['NOTIFICATION_TEST_SOURCE'],'a'*40)
        self.assertLessEqual(s.receipt['elapsed_seconds'],300)

    def test_moderation_kafka_failure_skip_timeout_and_port_mismatch_cleanup(self):
        for fail,timeout in [('test',None),('skip',None),('port',None),(None,'/opt/bitnami/kafka/bin/kafka-topics.sh')]:
            code,s,f=self.execute(fail=fail,timeout=timeout,plan='moderation-kafka',root=self.feature_root('moderation-kafka'))
            self.assertNotEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
            self.assertFalse(f.exists)
            self.assertEqual(sum(a[:4]==['docker','--context','default','create'] for a,_ in f.calls),1)
            self.assertLessEqual(s.receipt['elapsed_seconds'],300)

    def test_c06_registered_separately_and_full_budget_reserved(self):
        root=self.feature_root('realtime-performance');code,s,f=self.execute(plan='realtime-performance',root=root)
        self.assertEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
        names=[a[a.index('-test.run')+1] for a,_ in f.calls if '-test.run' in a]
        self.assertEqual(names,['^TestRealtimePerformanceAcceptance$'])
        test=next((a,limit) for a,limit in f.calls if '-test.run' in a)
        self.assertIn('-test.timeout=220s',test[0]);self.assertEqual(test[1],225)
        compile=next(a for a,_ in f.calls if a[:2]==['go','test'])
        self.assertIn('-tags=notification_fixture',compile);self.assertIn('-race',compile)
        self.assertEqual(40+225+5+30,300)
        budget=s.receipt['c06_budget_seconds']
        self.assertEqual(budget['wrapper'],210);self.assertEqual(budget['round'],15);self.assertEqual(budget['rounds'],10)
        stages=[x['stage'] for x in s.receipt['commands']]
        self.assertLess(stages.index('c06_lifecycle'),stages.index('docker_context'))
        self.assertLess(stages.index('c06_ready_ancestor'),stages.index('create'))
        self.assertEqual(s.receipt['c06_observations']['samples'],60)
        self.assertFalse(s.receipt['c06_observations']['browser_nfr_p05_accepted'])
        self.assertTrue(s.receipt['c06_process_listener_cleanup_verified'])
        self.assertLess(stages.index('c06_process_listener_cleanup'),stages.index('cleanup_remove'))
        self.assertIn(['git','status','--porcelain'],[a for a,_ in f.calls]) # Including lifecycle receipts, not only runtime source.

    def test_c06_live_process_or_listener_fails_independently_of_passing_measurement(self):
        root=self.feature_root('realtime-performance');code,s,f=self.execute(plan='realtime-performance',root=root,fail='c06_cleanup')
        self.assertNotEqual(code,0);self.assertTrue(s.receipt['cleanup_verified']);self.assertFalse(f.exists)
        self.assertIsNone(s.receipt['c06_process_listener_cleanup_verified'])

    def test_c06_mismatched_local_image_fails_without_pull_build_or_container(self):
        root=self.feature_root('realtime-performance');code,s,f=self.execute(plan='realtime-performance',root=root,fail='c06_image')
        self.assertNotEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
        self.assertFalse(any(a[:4]==['docker','--context','default','create'] for a,_ in f.calls))
        self.assertFalse(any('pull' in a or 'build' in a for a,_ in f.calls))

    def test_c06_missing_fready_c05_or_measurement_authority_refuses_before_engine(self):
        for missing in ['fready','c05','measurement']:
            root=self.feature_root('realtime-performance')
            if missing=='fready':(root/'docs/architecture/notification/ledger.json').write_text(json.dumps({'foundation':{'published':False,'ready_commit':None}}))
            if missing=='c05':(root/'docs/architecture/notification/children/add-notification-realtime.json').write_text(json.dumps({'tasks':{'C05':{'status':'pending','evidence':None}}}))
            env={'SLICE':'realtime-performance','NOTIFICATION_FIXTURE_ALLOW':'1','NOTIFICATION_RESOURCE_AUTH_REF':'synthetic','NOTIFICATION_C06_MEASUREMENT_ALLOW':'1','NOTIFICATION_C06_MEASUREMENT_AUTH_REF':'synthetic'}
            if missing=='measurement':del env['NOTIFICATION_C06_MEASUREMENT_ALLOW']
            calls=[];s=module.Supervisor(env,root=root,runner=lambda *a,**k:calls.append(a))
            with self.assertRaises(module.FixtureFailure):s.run()
            self.assertEqual(calls,[])

    def test_c06_compilation_cannot_consume_measurement_reserve(self):
        root=self.feature_root('realtime-performance');code,s,f=self.execute(plan='realtime-performance',root=root,timeout='-race')
        self.assertNotEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
        compile=next(limit for a,limit in f.calls if a[:2]==['go','test'])
        self.assertLessEqual(compile,40)
        self.assertFalse(any('-test.run' in a or 'create' in a for a,_ in f.calls))
        self.assertLessEqual(s.receipt['elapsed_seconds'],300)

    def test_c06_test_timeout_preserves_independent_cleanup_without_retry(self):
        root=self.feature_root('realtime-performance');code,s,f=self.execute(plan='realtime-performance',root=root,timeout='-test.timeout=220s')
        self.assertNotEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
        self.assertEqual(sum(a[:4]==['docker','--context','default','create'] for a,_ in f.calls),1)
        self.assertLessEqual(s.receipt['elapsed_seconds'],300)

    def assert_c06_failure_diagnostics(self,mode):
        root=self.feature_root('realtime-performance');code,s,f=self.execute(plan='realtime-performance',root=root,fail=mode)
        self.assertNotEqual(code,0);self.assertTrue(s.receipt['cleanup_verified']);self.assertFalse(f.exists)
        self.assertEqual(s.receipt['cleanup_scope'],'container_only')
        self.assertIsNone(s.receipt['c06_process_listener_cleanup_verified'])
        self.assertEqual(s.receipt['c06_process_listener_cleanup_status'],'unconfirmed_no_retry_until_independently_verified')
        evidence=s.receipt['c06_measurement_evidence'];self.assertEqual(evidence['status'],'incomplete')
        self.assertNotIn('c06_observations',s.receipt) # Never manufacture acceptance from partial/failed output.
        diagnostic=evidence['diagnostics'];data=(s.state/diagnostic['path']).read_bytes();log=data.decode()
        self.assertEqual(diagnostic['capture'],'all_available_output')
        self.assertEqual(diagnostic['sha256'],hashlib.sha256(data).hexdigest());self.assertEqual(diagnostic['bytes'],len(data))
        tests=[(a,limit) for a,limit in f.calls if '-test.run' in a];self.assertEqual(len(tests),1);self.assertEqual(tests[0][1],225)
        self.assertEqual(sum(a[:4]==['docker','--context','default','create'] for a,_ in f.calls),1)
        self.assertLessEqual(s.receipt['elapsed_seconds'],300)
        if mode=='timeout_no_output':
            self.assertEqual(evidence['captured_sample_records'],0)
            self.assertFalse(diagnostic['stdout_available']);self.assertFalse(diagnostic['stderr_available'])
        else:
            self.assertGreater(len(data),32768);self.assertEqual(evidence['captured_sample_records'],60)
            self.assertIn('C06 sample owner=0 tab=0 round=0',log);self.assertIn('C06 sample owner=1 tab=2 round=9',log)
            self.assertIn('diagnostic-start\n'+'x'*20000,log);self.assertIn('last-output\u03bc [redacted]',log)
            self.assertIn('stderr-start\n'+'y'*17000,log);self.assertIn('last-error [redacted]',log)
            for key in ('POSTGRES_PASSWORD','NOTIFICATION_TEST_PASSWORD'):self.assertNotIn(f.test_envs[-1][key],log)
            self.assertTrue(diagnostic['stdout_available']);self.assertTrue(diagnostic['stderr_available'])

    def test_c06_nonzero_exit_keeps_all_samples_and_sanitized_diagnostics(self):
        self.assert_c06_failure_diagnostics('diagnostics_failure')

    def test_c06_timeout_keeps_all_available_byte_streams_and_incomplete_status(self):
        self.assert_c06_failure_diagnostics('diagnostics_timeout')

    def test_c06_timeout_without_output_explicitly_records_unavailable_streams(self):
        self.assert_c06_failure_diagnostics('timeout_no_output')

    def test_runner_timeout_kills_drains_and_joins_without_duplicate_prefix(self):
        process=mock.Mock(pid=12345)
        process.communicate.side_effect=[subprocess.TimeoutExpired(['synthetic'],225,output=b'prefix'),('prefix\nfinal-sample','stderr-final')]
        with mock.patch.object(module.subprocess,'Popen',return_value=process),mock.patch.object(module.os,'killpg') as kill:
            with self.assertRaises(subprocess.TimeoutExpired) as caught:module.Runner()(['synthetic'],timeout=225,env={},cwd=ROOT)
        self.assertEqual(caught.exception.output,'prefix\nfinal-sample');self.assertEqual(caught.exception.stderr,'stderr-final')
        kill.assert_called_once_with(12345,module.signal.SIGKILL)
        self.assertEqual(process.communicate.call_args_list,[mock.call(None,timeout=222),mock.call(timeout=2)])
        self.assertEqual(222+2+1,225) # Drain/join do not borrow from the30s cleanup reserve.
        process.stdout.close.assert_not_called();process.stderr.close.assert_not_called()

    def test_runner_drain_deadline_keeps_available_output_and_closes_inherited_pipes(self):
        process=mock.Mock(pid=12345)
        process.communicate.side_effect=[subprocess.TimeoutExpired(['synthetic'],225),subprocess.TimeoutExpired(['synthetic'],2,output=b'prefix\nlast-sample',stderr=b'last-error')]
        with mock.patch.object(module.subprocess,'Popen',return_value=process),mock.patch.object(module.os,'killpg') as kill:
            with self.assertRaises(subprocess.TimeoutExpired) as caught:module.Runner()(['synthetic'],timeout=225,env={},cwd=ROOT)
        self.assertEqual(caught.exception.output,b'prefix\nlast-sample');self.assertEqual(caught.exception.stderr,b'last-error')
        process.stdout.close.assert_called_once();process.stderr.close.assert_called_once();process.wait.assert_called_once_with(timeout=1)
        kill.assert_called_once_with(12345,module.signal.SIGKILL);self.assertEqual(process.communicate.call_count,2)

    def test_runner_drain_without_new_output_preserves_initial_capture(self):
        process=mock.Mock(pid=12345)
        process.communicate.side_effect=[subprocess.TimeoutExpired(['synthetic'],225,output=b'initial-sample',stderr=b'initial-error'),subprocess.TimeoutExpired(['synthetic'],2)]
        with mock.patch.object(module.subprocess,'Popen',return_value=process),mock.patch.object(module.os,'killpg'):
            with self.assertRaises(subprocess.TimeoutExpired) as caught:module.Runner()(['synthetic'],timeout=225,env={},cwd=ROOT)
        self.assertEqual(caught.exception.output,b'initial-sample');self.assertEqual(caught.exception.stderr,b'initial-error')
        process.wait.assert_called_once_with(timeout=1)

    def test_runner_timeout_drain_replaces_incomplete_utf8_without_losing_samples(self):
        # A real isolated pipe/decoder regression, not a DB fixture or benchmark.
        # The child writes partial codepoints then waits for the bounded group kill.
        import os,sys
        script="import os,signal; os.write(1,b'C06 sample owner=0 tab=0 round=0\\n\\xe2\\x82'); os.write(2,b'diagnostic-before-cut\\n\\xf0\\x9f'); signal.pause()"
        real_popen=subprocess.Popen;children=[]
        def spawn(*args,**kwargs):
            child=real_popen(*args,**kwargs);children.append(child);return child
        with mock.patch.object(module.subprocess,'Popen',side_effect=spawn) as started:
            with self.assertRaises(subprocess.TimeoutExpired) as caught:
                module.Runner()([sys.executable,'-c',script],timeout=2,env=dict(os.environ),cwd=ROOT)
        self.assertEqual(caught.exception.output,'C06 sample owner=0 tab=0 round=0\n\ufffd')
        self.assertEqual(caught.exception.stderr,'diagnostic-before-cut\n\ufffd')
        self.assertEqual(started.call_count,1)
        self.assertEqual(started.call_args.kwargs['encoding'],'utf-8')
        self.assertEqual(started.call_args.kwargs['errors'],'replace')
        self.assertEqual(children[0].returncode,-module.signal.SIGKILL) # communicate joined the exact isolated child.

    def test_c06_evidence_rejects_missing_duplicate_wrong_version_or_cut_short_samples(self):
        log=synthetic_c06_log()
        mutations=[log.replace('C06 sample owner=0 tab=0 round=0','C06 sample owner=0 tab=1 round=0',1),log.replace('version=101','version=102',1),log.replace('status=received','status=timeout',1),log.replace('round_cut_short=0','round_cut_short=1'),log.replace('rss_kernel_hwm=4000','rss_kernel_hwm=2999'),log.replace('peak_poll_reads=1','peak_poll_reads=2'),log.replace('budget=33554432','budget=33554431')]
        for bad in mutations:
            with self.assertRaises(module.FixtureFailure):module.c06_observations(bad)
        observation=module.c06_observations(log)
        self.assertEqual(observation['owner_round_commits'],20)
        self.assertEqual(observation['polling'][0]['polls_per_second'],0.5)
        self.assertEqual(observation['polling'][0]['poll_mean_ns'],1000000)
        self.assertEqual(observation['process_rss_kernel_hwm'],4000)

    def test_c06_nearest_rank_keeps_slow_tail_without_hiding_failure(self):
        log=synthetic_c06_log().replace('max_observed=2s','max_observed=11s')
        sample='latency=2s commit_ack=1ms'
        three=log.replace(sample,'latency=11s commit_ack=1ms',3).replace('over_target=0','over_target=3')
        self.assertEqual(module.c06_observations(three)['p95_ns'],2000000000)
        four=log.replace(sample,'latency=11s commit_ack=1ms',4).replace('over_target=0','over_target=4').replace('p95=2s','p95=11s')
        with self.assertRaises(module.FixtureFailure):module.c06_observations(four)

    def test_auth_candidate_requires_separate_authority_before_engine(self):
        for extra in [{},{'AUTH_DIRECTORY_FIXTURE_ALLOW':'1','AUTH_DIRECTORY_RESOURCE_AUTH_REF':'wrong'}]:
            calls=[];env={'NOTIFICATION_FIXTURE_ALLOW':'1','NOTIFICATION_RESOURCE_AUTH_REF':'synthetic','SLICE':'auth-directory-candidate',**extra}
            s=module.Supervisor(env,runner=lambda *a,**k:calls.append(a))
            with self.assertRaisesRegex(module.FixtureFailure,'Separate exact-source Auth'):s.run()
            self.assertEqual(calls,[])

    def test_auth_candidate_missing_named_source_never_falls_back(self):
        calls=[];env={'NOTIFICATION_FIXTURE_ALLOW':'1','NOTIFICATION_RESOURCE_AUTH_REF':'synthetic','AUTH_DIRECTORY_FIXTURE_ALLOW':'1','AUTH_DIRECTORY_RESOURCE_AUTH_REF':'synthetic','SLICE':'auth-directory-candidate'}
        from unittest import mock
        with mock.patch.dict(module.PLANS,{'auth-directory-candidate':('./services/auth/internal/adapter/outbound/persistence/postgres',[],{'TestMissingAuthOwnerSQL':'moderator_directory_live_test.go'})}):
            with self.assertRaisesRegex(module.FixtureFailure,'Missing actual auth-directory-candidate'):module.Supervisor(env,runner=lambda *a,**k:calls.append(a)).run()
        self.assertEqual(calls,[])

    def test_auth_candidate_isolated_db_groups_and_temporary_migration_only(self):
        code,s,f=self.execute(plan='auth-directory-candidate');self.assertEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
        tests=[a[a.index('-test.run')+1].strip('^$') for a,_ in f.calls if '-test.run' in a]
        self.assertEqual(tests,module.AUTH_DIRECTORY_TESTS);self.assertTrue(s.receipt['candidate_only'])
        compile=next(a for a,_ in f.calls if a[:2]==['go','test']);self.assertEqual(compile[-1],'./services/auth/internal/adapter/outbound/persistence/postgres')
        self.assertFalse(any('notification_db' in a or 'down' in a or 'pull' in a or 'build' in a for a,_ in f.calls))
        self.assertEqual((s.state/'auth-candidate-migrations/00002_moderator_snapshots.sql').read_bytes(),(ROOT/module.AUTH_DIRECTORY_CANDIDATE/'00002_moderator_snapshots.candidate.sql').read_bytes())
        self.assertIn(str(module.AUTH_DIRECTORY_CANDIDATE/'fixture-grants.candidate.sql'),s.receipt['artifact_sha256'])
        self.assertLessEqual(s.receipt['elapsed_seconds'],300)

    def test_auth_candidate_failure_and_timeout_cleanup_without_retry(self):
        for options in [{'fail':'test'},{'timeout':'-test.timeout=90s'}]:
            code,s,f=self.execute(plan='auth-directory-candidate',**options);self.assertNotEqual(code,0);self.assertTrue(s.receipt['cleanup_verified']);self.assertFalse(f.exists)
            self.assertEqual(sum(a[:4]==['docker','--context','default','create'] for a,_ in f.calls),1)
            self.assertLessEqual(s.receipt['elapsed_seconds'],300)

    def test_image_observation_count_and_graph_reject_before_fixture_or_compile(self):
        actual=json.loads((ROOT/'scripts/notification/testdata/postgres-15.6/index-inspect.json').read_text())
        for image in [[],[actual,actual],actual,[{'Id':actual['Id']}]]:
            with self.subTest(shape=type(image).__name__):
                code,s,f=self.execute(image=image)
                self.assertNotEqual(code,0)
                self.assertTrue(s.receipt['cleanup_verified'])
                self.assertFalse(any(c[:4]==['docker','--context','default','create'] or c[:2]==['go','test'] for c,_ in f.calls))

    def test_common_image_call_preserves_actual_index_id_in_create_and_receipt(self):
        code,s,f=self.execute()
        self.assertEqual(code,0)
        identity=s.receipt['image_identity']
        self.assertEqual(identity['representation'],'index_backed')
        self.assertEqual(identity['observed_id'],s.receipt['image_id'])
        self.assertNotEqual(identity['observed_id'],identity['verified_config'])
        create=next(c for c,_ in f.calls if c[:4]==['docker','--context','default','create'])
        self.assertEqual(create[-1],identity['observed_id'])

    def test_joint_inbox_realtime_selects_only_actual_committed_flow(self):
        code,s,f=self.execute(plan='inbox-realtime')
        self.assertEqual(code,0);self.assertTrue(s.receipt['cleanup_verified'])
        names=[a[a.index('-test.run')+1] for a,_ in f.calls if '-test.run' in a]
        self.assertEqual(names,['^TestInboxRealtimeCommittedFlow$'])
        compile=next(a for a,_ in f.calls if a[:2]==['go','test'])
        self.assertEqual(compile[-1],module.POSTGRES_PACKAGE)
        self.assertNotIn('-tags=notification_fixture',compile)
        self.assertFalse(any('down' in a or 'version_rejection' in a for a,_ in f.calls))
        catalog=next(a for a,_ in f.calls if any('FROM pg_tables' in part for part in a))
        expected=20 if (ROOT/'services/notification/migrations/00004_digest_coordination.sql').exists() else 12
        self.assertIn('count(*)='+str(expected),' '.join(catalog))
        self.assertIn('notification_db',catalog)
        self.assertIn('image_identity',s.receipt)

    def test_email_delivery_hashes_managed_owner_sql_before_grant_checks(self):
        code,s,_=self.execute(plan='email-delivery')
        self.assertEqual(code,0)
        stages=[c['stage'] for c in s.receipt['commands']]
        self.assertLess(stages.index('managed_control'),stages.index('managed_ownership'))
        self.assertLess(stages.index('managed_ownership'),stages.index('managed_grants'))
        self.assertLess(stages.index('managed_grants'),stages.index('TestManagedDeliveryRoleSQL'))
        owner='infra/postgres/managed/owner.sql'
        self.assertEqual(s.receipt['artifact_sha256'][owner],hashlib.sha256((ROOT/owner).read_bytes()).hexdigest())
        self.assertTrue(s.receipt['cleanup_verified'])

    def test_coordination_runs_managed_setup_only_after_ordinary_sql_groups(self):
        code,s,f=self.execute(plan='coordination')
        self.assertEqual(code,0)
        stages=[c['stage'] for c in s.receipt['commands']]
        ordinary=['TestDigestNumberedPrefixFanoutSQL','TestCoordinationRuntimePrivilegesSQL',
                  'TestModerationSQLAtomicity','TestModerationSQLReplayAndConflict','TestModerationSQLPrivacy']
        self.assertEqual([stage for stage in stages if stage.startswith('Test')],ordinary+['TestManagedRuntimeRoleSQL'])
        self.assertLess(stages.index(ordinary[-1]),stages.index('managed_identities'))
        self.assertLess(stages.index('managed_control'),stages.index('managed_ownership'))
        self.assertLess(stages.index('managed_ownership'),stages.index('managed_grants'))
        ownership=next(a[-1] for a,_ in f.calls if 'ALTER TABLE %s OWNER TO notification_owner' in a[-1])
        self.assertEqual(ownership.count("'public'::regnamespace"),2)
        self.assertIn('ALTER FUNCTION %s OWNER TO notification_owner',ownership)
        self.assertIn('REVOKE EXECUTE ON FUNCTION public.notification_lock_position(text,integer,bigint) FROM notification_app',ownership)
        self.assertLess(stages.index('managed_grants'),stages.index('TestManagedRuntimeRoleSQL'))
        self.assertIn('infra/postgres/managed/owner.sql',s.receipt['artifact_sha256'])
        catalog=next(a for a,_ in f.calls if any('FROM pg_tables' in part for part in a))
        self.assertIn('count(*)=20',' '.join(catalog))
        if (ROOT/'services/notification/migrations/00005_email_delivery.sql').exists():
            migrate=next(a for a,_ in f.calls if '-dir' in a and 'postgres' in a)
            self.assertEqual(migrate[-2:], ['up-to','4'])
            self.assertNotIn('services/notification/migrations/00005_email_delivery.sql',s.receipt['artifact_sha256'])
        self.assertTrue(s.receipt['cleanup_verified'])


class CombinedFake:
    ARTIFACT_BYTES={
        'problem-postgres.test':b'synthetic problem SQL test binary',
        'notification-postgres.test':b'synthetic notification SQL test binary',
        'problem-service':b'synthetic Problem sender binary',
    }
    def __init__(self,clock):
        self.clock=clock;self.supervisor=None;self.label='';self.cleanup=False
        self.calls=[];self.resources={'postgres':False,'kafka':False}
        self.cleanup_removed=[];self.inspect_order=[];self.fail_remove_for=None;self.foreign=False
        self.postgres_mounts=[];self.postgres_args=None;self.pg_inspection=None
        self.history='0,1,2,3,4,5';self.paired_output=None;self.paired_failure=False;self.proof_fault=None
        self.source_sha='a'*40;self.tree_sha='b'*40;self.go_version='go version go1.25.8 linux/amd64\n'
        self.dirty_after_compile=False

    def __call__(self,args,*,timeout,env,cwd,input=None):
        args=list(args);self.clock.value+=0.1
        call={'label':self.label,'args':args,'timeout':timeout,'env':dict(env),
              'input':input,'cleanup':self.cleanup,'cwd':cwd}
        self.calls.append(call)
        if args[:3]==['git','rev-parse','HEAD']:return self.source_sha+'\n'
        if args[:3]==['git','rev-parse','HEAD^{tree}']:return self.tree_sha+'\n'
        if self.label=='event_inventory':
            return subprocess.check_output(['git','ls-tree','-r','-z','HEAD','--','docs/architecture/contracts/events'],cwd=ROOT,text=True)
        if self.label=='source_clean_after_compile' and self.dirty_after_compile:return ' M services/problem/go.sum\n'
        if args[:3]==['git','status','--porcelain','--untracked-files=normal']:return ''
        if args[:3]==['docker','context','inspect']:return 'unix:///var/run/docker.sock\n'
        if args[:3]==['docker','--context','default']:
            command=args[3] if len(args)>3 else ''
            if command=='ps':return ''
            if command=='image' and self.label=='image_kafka':return json.dumps([{'Id':'sha256:'+'c'*64}])
            if command=='image' and self.label=='image_postgres':
                observation=json.loads((ROOT/'scripts/notification/testdata/postgres-15.6/index-inspect.json').read_text())
                return json.dumps([observation])
            if command=='create' and self.label=='postgres_create':
                self.resources['postgres']=True;self.postgres_args=args
                goose_arg=args[args.index('--mount')+1]
                migrations=[args[i+1] for i,value in enumerate(args) if value=='--mount']
                self.postgres_mounts=[{'Type':'bind','Source':value.split('source=',1)[1].split(',target=',1)[0],
                    'Destination':value.split(',target=',1)[1].split(',readonly',1)[0],'RW':False} for value in migrations]
                return 'f'*64
            if command=='container':
                match=next((resource for resource,name in [('postgres',self.supervisor.name),('kafka',self.supervisor.kafka_name)]
                    if 'name=^/'+name+'$' in ' '.join(args)),None)
                if match is None:raise AssertionError('unexpected container-name selector: '+repr(args))
                self.inspect_order.append(match) if self.cleanup and self.label.endswith('_inspect') else None
                return json.dumps({'ID':self.PG_ID if match=='postgres' else self.KAFKA_ID})+'\n' if self.resources[match] else ''
            if command=='inspect':
                name=args[-1]
                resource='kafka' if name==self.supervisor.kafka_name else 'postgres'
                source=self.supervisor.receipt.get('source_sha') or self.supervisor.env.get('PROBLEM_MODERATION_COMBINED_SOURCE_SHA')
                labels={'astracode.notification.owner':('foreign-token' if self.foreign else self.supervisor.token),
                        'astracode.notification.fixture':source}
                record={'Id':self.KAFKA_ID if resource=='kafka' else self.PG_ID,'Image':self.PG_IMAGE,
                    'Config':{'Labels':labels},'HostConfig':{'NanoCpus':1000000000,'Memory':536870912,
                    'MemorySwap':536870912,'Tmpfs':{'/var/lib/postgresql/data':'rw,nosuid,nodev,size=268435456'},
                    'NetworkMode':'none','Binds':None,'PortBindings':None,'PidsLimit':128,'ShmSize':67108864},
                    'Mounts':self.postgres_mounts if resource=='postgres' else []}
                if resource=='postgres':self.pg_inspection=record
                return json.dumps([record])
            if command=='rm':
                resource='kafka' if self.label=='cleanup_kafka_remove' else 'postgres'
                if self.fail_remove_for==resource:raise module.FixtureFailure('synthetic '+resource+' removal failure')
                self.resources[resource]=False;self.cleanup_removed.append({'name':resource,'id':args[-1]});return ''
        if args[:2]==['go','version']:return self.go_version
        if args[:2]==['go','-C'] and '-o' in args:
            output=Path(args[args.index('-o')+1]);output.write_bytes(self.ARTIFACT_BYTES[output.name])
            return ''
        if len(args)>1 and args[1]=='-test.list':return args[2].strip('^$')+'\n'
        if self.label=='notification_history':return self.history+'\n'
        if self.label=='paired_authenticated_kafka':
            self.resources['kafka']=True
            if self.paired_output is not None:return self.paired_output
            output=self.paired_proof_output()
            if self.paired_failure:raise module.CommandFailure(1,output+'--- SKIP: synthetic selector\n','synthetic selector failure')
            return output
        return ''

    def paired_proof_output(self):
        assets=self.supervisor.kafka_work/'events'
        asset_files=sorted(path for path in assets.rglob('*') if path.is_file())
        event_manifest=''.join(hashlib.sha256(path.read_bytes()).hexdigest()+'  ./'+str(path.relative_to(assets))+'\n' for path in asset_files)
        binary_manifest=''.join(self.supervisor.receipt['artifact_binaries'][name]+'  '+name+'\n'
            for name in ('problem-postgres.test','notification-postgres.test','problem-service'))
        resource={'container_id':self.KAFKA_ID,'name':self.supervisor.kafka_name,
            'image_id':self.supervisor.receipt['kafka_image_id'],'network_mode':'container:'+self.PG_ID,
            'nano_cpus':1000000000,'memory_bytes':536870912,'memory_swap_bytes':536870912,'pids_limit':128,'shm_size':67108864,
            'tmpfs':{'/bitnami/kafka':'rw,nosuid,nodev,size=192m,uid=1001,gid=1001'},
            'published_ports':0,'read_only_mounts':sorted(['/fixture-input','/fixture/clients',
                '/fixture/committed-moderation.json','/fixture-artifacts',
                '/go-judge-system/docs/architecture/contracts/events']),'uid':1001}
        asset_proof={'uid':1001,'event_manifest_sha256':hashlib.sha256(event_manifest.encode()).hexdigest(),
            'binary_manifest_sha256':hashlib.sha256(binary_manifest.encode()).hexdigest()}
        if self.proof_fault=='tampered-resource':resource['published_ports']=1
        if self.proof_fault=='tampered-pids':resource['pids_limit']=0
        resource_line='' if self.proof_fault=='missing-resource' else 'KAFKA_FIXTURE_RESOURCES='+json.dumps(resource)+'\n'
        if self.proof_fault=='duplicate-resource':resource_line+=resource_line
        if self.proof_fault=='tampered-assets':asset_proof['event_manifest_sha256']='0'*64
        if self.proof_fault=='tampered-binaries':asset_proof['binary_manifest_sha256']='0'*64
        assets_line='' if self.proof_fault=='missing-assets' else 'KAFKA_FIXTURE_ASSETS='+json.dumps(asset_proof)+'\n'
        witness='not-a-sha256' if self.proof_fault=='tampered-witness' else '1'*64
        witness_line='' if self.proof_fault=='missing-witness' else 'KAFKA_FIXTURE_WITNESS_SHA256='+witness+'\n'
        accepted='PASS exact Problem producer witness and Notification durable replay selectors\n'
        if self.proof_fault=='missing-pass':accepted='--- SKIP: synthetic exact selector\n'
        if self.proof_fault=='duplicate-pass':accepted+=accepted
        created='KAFKA_FIXTURE_CREATED='+self.supervisor.kafka_name+'\n'
        if self.proof_fault=='duplicate-created':created+=created
        return created+resource_line+assets_line+witness_line+accepted

    PG_ID='f'*64
    KAFKA_ID='e'*64
    PG_IMAGE='sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec'


class CombinedSafety(unittest.TestCase):
    SOURCE='a'*40
    TREE='b'*40
    PG_ID='d'*64
    KAFKA_ID='e'*64
    PG_IMAGE='sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec'

    def setUp(self):
        self.temp=tempfile.TemporaryDirectory(prefix='notification-paired-synthetic-')
        self.addCleanup(self.temp.cleanup)
        self.state=Path(self.temp.name)/'state'
        self.clock=Clock()
        self.runner=CombinedFake(self.clock)
        self.env={
            'SLICE':'moderation-combined',
            'NOTIFICATION_FIXTURE_ALLOW':'1',
            'NOTIFICATION_RESOURCE_AUTH_REF':'synthetic-auth-ref',
            'PROBLEM_MODERATION_COMBINED_ALLOW':'1',
            'PROBLEM_MODERATION_COMBINED_RESOURCE_AUTH_REF':'synthetic-auth-ref',
            'PROBLEM_MODERATION_COMBINED_SOURCE_SHA':self.SOURCE,
            'PROBLEM_MODERATION_COMBINED_GOOSE':'/synthetic/goose',
            'GOPROXY':'off','GOSUMDB':'off',
        }
        seal_env={
            'problem-postgres.test':'PROBLEM_MODERATION_COMBINED_PROBLEM_TEST_SHA256',
            'notification-postgres.test':'PROBLEM_MODERATION_COMBINED_NOTIFICATION_TEST_SHA256',
            'problem-service':'PROBLEM_MODERATION_COMBINED_PROBLEM_BINARY_SHA256',
        }
        for name,key in seal_env.items():
            self.env[key]=hashlib.sha256(CombinedFake.ARTIFACT_BYTES[name]).hexdigest()
        self.supervisor=module.Supervisor(self.env,runner=self.runner,clock=self.clock,
            root=ROOT,state=self.state,lock_path=Path(self.temp.name)/'fixture.lock')
        self.runner.supervisor=self.supervisor
        self.bind_runner(self.supervisor,self.runner)
        self.goose=Path(self.temp.name)/'synthetic-goose'
        self.goose.write_bytes(b'synthetic Goose bytes; never executable')
        self.env['PROBLEM_MODERATION_COMBINED_GOOSE']=str(self.goose)
        self.supervisor.env['PROBLEM_MODERATION_COMBINED_GOOSE']=str(self.goose)

    @staticmethod
    def bind_runner(supervisor,runner):
        original=supervisor.command
        def record(label,args,**kwargs):
            runner.label=label;runner.cleanup=kwargs.get('cleanup',False)
            return original(label,args,**kwargs)
        supervisor.command=record

    def run_with_synthetic_goose_digest(self):
        digest=hashlib.sha256(self.goose.read_bytes()).hexdigest()
        with mock.patch.object(module,'GOOSE_330_SHA256',digest):
            return self.supervisor.run()

    def test_event_mount_matches_only_regular_committed_blobs(self):
        source=self.state/'docs/architecture/contracts/events'
        (source/'checks/node_modules').mkdir(parents=True)
        (source/'checks/node_modules/ignored').write_bytes(b'not enrolled')
        inventory=''
        for name in ('registry.json','envelope.schema.json','checks/test.json'):
            path=source/name
            path.write_bytes(b'{}')
            oid=hashlib.sha1(b'blob 2\0{}',usedforsecurity=False).hexdigest()
            inventory+=f'100644 blob {oid}\t{path.relative_to(self.state)}\0'
        target=self.state/'mounted'
        hashes=module.stage_event_assets(self.state,target,inventory)
        self.assertEqual(len(hashes),3)
        self.assertFalse((target/'checks/node_modules').exists())
        self.assertEqual((target/'checks').stat().st_mode & 0o777,0o750)
        self.assertEqual((target/'checks/test.json').stat().st_mode & 0o777,0o640)
        (source/'registry.json').write_bytes(b'changed')
        with self.assertRaises(module.FixtureFailure):
            module.stage_event_assets(self.state,self.state/'changed',inventory)
        with self.assertRaises(module.FixtureFailure):
            module.stage_event_assets(self.state,self.state/'symlink',inventory.replace('100644','120000'))

    def test_combined_kafka_launch_enforces_observed_limits(self):
        import shlex
        script=(ROOT/'infra/kubernetes/tests/test-kafka-auth-profile.sh').read_text()
        args=next(line.strip() for line in script.splitlines()
                  if line.strip().startswith('container_args=(--memory-swap '))
        flags=shlex.split(args.removeprefix('container_args=(').removesuffix(')'))
        self.assertEqual(flags, ['--memory-swap','512m','--pids-limit','128','--shm-size','64m','--user','1001'])
        launch=next(line for line in script.splitlines() if line.startswith('container=$('))
        self.assertIn('"${container_args[@]}" --cpus 1 --memory 512m',launch)

    def test_combined_resolve_plan_binds_two_exact_owner_selectors(self):
        packages,flags,names,files=module.resolve_plan(ROOT,'moderation-combined')
        self.assertEqual(packages,(module.COMBINED_TESTS['problem'][0],module.COMBINED_TESTS['notification'][0]))
        self.assertEqual(flags,[])
        self.assertEqual(names,[module.COMBINED_TESTS[k][1] for k in ('problem','notification')])
        self.assertEqual([p.name for p in files],[module.COMBINED_TESTS[k][2] for k in ('problem','notification')])
        for path,test in zip(files,names):
            self.assertRegex(path.read_text(),r'(?m)^func '+test+r'\(',msg=str(path))

    def test_run_dispatches_combined_mode_to_combined_authority_path(self):
        marker=object()
        with mock.patch.object(module.Supervisor,'run_moderation_combined',return_value=marker) as paired, \
             mock.patch.object(module,'resolve_plan',side_effect=AssertionError('legacy plan reached')):
            result=self.supervisor.run()
        self.assertIs(result,marker)
        paired.assert_called_once_with()

    def test_missing_or_nonmatching_paired_authority_fails_before_any_runner_call(self):
        for changes in (
            {'PROBLEM_MODERATION_COMBINED_ALLOW':None},
            {'PROBLEM_MODERATION_COMBINED_RESOURCE_AUTH_REF':'other-ref'},
            {'PROBLEM_MODERATION_COMBINED_SOURCE_SHA':None},
        ):
            with self.subTest(changes=changes):
                env=dict(self.env)
                for key,value in changes.items():
                    if value is None:env.pop(key,None)
                    else:env[key]=value
                calls=[]
                supervisor=module.Supervisor(env,runner=lambda *a,**k:calls.append((a,k)),
                    clock=self.clock,root=ROOT,state=Path(self.temp.name)/'preflight',
                    lock_path=Path(self.temp.name)/'preflight.lock')
                with self.assertRaises(module.FixtureFailure):supervisor.run()
                self.assertEqual(calls,[])

    def test_external_binary_seals_are_required_and_well_formed_before_engine_access(self):
        keys=('PROBLEM_MODERATION_COMBINED_PROBLEM_TEST_SHA256',
              'PROBLEM_MODERATION_COMBINED_NOTIFICATION_TEST_SHA256',
              'PROBLEM_MODERATION_COMBINED_PROBLEM_BINARY_SHA256')
        for key in keys:
            original=self.supervisor.env[key]
            for invalid in (None,'A'*64,'g'*64,'short'):
                with self.subTest(key=key,value=invalid):
                    if invalid is None:self.supervisor.env.pop(key,None)
                    else:self.supervisor.env[key]=invalid
                    with self.assertRaisesRegex(module.FixtureFailure,'externally sealed paired artifact'):
                        self.supervisor.run()
                    self.assertEqual(self.runner.calls,[])
                    self.supervisor.env[key]=original

    def test_each_artifact_hash_must_match_operator_seal_before_intent_or_create(self):
        bindings={
            'problem-postgres.test':'PROBLEM_MODERATION_COMBINED_PROBLEM_TEST_SHA256',
            'notification-postgres.test':'PROBLEM_MODERATION_COMBINED_NOTIFICATION_TEST_SHA256',
            'problem-service':'PROBLEM_MODERATION_COMBINED_PROBLEM_BINARY_SHA256',
        }
        for name,key in bindings.items():
            with self.subTest(artifact=name):
                case=CombinedSafety();case.setUp()
                try:
                    case.supervisor.env[key]='0'*64
                    code=case.run_with_synthetic_goose_digest()
                    self.assertNotEqual(code,0)
                    self.assertEqual(case.supervisor.receipt['fixture_result'],'failed')
                    seal=case.supervisor.receipt['artifact_hash_seal']
                    self.assertEqual(seal['expected'][name],'0'*64)
                    self.assertEqual(seal['actual'][name],hashlib.sha256(CombinedFake.ARTIFACT_BYTES[name]).hexdigest())
                    self.assertFalse((case.state/'intent.json').exists())
                    self.assertFalse(any(call['label']=='postgres_create' for call in case.runner.calls))
                finally:case.doCleanups()

    def test_run_rejects_wrong_source_binding_before_docker(self):
        self.env['PROBLEM_MODERATION_COMBINED_SOURCE_SHA']='0'*40
        self.supervisor.env['PROBLEM_MODERATION_COMBINED_SOURCE_SHA']='0'*40
        code=self.run_with_synthetic_goose_digest()
        self.assertNotEqual(code,0)
        self.assertEqual(self.supervisor.receipt['fixture_result'],'failed')
        self.assertFalse(any(call['args'][:3]==['docker','--context','default'] or call['args'][:3]==['docker','context','inspect'] for call in self.runner.calls))

    def test_invalid_tree_and_host_toolchain_fail_before_docker(self):
        for fault in ('tree','toolchain'):
            with self.subTest(fault=fault):
                case=CombinedSafety();case.setUp()
                try:
                    if fault=='tree':case.runner.tree_sha='not-a-tree'
                    else:case.runner.go_version='go version go1.27.0 linux/amd64\n'
                    code=case.run_with_synthetic_goose_digest()
                    self.assertNotEqual(code,0)
                    self.assertEqual(case.supervisor.receipt['fixture_result'],'failed')
                    self.assertFalse(any(call['args'][:3]==['docker','--context','default'] or call['args'][:3]==['docker','context','inspect'] for call in case.runner.calls))
                finally:case.doCleanups()

    def test_compile_that_dirties_workspace_fails_before_container_create(self):
        self.runner.dirty_after_compile=True
        code=self.run_with_synthetic_goose_digest()
        self.assertNotEqual(code,0)
        self.assertEqual(self.supervisor.receipt['fixture_result'],'failed')
        self.assertTrue(any(call['label']=='source_clean_after_compile' for call in self.runner.calls))
        self.assertFalse(any(call['label']=='postgres_create' for call in self.runner.calls))

    def test_paired_success_uses_exact_artifacts_secrets_ro_mounts_and_acceptance(self):
        code=self.run_with_synthetic_goose_digest()
        receipt=self.supervisor.receipt
        self.assertEqual(code,0)
        self.assertEqual(receipt['fixture_result'],'passed')
        self.assertEqual(receipt['result'],'passed')
        self.assertTrue(receipt['cleanup_verified'])
        self.assertTrue(receipt['kafka_temp_cleanup_verified'])
        self.assertEqual(receipt['source_sha'],self.SOURCE)
        self.assertRegex(receipt['source_tree'],r'^[0-9a-f]{40}$')
        self.assertEqual(receipt['compilation_scope'],'source_bound_workspace_readonly')
        for path in ('go.work','go.work.sum','pkg/go.mod','pkg/go.sum'):
            self.assertIn(path,receipt['artifact_sha256'])
        labels=[call['label'] for call in self.runner.calls]
        self.assertIn('source_clean_after_compile',labels)
        compiled=[call for call in self.runner.calls if call['label'].startswith('compile_')]
        self.assertEqual(len(compiled),3)
        for call in compiled:
            self.assertEqual(call['env']['GOTOOLCHAIN'],'local')
            self.assertEqual(call['env']['GOWORK'],str(ROOT/'go.work'))
            self.assertEqual(call['env']['GOENV'],'off')
            self.assertEqual(call['env']['GOSUMDB'],'off')
        self.assertIn('-mod=readonly',next(call for call in compiled if call['label']=='compile_problem_test')['args'])
        self.assertEqual(receipt['artifact_hash_seal']['expected'],receipt['artifact_hash_seal']['actual'])
        self.assertEqual(receipt['goose_sha256'],hashlib.sha256(self.goose.read_bytes()).hexdigest())
        self.assertEqual(receipt['test_selectors'],{
            'problem':'^TestReviewLifecycleSQLAuthenticatedBroker$',
            'notification':'^TestCommittedModerationBrokerDurability$',
        })
        self.assertEqual(receipt['test_results']['problem'],'passed_exact_selector')
        self.assertEqual(receipt['test_results']['notification'],'passed_exact_selector')
        self.assertEqual(receipt['kafka_resource_observation']['published_ports'],0)
        self.assertEqual(receipt['asset_observation']['uid'],1001)
        self.assertRegex(receipt['committed_witness_sha256'],r'^[0-9a-f]{64}$')
        self.assertEqual(receipt['container_states']['postgres']['created_confirmed'],True)
        self.assertEqual(receipt['container_states']['kafka']['created_confirmed'],True)
        self.assertEqual(receipt['postgres_resource_observation']['Image'],receipt['postgres_image_identity']['observed_id'])
        self.assertEqual(receipt['postgres_resource_observation']['Mounts'],self.runner.postgres_mounts)
        self.assertIn(self.runner.pg_inspection['HostConfig']['PortBindings'],(None,{}))
        self.assertEqual(receipt['postgres_resource_observation']['NetworkMode'],'none')
        expected_mounts={
            (str(self.state/'paired-kafka-work'/'goose'),'/fixture/goose'),
            (str(ROOT/'services/problem/migrations'),'/fixture/problem-migrations'),
            (str(ROOT/'services/notification/migrations'),'/fixture/notification-migrations'),
        }
        self.assertEqual({(mount['Source'],mount['Destination']) for mount in self.runner.pg_inspection['Mounts']},expected_mounts)
        self.assertTrue(all(mount['Type']=='bind' and mount['RW'] is False for mount in self.runner.pg_inspection['Mounts']))
        history=next(call for call in self.runner.calls if call['label']=='notification_history')
        self.assertEqual(self.runner.history,'0,1,2,3,4,5')
        create=next(call for call in self.runner.calls if call['label']=='postgres_create')
        argv=create['args']
        self.assertIn('--pull',argv);self.assertEqual(argv[argv.index('--pull')+1],'never')
        self.assertEqual(argv[-1],receipt['postgres_image_identity']['observed_id'])
        self.assertNotIn('5432:5432',' '.join(argv))
        self.assertEqual(argv[argv.index('-e')+1],'POSTGRES_PASSWORD')
        self.assertNotIn(self.supervisor.env['POSTGRES_PASSWORD'],argv)
        role=next(call for call in self.runner.calls if call['label']=='notification_runtime_role')
        self.assertIn('\\getenv pw NOTIFICATION_TEST_PASSWORD',role['input'])
        self.assertIn('marker=AstraCode disposable Notification fixture:'+self.SOURCE,role['args'])
        self.assertIn("COMMENT ON DATABASE notification_db IS :'marker'",role['input'])
        self.assertNotIn(self.supervisor.env['NOTIFICATION_TEST_PASSWORD'],role['input'])
        self.assertIn('-e',role['args']);self.assertIn('NOTIFICATION_TEST_PASSWORD',role['args'])
        self.assertNotIn(self.supervisor.env['NOTIFICATION_TEST_PASSWORD'],role['args'])
        kafka=next(call for call in self.runner.calls if call['label']=='paired_authenticated_kafka')
        self.assertEqual(kafka['env']['ASTRACODE_REVIEW_KAFKA_COMBINED'],'1')
        self.assertEqual(kafka['env']['ASTRACODE_REVIEW_SOURCE_SHA'],self.SOURCE)
        self.assertNotIn(self.supervisor.env['NOTIFICATION_TEST_PASSWORD'],kafka['args'])
        self.assertNotIn('KAFKA_BOOTSTRAP_SERVER',kafka['env'])
        self.assertNotIn('ASTRACODE_KAFKA_FIXTURE_BROKERS',kafka['env'])
        labels=[i for i,v in enumerate(argv) if v=='--label']
        self.assertTrue(labels)
        self.assertEqual([c['name'] for c in self.runner.cleanup_removed],['kafka','postgres'])
        self.assertLessEqual(receipt['elapsed_seconds'],module.TOTAL_SECONDS)

    def test_selector_skip_without_required_pass_cannot_be_recorded_as_success(self):
        self.runner.proof_fault='missing-pass'
        code=self.run_with_synthetic_goose_digest()
        self.assertNotEqual(code,0)
        self.assertEqual(self.supervisor.receipt['fixture_result'],'failed')
        self.assertEqual(self.supervisor.receipt['failure_category'],'FixtureFailure')
        self.assertTrue(self.supervisor.receipt['cleanup_verified'])
        self.assertEqual([item['name'] for item in self.runner.cleanup_removed],['kafka','postgres'])

    def test_paired_success_records_resource_asset_and_witness_proofs(self):
        code=self.run_with_synthetic_goose_digest()
        self.assertEqual(code,0)
        receipt=self.supervisor.receipt
        self.assertEqual(receipt['kafka_resource_observation']['container_id'],CombinedFake.KAFKA_ID)
        self.assertEqual(receipt['kafka_resource_observation']['published_ports'],0)
        self.assertEqual(receipt['kafka_resource_observation']['uid'],1001)
        self.assertEqual(receipt['asset_observation']['uid'],1001)
        self.assertRegex(receipt['committed_witness_sha256'],r'^[0-9a-f]{64}$')

    def test_missing_or_tampered_paired_proofs_fail_and_cleanup(self):
        faults=('missing-resource','tampered-resource','duplicate-resource','missing-assets',
                'tampered-assets','tampered-binaries','missing-witness','tampered-witness',
                'duplicate-created','duplicate-pass')
        for fault in faults:
            with self.subTest(fault=fault):
                case=CombinedSafety();case.setUp()
                try:
                    case.runner.proof_fault=fault
                    code=case.run_with_synthetic_goose_digest()
                    self.assertNotEqual(code,0)
                    self.assertEqual(case.supervisor.receipt['fixture_result'],'failed')
                    self.assertTrue(case.supervisor.receipt['cleanup_verified'])
                    self.assertEqual([item['name'] for item in case.runner.cleanup_removed],['kafka','postgres'])
                finally:case.doCleanups()

    def test_shell_skip_failure_retains_root_and_independently_cleans_both(self):
        self.runner.paired_failure=True
        code=self.run_with_synthetic_goose_digest()
        self.assertNotEqual(code,0)
        self.assertEqual(self.supervisor.receipt['fixture_result'],'failed')
        self.assertEqual(self.supervisor.receipt['failure_category'],'CommandFailure')
        command=next(row for row in self.supervisor.receipt['commands'] if row['stage']=='paired_authenticated_kafka')
        self.assertEqual(command['result'],'failed')
        diagnostic=command['diagnostics']
        captured=(self.supervisor.state/diagnostic['path']).read_text()
        self.assertIn('--- SKIP: synthetic selector',captured)
        self.assertIn('PASS exact Problem producer witness',captured)
        self.assertTrue(self.supervisor.receipt['cleanup_verified'])
        self.assertEqual([item['name'] for item in self.runner.cleanup_removed],['kafka','postgres'])

    def test_unexpected_notification_goose_history_fails_and_cleans_postgres(self):
        self.runner.history='0,1,2,4'
        code=self.run_with_synthetic_goose_digest()
        self.assertNotEqual(code,0)
        self.assertEqual(self.supervisor.receipt['fixture_result'],'failed')
        self.assertTrue(self.supervisor.receipt['cleanup_verified'])
        self.assertEqual([item['name'] for item in self.runner.cleanup_removed],['postgres'])
        self.assertFalse(self.supervisor.receipt['container_states']['kafka']['requested'])

    def test_independent_cleanup_attempts_both_resources_after_first_failure(self):
        self.supervisor.combined=True
        self.supervisor.started=0
        self.supervisor.deadline=module.TOTAL_SECONDS
        self.supervisor.requested=True;self.supervisor.created=True
        self.supervisor.kafka_requested=True;self.supervisor.kafka_created=True
        self.supervisor.receipt.update(source_sha=self.SOURCE)
        self.runner.resources={'postgres':True,'kafka':True}
        self.runner.fail_remove_for='kafka'
        self.supervisor.cleanup()
        self.assertEqual(self.runner.inspect_order,['kafka','postgres'])
        self.assertEqual([item['name'] for item in self.runner.cleanup_removed],['postgres'])
        self.assertFalse(self.supervisor.receipt['cleanup_verified'])
        self.assertEqual(self.supervisor.receipt['cleanup_proofs']['kafka'],'cleanup_failed:FixtureFailure')
        self.assertEqual(self.supervisor.receipt['cleanup_proofs']['postgres'],'removed_and_absence_verified')

    def test_foreign_and_uncertain_create_cleanup_are_rejected_without_removal(self):
        for mode in ('foreign','uncertain'):
            with self.subTest(mode=mode):
                runner=CombinedFake(self.clock);runner.supervisor=self.supervisor
                self.supervisor.runner=runner;self.supervisor.combined=True
                self.bind_runner(self.supervisor,runner)
                self.supervisor.started=0;self.supervisor.deadline=module.TOTAL_SECONDS
                self.supervisor.requested=True;self.supervisor.created=(mode=='foreign')
                self.supervisor.kafka_requested=False;self.supervisor.receipt.update(source_sha=self.SOURCE)
                runner.resources={'postgres':mode=='foreign'}
                runner.foreign=(mode=='foreign')
                self.supervisor.cleanup()
                self.assertFalse(self.supervisor.receipt['cleanup_verified'])
                self.assertEqual(runner.cleanup_removed,[])
                expected='foreign_identity_not_removed' if mode=='foreign' else 'create_response_uncertain_absence_not_proof'
                self.assertEqual(self.supervisor.receipt['cleanup_proofs']['postgres'],expected)

    def test_cleanup_budget_is_independent_and_bounded_for_each_container(self):
        self.supervisor.combined=True
        self.supervisor.started=0;self.supervisor.deadline=module.TOTAL_SECONDS
        self.supervisor.requested=True;self.supervisor.created=True
        self.supervisor.kafka_requested=True;self.supervisor.kafka_created=True
        self.supervisor.receipt.update(source_sha=self.SOURCE)
        self.runner.resources={'postgres':True,'kafka':True}
        self.supervisor.cleanup()
        cleanup_calls=[call for call in self.runner.calls if call['cleanup']]
        self.assertTrue(cleanup_calls)
        by_container={'kafka':[],'postgres':[]}
        for call in cleanup_calls:
            name='kafka' if call['label'].startswith('cleanup_kafka') else 'postgres'
            by_container[name].append(call['timeout'])
        for name,budgets in by_container.items():
            self.assertTrue(budgets,msg=name)
            self.assertLessEqual(max(budgets),12)
            self.assertTrue(all(limit<=cap for limit,cap in zip(budgets,(2,2,4,2))),msg=(name,budgets))
        self.assertEqual(self.runner.inspect_order,['kafka','postgres'])
