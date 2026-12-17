"""Email candidate enrollment fake-command checks; never starts Docker or Go."""
import hashlib,json,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
from repository import ROOT
from test_fixture_safety import Clock,Fake,module

SOURCE='a'*40

class EmailFake(Fake):
    def __call__(self,args,**kwargs):
        if args[:4]==['docker','--context','default','image']:
            self.calls.append((args,kwargs['timeout']))
            return json.dumps([json.loads((ROOT/'scripts/notification/testdata/postgres-15.6/index-inspect.json').read_text())])
        return super().__call__(args,**kwargs)

class EmailFixtureSafety(unittest.TestCase):
    def fixture(self,**overrides):
        temp=tempfile.TemporaryDirectory(prefix='m110-email-fixture-offline-');self.addCleanup(temp.cleanup)
        state=Path(temp.name)/'evidence';state.mkdir();(state/'goose').write_text('synthetic cached tool')
        clock=Clock();fake=EmailFake(clock)
        env={'NOTIFICATION_FIXTURE_ALLOW':'1','NOTIFICATION_RESOURCE_AUTH_REF':'synthetic-authorization','NOTIFICATION_EMAIL_RESOURCE_AUTH_REF':'synthetic-authorization','NOTIFICATION_EMAIL_CANDIDATE_ALLOW':'1','NOTIFICATION_EMAIL_SOURCE_SHA':SOURCE,'SLICE':'email-candidate','GOPROXY':'off','GOSUMDB':'off'}
        env.update(overrides)
        supervisor=module.Supervisor(env,runner=fake,clock=clock,state=state,lock_path=Path(temp.name)/'lock');fake.supervisor=supervisor
        return supervisor,fake
    def test_only_two_actual_email_sql_groups_are_enrolled(self):
        s,f=self.fixture();self.assertEqual(s.run(),0)
        groups=[args[args.index('-test.run')+1] for args,_ in f.calls if '-test.run' in args]
        self.assertEqual(groups,['^TestEmailCandidateSQLPostLockDeadline$','^TestEmailCandidateSQLDurableInvariants$'])
        self.assertTrue(s.receipt['cleanup_verified']);self.assertFalse(f.exists)
        self.assertEqual(s.receipt['artifact_sha256']['scripts/notification/postgres_fixture.py'],hashlib.sha256((ROOT/'scripts/notification/postgres_fixture.py').read_bytes()).hexdigest())
        self.assertFalse(any('down' in args for args,_ in f.calls));self.assertFalse(any('pull' in args for args,_ in f.calls))
        self.assertEqual(sum(args[:4]==['docker','--context','default','create'] for args,_ in f.calls),1)
        compile_args=next(args for args,_ in f.calls if args[:3]==['go','-C','services/notification'])
        self.assertIn('-mod=readonly',compile_args);self.assertEqual(s.env['GOWORK'],'off')
        expected=21 if (ROOT/'services/notification/migrations/00004_digest_coordination.sql').exists() else 13
        catalog=next(args for args,_ in f.calls if args[:4]==['docker','--context','default','exec'] and any('count(*)='+str(expected) in str(x) for x in args))
        self.assertTrue(catalog)
        self.assertFalse(any(any('UPDATE goose_db_version' in str(arg) for arg in args) for args,_ in f.calls))
        self.assertIn('-race',compile_args)
        stages=[row['stage'] for row in s.receipt['commands']]
        self.assertLess(stages.index('migrate_up'),stages.index('runtime_roles'))
        self.assertLess(stages.index('runtime_roles'),stages.index('email_candidate_sql'))
        self.assertLess(stages.index('email_candidate_sql'),stages.index('email_candidate_grants'))
        self.assertLess(stages.index('email_candidate_grants'),stages.index('TestEmailCandidateSQLPostLockDeadline'))
        for name in ['email-delivery.candidate.sql','email-fixture-grants.candidate.sql']:
            path=module.EMAIL_CANDIDATE/name
            self.assertEqual(s.receipt['artifact_sha256'][str(path)],hashlib.sha256((ROOT/path).read_bytes()).hexdigest())
    def test_email_authorization_is_not_inherited_from_another_slice(self):
        for key,value in [('NOTIFICATION_EMAIL_CANDIDATE_ALLOW',''),('NOTIFICATION_EMAIL_RESOURCE_AUTH_REF','foreign')]:
            s,f=self.fixture(**{key:value})
            with self.assertRaises(module.FixtureFailure):s.run()
            self.assertEqual(f.calls,[])
    def test_changed_source_and_uncached_tool_fail_before_container_request(self):
        for changed in (True,False):
            s,f=self.fixture(NOTIFICATION_EMAIL_SOURCE_SHA='b'*40 if changed else SOURCE)
            if not changed:(s.state/'goose').unlink()
            self.assertNotEqual(s.run(),0)
            self.assertFalse(s.requested);self.assertTrue(s.receipt['cleanup_verified'])
    def test_networked_go_dependencies_are_rejected(self):
        for key in ['GOPROXY','GOSUMDB']:
            s,f=self.fixture(**{key:'https://proxy.example.invalid'})
            self.assertNotEqual(s.run(),0);self.assertFalse(s.requested)
    def test_failed_test_preserves_all_redacted_output_and_independent_cleanup(self):
        s,f=self.fixture()
        original=f.__class__.__call__
        def fail(instance,args,**kwargs):
            if '-test.run' in args:
                secret=kwargs['env']['NOTIFICATION_TEST_PASSWORD']
                raise module.CommandFailure(1,'sample-prefix\n'+'x'*20000+secret,'sample-tail')
            return original(instance,args,**kwargs)
        with patch.object(EmailFake,'__call__',fail):self.assertNotEqual(s.run(),0)
        log=(s.state/'TestEmailCandidateSQLPostLockDeadline.failure.log').read_text()
        self.assertIn('sample-prefix',log);self.assertIn('sample-tail',log);self.assertIn('[redacted]',log)
        self.assertGreater(len(log),20000);self.assertTrue(s.receipt['cleanup_verified'])
        self.assertFalse(f.exists)
    def test_timeout_keeps_incomplete_utf8_and_does_not_claim_process_cleanup(self):
        import subprocess
        s,f=self.fixture();original=f.__class__.__call__
        def timeout(instance,args,**kwargs):
            if '-test.run' in args:raise subprocess.TimeoutExpired(args,1,output=b'sample\n\xe2\x82',stderr=b'last')
            return original(instance,args,**kwargs)
        with patch.object(EmailFake,'__call__',timeout):self.assertNotEqual(s.run(),0)
        row=next(x for x in s.receipt['commands'] if x['result']=='timed_out')
        self.assertEqual(row['diagnostics']['evidence_status'],'incomplete')
        self.assertIn('sample\n\ufffd',(s.state/row['diagnostics']['path']).read_text())
        self.assertFalse(s.receipt['process_cleanup_verified']);self.assertTrue(s.receipt['cleanup_verified'])

    def test_dirty_candidate_inputs_fail_before_image_or_tool_access(self):
        s,f=self.fixture();original=EmailFake.__call__
        def dirty(instance,args,**kwargs):
            if args[:3]==['git','status','--porcelain']:
                self.assertIn(str(module.EMAIL_CANDIDATE/'email-delivery.candidate.sql'),args)
                return '?? candidate input\n'
            return original(instance,args,**kwargs)
        with patch.object(EmailFake,'__call__',dirty):self.assertNotEqual(s.run(),0)
        self.assertFalse(s.requested)
        self.assertFalse(any(args[:4]==['docker','--context','default','image'] for args,_ in f.calls))
        self.assertFalse(any(row['stage']=='goose_tool' for row in s.receipt['commands']))

    def test_missing_schema3_candidate_or_actual_selector_refuses_before_engine_access(self):
        paths=[ROOT/'services/notification/migrations/00003_effect_target_insert_guard.sql',
               ROOT/module.EMAIL_CANDIDATE/'email-delivery.candidate.sql',
               ROOT/module.EMAIL_CANDIDATE/'email-fixture-grants.candidate.sql',
               ROOT/module.POSTGRES_PACKAGE/'email_delivery_campaign_sql_test.go']
        original=Path.is_file
        for missing in paths:
            s,f=self.fixture()
            with patch.object(Path,'is_file',lambda path:False if path==missing else original(path)):
                with self.assertRaises(module.FixtureFailure):s.run()
            self.assertEqual(f.calls,[])

    def test_setup_uses_exact_candidate_grants_and_preserves_private_guard(self):
        s,f=self.fixture();original=EmailFake.__call__;inputs={}
        def capture(instance,args,**kwargs):
            if kwargs.get('input') is not None:inputs[s.receipt['commands'][-1]['stage']]=kwargs['input']
            return original(instance,args,**kwargs)
        with patch.object(EmailFake,'__call__',capture):self.assertEqual(s.run(),0)
        self.assertIn('REVOKE ALL ON public.notification_effect_target_guards FROM notification_app',inputs['runtime_roles'])
        self.assertEqual(inputs['email_candidate_sql'],(ROOT/module.EMAIL_CANDIDATE/'email-delivery.candidate.sql').read_text())
        self.assertEqual(inputs['email_candidate_grants'],(ROOT/module.EMAIL_CANDIDATE/'email-fixture-grants.candidate.sql').read_text())

    def test_runtime_role_bootstrap_failure_redacts_both_generated_passwords(self):
        s,f=self.fixture();original=EmailFake.__call__;secrets=[]
        def fail(instance,args,**kwargs):
            if s.receipt['commands'][-1]['stage']=='runtime_roles':
                secrets.extend(s.email_redactions)
                raise module.CommandFailure(1,'bootstrap '+secrets[0],secrets[1])
            return original(instance,args,**kwargs)
        with patch.object(EmailFake,'__call__',fail):self.assertNotEqual(s.run(),0)
        log=(s.state/'runtime_roles.failure.log').read_text()
        self.assertEqual(log.count('[redacted]'),2)
        for secret in secrets:self.assertNotIn(secret,log)
        self.assertTrue(s.receipt['cleanup_verified']);self.assertTrue(s.receipt['process_cleanup_verified'])

    def test_runner_timeout_cleanup_is_bounded_and_evidence_is_explicit(self):
        import subprocess
        from unittest.mock import Mock
        for drained in [True,False]:
            process=Mock(pid=1234)
            process.communicate.side_effect=[subprocess.TimeoutExpired(['synthetic'],1),
                ('out','err') if drained else subprocess.TimeoutExpired(['synthetic'],1,output='partial')]
            process.wait.return_value=0
            with patch.object(module.subprocess,'Popen',return_value=process),patch.object(module.os,'killpg'):
                with self.assertRaises(subprocess.TimeoutExpired) as caught:
                    module.Runner()(['synthetic'],timeout=10,env={'SLICE':'email-candidate'},cwd=ROOT)
            self.assertEqual(caught.exception.process_cleanup_verified,drained)
            if not drained:process.wait.assert_called_once_with(timeout=1)

if __name__=='__main__':unittest.main()
