"""Pair-only composition verifies real small archive/evidence bytes with doubles."""
import ast,contextlib,hashlib,io,json,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
import phase_c as driver
from native_archive import verify_archive
from test_native_archive import BINARY
from test_native_phase_c import Boundaries,Clock,APPROVED,probe,synthetic_plan

PLAN=Path(driver.__file__).with_name('phase-c-pair-plan.json')
ACCEPTED='ffdbc419eeee9699fab0def1c7c5132c8e99e776'
h=lambda data:hashlib.sha256(data).hexdigest()


def evidence_fixture(root,b):
    data=root/'evidence';data.mkdir(parents=True)
    archive=root/'retained.tar';binary=root/'retained';binary.write_bytes(BINARY);b.fixture.write(archive,b.root)
    artifact=verify_archive(archive,h(BINARY));expected={k:artifact[k] for k in ['archive_sha256','root_digest','selected_manifest_digest','config_digest','layer_digests','embedded_executable_sha256']}
    modes={mode:dict(status='PASS',image=b.image,exit_code=0,initial_probe=probe(mode,0),transitions=[dict(samples=n,probe=probe(mode,n)) for n in (3100,0)],cleanup=dict(remove_exit=0,remaining=False)) for mode in driver.MODES}
    artifact.update(docker_image_identity=b.image,loaded_archive_identity_verified=True)
    result=dict(executed_source=ACCEPTED,status='FAILED',modes=modes,artifact=artifact)
    files={'evidence/result.json':result,'evidence/artifact.json':artifact,'evidence/executed-bindings.json':{}}
    files.update({'evidence/mode-'+mode+'.json':value for mode,value in modes.items()})
    for name,value in files.items():(root/name).write_text(json.dumps(value))
    source=root/'input.go';source.write_bytes(b'unchanged executable input')
    (root/'source').mkdir()
    functions={}
    for path,names in [('native_preflight.py',['workload_runtime','validate_workload_probe']),('native_sources.py',['log_record'])]:
        text=Path(driver.__file__).with_name(path).read_text();destination=root/'tools/observability'/path;destination.parent.mkdir(parents=True,exist_ok=True);destination.write_text(text)
        for node in ast.walk(ast.parse(text)):
            if isinstance(node,ast.FunctionDef) and node.name in names:functions[str(destination.relative_to(root))+':'+node.name]=h(ast.get_source_segment(text,node).encode())
    manifest=dict(acceptance='OWNER_ACCEPTED_FIVE_MODES_ONLY',executed_source=ACCEPTED,result='evidence/result.json',artifact=expected,archive=str(archive),binary=str(binary),evidence_files={name:h((root/name).read_bytes()) for name in files},executable_inputs={'input.go':h(source.read_bytes())},input_inventory=dict(roots=['source'],root_files=['input.go'],module_files=[]),mode_verifier_functions=functions)
    (root/'tools/observability/phase-c-retained-evidence.json').write_text(json.dumps(manifest))
    receipt=dict(status='VERIFIED_RECONCILIATION',independent_verification=True,old_archive_sha256=json.loads(PLAN.read_text())['reconciliation_archive_sha256'],shared_reference=driver.TAG,restored_root_digest=json.loads(PLAN.read_text())['required_reconciled_shared_image'],preserved_root_digest=b.image,preserved_reference='offline.invalid/astracode/observability-load:m014-reconcile-'+'f'*12)
    target=root/'reconciliation.json';target.write_text(json.dumps(receipt))
    return manifest,target


class Pair(unittest.TestCase):
    def run_pair(self,fault=None,cleanup_fault=False):
        with tempfile.TemporaryDirectory() as directory, synthetic_plan(PLAN) as plan:
            root=Path(directory);b=Boundaries(fault);b.cleanup_fault=cleanup_fault
            manifest,receipt=evidence_fixture(root,b)
            if fault in ('unverified-reconciliation','wrong-restored-root'):
                value=json.loads(receipt.read_text())
                if fault=='unverified-reconciliation':value['status']='NOT_EXECUTED'
                else:value['restored_root_digest']='sha256:'+'d'*64
                receipt.write_text(json.dumps(value))
            if fault=='missing-archive':Path(manifest['archive']).unlink()
            if fault=='changed-archive':Path(manifest['archive']).write_bytes(b'changed archive')
            if fault=='wrong-binary':Path(manifest['binary']).write_bytes(b'changed binary')
            if fault=='changed-source':(root/'input.go').write_bytes(b'changed source')
            if fault=='added-source':(root/'source/new.go').write_bytes(b'new compiled input')
            if fault=='unaccepted-modes':
                manifest['acceptance']='UNACCEPTED';(root/'tools/observability/phase-c-retained-evidence.json').write_text(json.dumps(manifest))
            owner=driver.Owner(APPROVED,plan,root/'output',process=b.process,http_open=b.http,clock=b.clock,host=lambda _:dict(memory=dict(MemAvailable=4*1024**3),free_bytes=4*1024**3,cpus=4,load=[0,0,0],conflicts=[],reservations=[]),lock_factory=lambda _:b.lock,owner_id='a'*12,pair_only=True,evidence_root=root,reconciliation=receipt,reconciliation_sha=h(receipt.read_bytes()))
            b.owner=owner;b.old=owner.plan['required_reconciled_shared_image'];b.tag=b.old
            if fault=='unreconciled-shared':b.tag=b.image
            if fault=='bad-reconciliation-hash':owner.reconciliation_sha='0'*64
            if fault=='wrong-image':
                original=b.process
                def wrong(command,**kw):
                    response=original(command,**kw)
                    if command[3:]==['image','inspect',b.image]:response.stdout=json.dumps([dict(Id='sha256:'+'d'*64)])
                    return response
                owner.process=wrong
            with contextlib.redirect_stdout(io.StringIO()):code=owner.execute(authorization=APPROVED,driver_sha256=driver.sha(driver.__file__))
            self.assertTrue(b.lock.released);self.assertFalse(b.lock.held)
            # Every attempted command comes through the real guard/receipt path.
            for command,kw,started,end in b.commands:
                self.assertFalse(command[:2]==['go','build'])
                if command[0]=='docker':self.assertNotIn(command[3:5],[['image','load'],['image','save'],['image','tag'],['image','rm']]);self.assertNotEqual(command[3:4],['build'])
                self.assertLessEqual(kw['timeout'],end-started+.011 if end is not None else 560)
            return code,owner.result,b

    def test_success_with_reused_modes_and_real_async_baseline_orchestration(self):
        code,result,b=self.run_pair('async-startup');self.assertEqual(code,0,result.get('primary_failure'))
        self.assertEqual(result['modes'],{});self.assertFalse(result['build_stage_entered'])
        self.assertFalse(result['reused_mode_evidence']['fresh_execution']);self.assertEqual(result['reused_mode_evidence']['source'],ACCEPTED)
        self.assertEqual(sum(c[3:4]==['create'] for c,_,_,_ in b.commands if c[0]=='docker'),2)
        self.assertFalse(any(c[3:4]==['run'] for c,_,_,_ in b.commands))
        self.assertFalse(b.containers);self.assertIsNone(b.network);self.assertEqual(b.tag,b.old)
        self.assertEqual(result['sample_limit']['rejection']['target']['lastError'],'sample limit exceeded')
        self.assertEqual(result['sample_limit']['recovery']['target']['lastError'],'')

    def test_bad_retained_preconditions_never_create_pair(self):
        for fault in ('missing-archive','changed-archive','wrong-binary','wrong-image','missing-image','changed-source','added-source','unaccepted-modes','unverified-reconciliation','wrong-restored-root','unreconciled-shared','bad-reconciliation-hash'):
            with self.subTest(fault=fault):
                code,result,b=self.run_pair(fault);self.assertEqual(code,1)
                self.assertNotIn('isolated-pair-readiness',result['phases_started']);self.assertFalse(b.containers)
                self.assertFalse(any(c[3:4]==['create'] for c,_,_,_ in b.commands))

    def test_wrong_rejection_recovery_unknown_cleanup_and_shared_mutation_fail(self):
        for fault in ('wrong-rejection','failed-recovery','unknown-container','unknown-tag','shared-tag-mutation','late-http','empty-target'):
            with self.subTest(fault=fault):
                code,result,_=self.run_pair(fault);self.assertEqual(code,1)
                self.assertGreaterEqual(result['absolute_end_monotonic']-result['cleanup_started_monotonic'],30)
                self.assertLess(result['total_seconds'],600)
                if fault=='wrong-rejection':self.assertNotIn('reset_control',result['sample_limit'])

    def test_original_primary_survives_cleanup_failure(self):
        code,result,_=self.run_pair('phase:real-prometheus-baseline',cleanup_fault=True)
        self.assertEqual(code,1);self.assertIn('injected original phase failure',result['primary_failure']['message'])
        self.assertTrue(any(v['status']=='UNVERIFIED' for v in result['cleanup']))

    def test_pair_guard_rejects_image_mutations_before_any_process(self):
        with tempfile.TemporaryDirectory() as directory:
            owner=driver.Owner(APPROVED,PLAN,Path(directory)/'not-created',pair_only=True,process=lambda *a,**k:self.fail('Process forbidden'))
            for args in [('build','--tag',owner.image_tag),('image','load','--input','unused'),('image','save','unused'),('image','tag','a','b'),('image','rm','unused')]:
                with self.assertRaises(AssertionError):owner.run(['docker','--context','default',*args])
            with self.assertRaises(driver.Halt):owner.execute(authorization=APPROVED,driver_sha256=driver.sha(driver.__file__))
            self.assertFalse(owner.directory.exists())

    def test_real_pair_cli_parser_is_available_without_execution(self):
        with patch('subprocess.run',side_effect=AssertionError('No process allowed')),patch('pathlib.Path.mkdir',side_effect=AssertionError('No output allowed')),contextlib.redirect_stdout(io.StringIO()):
            with self.assertRaises(SystemExit) as result:driver.main(['execute-pair','--help'])
            self.assertEqual(result.exception.code,0)


if __name__=='__main__':unittest.main()
