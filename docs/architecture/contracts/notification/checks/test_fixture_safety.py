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
        self.assertTrue(s.receipt['cleanup_verified'])
