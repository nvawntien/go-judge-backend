"""Actual owner orchestration with deterministic process/HTTP/clock boundaries.

No Docker daemon, real subprocess, network, workload binary or measurement run.
Archive bytes and the shared workload/sample verifiers are real Python code.
"""
import contextlib
import datetime
import hashlib
import importlib.util
import io
import json
import subprocess
import tempfile
import unittest
import urllib.parse
from pathlib import Path
from unittest.mock import patch
import phase_c as driver
from native_inspection import State, inspect_resource
from test_native_archive import Fixture, BINARY

APPROVED = 'a'*40
PLAN = Path(driver.__file__).with_name('phase-c-plan.json')
PHASES = ['pre-execution-prerequisites', 'fresh-static-image-archive',
          *['archived-mode-'+mode for mode in driver.MODES], 'isolated-pair-readiness',
          'real-prometheus-baseline', 'valid-oversized-source', 'actual-sample-limit-rejection',
          'valid-reset-source', 'fresh-scrape-recovery']


@contextlib.contextmanager
def synthetic_plan(plan_path, *, source_root=None):
    """Seal current unit-test inputs once, without rewriting historical approval.

    Only the test harness uses this temporary plan. The native CLI still requires
    its committed reviewed plan and historical source bindings.
    """
    plan_path = Path(plan_path)
    plan = json.loads(plan_path.read_text())
    historical = json.loads(plan_path.with_name(plan['source_bindings']).read_text())
    root = driver.ROOT if source_root is None else Path(source_root)
    sealed = dict(scope='SYNTHETIC UNIT TEST ONLY; no runtime execution approval',
                  files={name: driver.sha(root/name) for name in historical['files']},
                  focused_config_sha256=driver.sha(root/'docs/evidence/m0-14-phase-b/phase-c-prometheus.yml'))
    with tempfile.TemporaryDirectory() as directory:
        directory = Path(directory)
        plan['source_bindings'] = 'synthetic-bindings.json'
        (directory/plan['source_bindings']).write_text(json.dumps(sealed))
        temporary_plan = directory/plan_path.name
        temporary_plan.write_text(json.dumps(plan))
        yield temporary_plan


class Clock:
    def __init__(self): self.value = 0.; self.armed = []
    def monotonic(self): return self.value
    def time(self): return 1800000000+self.value
    def sleep(self, seconds): self.value += seconds
    def arm(self, end): self.armed.append(end)
    @contextlib.contextmanager
    def signals(self): yield


class Lock:
    def __init__(self): self.held = False; self.released = False
    def acquire(self): self.held = True
    def release(self): self.held = False; self.released = True


def probe(mode, count):
    return dict(status='PASS', mode=mode, metrics_service='unknown' if mode=='envoy' else mode,
                health_status=200, metrics_status=200,
                endpoints=[dict(endpoint='health', http_status=200),
                           dict(endpoint='metrics', http_status=200, fixture_sample_count=count,
                                unique_slots=count, valid_exposition=True, required_families=True, identity_verified=True)])


class Boundaries:
    def __init__(self, fault=None):
        self.fault = fault; self.clock = Clock(); self.lock = Lock(); self.owner = None
        self.commands = []; self.http_calls = []; self.containers = {}; self.network = None
        self.old = 'sha256:'+'b'*64; self.tag = self.old; self.samples = {}; self.fired = False
        self.image_labels={'astracode.fixture.owner':'a'*12,'astracode.fixture.scope':'m014-phase-c'}
        self.fixture = Fixture(); image = self.fixture.image(labels=self.image_labels); self.root = self.fixture.index([image, self.fixture.attestation(image)])
        self.image = self.root['digest']; self.network_id = 'c'*64
        self.visited_phases=set();self.owned_reference=None;self.baseline_ticks=0;self.last_scrape=self.clock.time();self.old_available=True
    def before(self):
        self.clock.value += .01
        phase=getattr(self.owner,'phase_name',None)
        if self.fault=='all-phase-ceilings' and phase and phase!='isolated-pair-readiness' and phase not in self.visited_phases and not self.owner.cleanup:
            self.visited_phases.add(phase);self.clock.value+=self.owner.result['phase_budgets'][phase]-.5
        if self.fault == 'phase:'+(getattr(self.owner, 'phase_name', '') or '') and not self.fired and not self.owner.cleanup:
            self.fired = True; raise RuntimeError('injected original phase failure: '+self.owner.phase_name)
    def result(self, command, out='', code=0, err=''):
        return subprocess.CompletedProcess(command, code, out, err)
    def find(self, name):
        return next((v for v in self.containers.values() if v['Id']==name or v['Name'].lstrip('/')==name), None)
    def container(self, args):
        name = args[args.index('--name')+1]; is_prom = name == self.owner.prom
        ident = hashlib.sha256(name.encode()).hexdigest(); network = args[args.index('--network')+1]
        labels = dict(item.split('=',1) for i,item in enumerate(args) if i and args[i-1]=='--label')
        if self.fault == 'foreign-owner' and name == self.owner.source: labels['astracode.fixture.owner'] = 'another-owner'
        value = dict(Id=ident, Name='/'+name, Image=driver.PROM.split('@')[1] if is_prom else self.image,
                     Created=datetime.datetime.fromtimestamp(self.clock.time(), datetime.timezone.utc).isoformat(),
                     State=dict(Running=args[0]=='run', Status='running' if args[0]=='run' else 'created', ExitCode=0, OOMKilled=False), RestartCount=0,
                     Config=dict(Labels=labels, User='65534:65534' if is_prom else '65532:65532', Entrypoint=['/bin/prometheus' if is_prom else '/fixture'], Cmd=['auth-service' if name==self.owner.source else next((m for m in driver.MODES if name.endswith(m)), 'prometheus')]),
                     HostConfig=dict(NanoCpus=500000000 if is_prom else 100000000, Memory=536870912 if is_prom else 134217728,
                                     ReadonlyRootfs=True, NetworkMode=network, PortBindings={}, CapDrop=['ALL'],
                                     Tmpfs={'/tmp': 'bounded', '/prometheus': 'bounded'} if is_prom else {}),
                     Mounts=[dict(Type='bind', Destination='/etc/prometheus/prometheus.yml', RW=False)] if is_prom else [],
                     NetworkSettings=dict(Networks={network:dict(IPAddress='172.30.0.2')}, Ports={}))
        self.containers[name] = value; self.samples[name] = 0
        return ident
    def process(self, command, **kw):
        self.commands.append((command, dict(kw), self.clock.monotonic(), self.owner.phase_end));self.before()
        if self.owner.cleanup and getattr(self,'cleanup_fault',False) and command[3:5]==['container','inspect']:
            return self.result(command,code=1,err='injected cleanup daemon error')
        if self.fault=='all-phase-ceilings' and self.owner.phase_name=='isolated-pair-readiness' and 'workload-probe' in command:
            self.clock.value+=29.5
        if self.fault == 'late-command' and command[:2]==['go','build']:
            self.clock.value += kw['timeout']; return self.result(command)
        if self.fault == 'budget-exhaustion' and command[:2]==['go','build']:
            self.clock.value = self.owner.work_end; raise subprocess.TimeoutExpired(command, kw['timeout'])
        if command[:2] == ['git','rev-parse']: return self.result(command, APPROVED)
        if command[:2] == ['git','status']: return self.result(command)
        if command[:2] == ['git','ls-files']: return self.result(command, 'tools/observability/phase_c.py\n')
        if command[:2] == ['go','build']:
            Path(command[command.index('-o')+1]).write_bytes(BINARY); return self.result(command)
        if command[:2] == ['go','version']: return self.result(command, 'go1.25.8 CGO_ENABLED=0 GOOS=linux GOARCH=amd64')
        if command[0] == 'readelf': return self.result(command, 'ELF64 EXEC no dynamic interpreter')
        assert command[:3] == ['docker','--context','default'], command
        args = command[3:]
        if args[0] == 'build':
            name=args[args.index('--tag')+1]
            if name==driver.TAG:self.tag=self.image;self.old_available=False
            else:self.owned_reference=self.image
            return self.result(command,code=125 if self.fault=='failed-build' else 0,err='build failed' if self.fault=='failed-build' else '')
        if args[:2] == ['image','save']:
            self.fixture.write(Path(args[args.index('--output')+1]), self.root,expected_tag=self.owner.image_tag,aliases=[self.owner.image_tag,driver.TAG] if self.fault=='unexpected-alias' else [self.owner.image_tag]); return self.result(command)
        if args[:2] == ['image','load']: return self.result(command, 'deterministic boundary double',code=1 if self.fault=='failed-load' else 0)
        if args[:2] == ['image','tag']: self.tag=args[2]; return self.result(command)
        if args[:2] == ['image','rm']:
            if args[2]==driver.TAG:self.tag=None;self.old_available=False
            else:self.owned_reference=None
            return self.result(command)
        if args[:2] == ['image','inspect']:
            if self.owner.cleanup and self.fault == 'unknown-tag': return self.result(command, code=1, err='permission denied')
            if args[2]==self.owner.image_tag:
                ident='sha256:'+'d'*64 if self.fault=='reference-collision' else self.owned_reference
            elif args[2]==self.old:ident=self.old if self.old_available else None
            elif args[2]==driver.TAG:ident=self.tag
            elif args[2]==driver.PROM:ident=driver.PROM.split('@')[1]
            elif args[2]==getattr(self.owner,'retained_reference',None):ident=self.image
            elif args[2]==self.image:ident=None if self.fault=='missing-image' else self.image
            else:ident=None
            if ident is None:return self.result(command, code=1, err='Error response from daemon: No such image: '+args[2])
            return self.result(command, json.dumps([dict(Id=ident,Config=dict(Labels=self.image_labels))]))
        if args[:2] == ['network','create']:
            if self.fault=='shared-tag-mutation':self.tag='sha256:'+'e'*64
            self.network=dict(Id=self.network_id,Labels={'astracode.fixture.owner':self.owner.ident},Internal=True,Driver='bridge')
            return self.result(command, self.network_id)
        if args[:2] == ['network','inspect']:
            if self.owner.cleanup and self.fault=='unknown-network':return self.result(command,code=1,err='daemon unavailable')
            return self.result(command,json.dumps([self.network])) if self.network else self.result(command,code=1,err='Error response from daemon: network '+args[2]+' not found')
        if args[:2] == ['network','rm']:self.network=None;return self.result(command)
        if args[:2] in (['network','ls'],['volume','ls']):return self.result(command)
        if args[0] in ('run','create'):
            ident=self.container(args)
            if self.fault=='uncertain-create' and args[0]=='run': raise subprocess.TimeoutExpired(command,kw['timeout'])
            return self.result(command,ident)
        if args[0]=='start':self.find(args[1])['State'].update(Running=True,Status='running');return self.result(command)
        if args[0]=='inspect' or args[:2]==['container','inspect']:
            reference=args[-1]
            if self.owner.cleanup and self.fault=='unknown-container':return self.result(command,code=1,err='permission denied')
            value=self.find(reference)
            return self.result(command,json.dumps([value])) if value else self.result(command,code=1,err='Error response from daemon: No such container: '+reference)
        if args[0]=='ps':
            if '--filter' in args:
                ident=args[args.index('--filter')+1].removeprefix('id=');value=self.find(ident)
                return self.result(command,json.dumps(value) if value else '')
            return self.result(command,'\n'.join(self.containers))
        if args[0]=='logs':
            value=self.find(args[-1]);mode=value['Config']['Cmd'][0]
            return self.result(command,json.dumps(dict(service=mode,message='Synthetic fixture verdict',event='submission.verdict.persisted',correlation_id='fixture',attempt_id='fixture',submission_id=1)))
        if args[0]=='stop':self.find(args[-1])['State'].update(Running=False,Status='exited');return self.result(command)
        if args[0]=='rm':
            value=self.find(args[-1]);del self.containers[value['Name'].lstrip('/')];return self.result(command)
        if args[0]=='exec':
            if '--version' in args:return self.result(command,'prometheus, version 3.16.0')
            reference=args[2] if args[1]=='-i' else args[1];value=self.find(reference);name=value['Name'].lstrip('/');mode=value['Config']['Cmd'][0]
            if 'workload-control' in args:
                count=json.loads(kw['input'])['Samples'];self.samples[name]=count
                return self.result(command,json.dumps(dict(samples=count,burst=1,service=mode,failed_observations=False)))
            if 'workload-probe' in args:
                value=probe(mode,self.samples[name])
                if self.fault=='baseline-source-failure' and self.owner.phase_name=='real-prometheus-baseline':value['status']='BLOCKED'
                return self.result(command,json.dumps(value))
        raise AssertionError('Unhandled boundary command '+str(command))
    def http(self, url, timeout):
        self.before();self.http_calls.append((url,timeout));count=self.samples[self.owner.source]
        if self.fault=='late-http':self.clock.value=self.owner.phase_end
        if url.endswith('/-/ready'):value='ready'
        elif '/targets?' in url:
            if self.owner.phase_name=='real-prometheus-baseline':self.baseline_ticks+=1
            if self.fault=='late-baseline' and self.owner.phase_name=='real-prometheus-baseline':self.clock.value=self.owner.phase_end
            error='wrong scrape cause' if self.fault=='wrong-rejection' and count else driver.samples.SAMPLE_LIMIT_ERROR if count else ''
            self.last_scrape=self.clock.time();stamp=datetime.datetime.fromtimestamp(self.last_scrape,datetime.timezone.utc).isoformat()
            row=dict(labels=dict(driver.samples.LABELS),scrapePool='applications',scrapeUrl=driver.samples.URL,health='down' if count else 'up',lastError=error,lastScrape=stamp)
            if self.fault=='wrong-target':row['labels']['instance']='wrong:9400'
            if self.fault=='unexpected-target':row['labels']['service']='problem-service'
            if self.fault=='first-scrape-failure' or self.fault=='failed-recovery' and 'reset_control' in self.owner.result['sample_limit']:row.update(health='down',lastError='connection refused')
            if self.fault in ('stale-scrape','future-scrape'):row['lastScrape']=datetime.datetime.fromtimestamp(self.clock.time()+(-71 if self.fault=='stale-scrape' else 1),datetime.timezone.utc).isoformat()
            rows=[row,row] if self.fault=='duplicate-target' else [row]
            if self.fault=='empty-target' or self.fault=='target-disappears' and count:rows=[]
            if self.fault=='async-startup' and self.baseline_ticks<=2:rows=[]
            if self.fault=='async-startup' and self.baseline_ticks==3:row.update(health='unknown',lastError='',lastScrape=driver.samples.NEVER_SCRAPED,lastScrapeDuration=0)
            value=dict(status='success',data=dict(activeTargets=rows))
            if self.fault=='async-startup' and self.baseline_ticks==1:
                historical=Path(__file__).resolve().parents[2]/'docs/evidence/m0-14-phase-c-maintained-attempt/commands/0121-http.json'
                value=json.loads(json.loads(historical.read_text())['body'])
            if self.fault=='malformed-api':value['data']['activeTargets']={}
        else:
            params=urllib.parse.parse_qs(urllib.parse.urlparse(url).query);expression=params['query'][0];at=float(params['time'][0]) if 'time' in params else self.clock.time()
            sampled=self.last_scrape-1 if self.fault=='stale-query' or self.fault=='async-startup' and self.baseline_ticks==5 else self.last_scrape
            result=[] if expression.startswith('astra_fixture_sample') else [dict(metric=dict(driver.samples.LABELS,**({'__name__':'up'} if expression.startswith('up') else {})),value=[at,str(0 if count else 1) if expression.startswith('up') else str(sampled)])]
            if self.fault=='missing-query' or self.fault=='async-startup' and self.baseline_ticks==4:result=[]
            if self.fault=='wrong-query-identity' and result:result[0]['metric']['instance']='wrong:9400'
            value=dict(status='success',data=dict(resultType='vector',result=result))
        data=(value if isinstance(value,str) else json.dumps(value)).encode()
        class Reply(io.BytesIO):status=200
        return Reply(data)


class Composition(unittest.TestCase):
    def run_owner(self, fault=None, cleanup_fault=False):
        with tempfile.TemporaryDirectory() as directory, synthetic_plan(PLAN) as plan:
            b=Boundaries(fault);b.cleanup_fault=cleanup_fault;owner=driver.Owner(APPROVED,plan,Path(directory)/'owner',process=b.process,http_open=b.http,clock=b.clock,host=lambda _:dict(memory=dict(MemAvailable=4*1024**3),free_bytes=4*1024**3,cpus=4,load=[0,0,0],conflicts=[],reservations=[]),lock_factory=lambda _:b.lock,owner_id='a'*12);b.owner=owner
            with contextlib.redirect_stdout(io.StringIO()):code=owner.execute(authorization=APPROVED,driver_sha256=driver.sha(driver.__file__))
            self.assertTrue(b.lock.released);self.assertFalse(b.lock.held)
            # Real owner receipts enforce every nested process ceiling.
            for path in (owner.directory/'commands').glob('*.json'):
                row=json.loads(path.read_text())
                if 'timeout_seconds' in row:self.assertGreater(row['timeout_seconds'],0)
            for _,kw,started,end in b.commands:self.assertLessEqual(kw['timeout'],end-started+.011 if end is not None else 560)
            return code,owner.result,b
    def test_complete_real_owner_and_shared_verifiers_with_boundary_doubles(self):
        code,result,b=self.run_owner()
        self.assertEqual(code,0,result.get('primary_failure'));self.assertEqual(result['status'],'PASS')
        self.assertEqual(result['phases_started'],PHASES);self.assertEqual(list(result['modes']),list(driver.MODES))
        self.assertTrue(result['build_stage_entered'] and result['workload_execution_started'])
        self.assertEqual(result['sample_limit']['rejection']['target']['lastError'],'sample limit exceeded')
        self.assertEqual(result['sample_limit']['recovery']['target']['lastError'],'')
        self.assertTrue(all(v['status']=='VERIFIED' for v in result['cleanup']));self.assertFalse(b.containers);self.assertIsNone(b.network);self.assertEqual(b.tag,b.old)
        self.assertEqual(sum(command[3:4]==['run'] for command,_,_,_ in b.commands if command[0]=='docker'),5)
    def test_every_mandatory_phase_failure_prevents_later_phases(self):
        for phase in PHASES:
            with self.subTest(phase=phase):
                code,result,b=self.run_owner('phase:'+phase)
                self.assertEqual(code,1);self.assertIn('injected original phase failure',result['primary_failure']['message'])
                self.assertEqual(result['phases_started'],PHASES[:PHASES.index(phase)+1]);self.assertTrue(b.fired)
    def test_unknown_cleanup_cannot_pass(self):
        for fault in ('unknown-container','unknown-network','unknown-tag'):
            with self.subTest(fault=fault):
                code,result,_=self.run_owner(fault);self.assertEqual(code,1);self.assertTrue(any(v['status']=='UNVERIFIED' for v in result['cleanup']))
    def test_wrong_rejection_is_never_retried_or_reset(self):
        code,result,_=self.run_owner('wrong-rejection');self.assertEqual(code,1)
        self.assertNotIn('reset_control',result['sample_limit']);self.assertNotIn('fresh-scrape-recovery',result['phases_started'])
    def test_cleanup_failure_preserves_original_primary_failure(self):
        code,result,_=self.run_owner('phase:real-prometheus-baseline',cleanup_fault=True)
        self.assertEqual(code,1);self.assertEqual(result['primary_failure']['message'],'injected original phase failure: real-prometheus-baseline')
        self.assertTrue(any(v['status']=='UNVERIFIED' for v in result['cleanup']))
    def test_uncertain_create_uses_verified_label_image_and_id_not_name(self):
        code,result,b=self.run_owner('uncertain-create');self.assertEqual(code,1)
        self.assertEqual(result['primary_failure']['type'],'TimeoutExpired');self.assertFalse(b.containers)
        removed=[c[-1] for c,_,_,_ in b.commands if c[0]=='docker' and c[3:5]==['rm','-f']]
        self.assertTrue(removed);self.assertTrue(all(len(v)==64 for v in removed))
    def test_foreign_ownership_never_grants_cleanup_authority(self):
        code,result,b=self.run_owner('foreign-owner');self.assertEqual(code,1)
        remaining=[v for v in b.containers.values() if v['Config']['Labels']['astracode.fixture.owner']=='another-owner']
        self.assertEqual(len(remaining),1);self.assertTrue(any(v['status']=='UNVERIFIED' for v in result['cleanup']))
    def test_expired_build_and_remaining_budget_fail_before_modes(self):
        for fault in ('late-command','budget-exhaustion'):
            code,result,b=self.run_owner(fault);self.assertEqual(code,1);self.assertFalse(result['modes'])
            self.assertGreaterEqual(600-result['cleanup_started_monotonic'],30)
            self.assertLess(result['total_seconds'],600)
    def test_nominal_ceilings_cannot_consume_orchestration_or_cleanup_reserve(self):
        code,result,_=self.run_owner('all-phase-ceilings');self.assertEqual(code,1)
        self.assertIn('Complete phase budget does not fit',result['primary_failure']['message'])
        self.assertNotIn('fresh-scrape-recovery',result['phases_started'])
        self.assertGreaterEqual(600-result['cleanup_started_monotonic'],30)
    def test_late_http_cannot_be_accepted_as_readiness_or_start_baseline(self):
        code,result,_=self.run_owner('late-http');self.assertEqual(code,1)
        self.assertNotIn('real-prometheus-baseline',result['phases_started'])
        self.assertNotIn('baseline',result['sample_limit'])
    def test_wait_rejects_late_success_and_phase_admission_requires_full_budget(self):
        with tempfile.TemporaryDirectory() as directory:
            clock=Clock();owner=driver.Owner(APPROVED,PLAN,Path(directory)/'owner',clock=clock)
            owner.end=600;owner.work_end=560;owner.phase_end=10
            def late():clock.value=10;return True
            with self.assertRaisesRegex(driver.Halt,'after deadline'):owner.wait(late,'late fixture observation',10)
            clock.value=540
            with self.assertRaisesRegex(AssertionError,'Complete phase budget'):
                with owner.phase('cannot-fit',35):self.fail('Phase must not start')
    def test_import_constructor_and_guard_have_no_side_effects(self):
        with tempfile.TemporaryDirectory() as directory,patch('subprocess.run',side_effect=AssertionError('process forbidden')),patch('pathlib.Path.mkdir',side_effect=AssertionError('mkdir forbidden')):
            spec=importlib.util.spec_from_file_location('isolated_phase_c',driver.__file__);module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
            owner=module.Owner(APPROVED,PLAN,Path(directory)/'not-created')
            with self.assertRaisesRegex(module.Halt,'authorization'):owner.execute()
            self.assertFalse(owner.directory.exists())
    def test_offline_archive_cli_never_calls_process_http_or_creates_output(self):
        from test_native_archive import BINARY_SHA
        with tempfile.TemporaryDirectory() as directory:
            path=Path(directory)/'fixture.tar';fixture=Fixture();fixture.write(path,fixture.index([fixture.image()]))
            before=set(Path(directory).iterdir())
            with patch('subprocess.run',side_effect=AssertionError('process forbidden')),patch('urllib.request.urlopen',side_effect=AssertionError('HTTP forbidden')),patch('pathlib.Path.mkdir',side_effect=AssertionError('mkdir forbidden')),contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(driver.main(['verify-archive','--archive',str(path),'--expected-binary-sha256',BINARY_SHA]),0)
            self.assertEqual(before,set(Path(directory).iterdir()))


class SyntheticBindings(unittest.TestCase):
    @contextlib.contextmanager
    def source_fixture(self):
        historical = json.loads(PLAN.with_name('phase-c-bindings.json').read_text())
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for name in [*historical['files'], 'docs/evidence/m0-14-phase-b/phase-c-prometheus.yml']:
                target = root/name
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_bytes((driver.ROOT/name).read_bytes())
            yield root

    def test_notification_workspace_uses_current_seal_and_preserves_historical_rejection(self):
        paths = [PLAN, PLAN.with_name('phase-c-pair-plan.json'), PLAN.with_name('phase-c-bindings.json')]
        original = {path: path.read_bytes() for path in paths}
        historical = json.loads(original[paths[-1]])
        with self.source_fixture() as root:
            workspace = root/'go.work'
            if './services/notification' not in workspace.read_text():
                workspace.write_text(workspace.read_text().replace('\t./services/submission\n',
                                    '\t./services/submission\n\t./services/notification\n', 1))
            self.assertIn('./services/notification', workspace.read_text())
            self.assertNotEqual(driver.sha(workspace), historical['files']['go.work'])
            for source_plan in paths[:2]:
                with self.subTest(plan=source_plan.name), synthetic_plan(source_plan, source_root=root) as plan:
                    value = json.loads(plan.read_text())
                    manifest = plan.with_name(value['source_bindings'])
                    sealed_bytes = manifest.read_bytes()
                    sealed = json.loads(sealed_bytes)
                    self.assertEqual(set(sealed['files']), set(historical['files']))
                    self.assertEqual(len(sealed['files']), 46)
                    self.assertEqual(set(sealed), {'scope', 'files', 'focused_config_sha256'})
                    self.assertIn('SYNTHETIC UNIT TEST ONLY', sealed['scope'])
                    expected_plan = json.loads(original[source_plan])
                    expected_plan['source_bindings'] = value['source_bindings']
                    self.assertEqual(value, expected_plan)
                    driver.validate_plan(value, pair_only=source_plan != PLAN)
                    with patch.object(driver, 'ROOT', root):
                        self.assertEqual(driver.bindings(manifest), sealed)
                        with self.assertRaisesRegex(AssertionError, 'Approved source binding differs'):
                            driver.bindings(paths[-1])
                    self.assertEqual(manifest.read_bytes(), sealed_bytes)
                self.assertFalse(plan.exists())
        self.assertEqual({path: path.read_bytes() for path in paths}, original)

    def test_post_seal_mutation_deletion_and_focused_config_mutation_fail_closed(self):
        for name, remove in [('go.work', False), ('pkg/go.mod', False), ('pkg/go.mod', True),
                             ('docs/evidence/m0-14-phase-b/phase-c-prometheus.yml', False)]:
            with self.subTest(path=name, deletion=remove), self.source_fixture() as root:
                with synthetic_plan(PLAN, source_root=root) as plan:
                    manifest = plan.with_name(json.loads(plan.read_text())['source_bindings'])
                    sealed_bytes = manifest.read_bytes()
                    with patch.object(driver, 'ROOT', root):
                        driver.bindings(manifest)
                        target = root/name
                        if remove:
                            target.unlink()
                        else:
                            target.write_bytes(target.read_bytes()+b'\nchanged after seal\n')
                        with self.assertRaises((AssertionError, FileNotFoundError)):
                            driver.bindings(manifest)
                    self.assertEqual(manifest.read_bytes(), sealed_bytes)

    def test_native_cli_rejects_synthetic_full_and_pair_plans_before_side_effects(self):
        for operation, source_plan in [('execute', PLAN), ('execute-pair', PLAN.with_name('phase-c-pair-plan.json'))]:
            with self.subTest(operation=operation), synthetic_plan(source_plan) as plan:
                output = plan.parent/'must-not-exist'
                args = [operation, '--approved-commit', APPROVED, '--plan', str(plan),
                        '--output', str(output), '--authorize-execution-for', APPROVED,
                        '--driver-sha256', driver.sha(driver.__file__)]
                if operation == 'execute-pair':
                    args += ['--reconciliation-receipt', str(plan.parent/'unused.json'),
                             '--reconciliation-receipt-sha256', '0'*64]
                with patch.object(driver, 'Owner', side_effect=AssertionError('Owner forbidden')) as owner, \
                     patch('subprocess.run', side_effect=AssertionError('Process forbidden')), \
                     patch('urllib.request.urlopen', side_effect=AssertionError('HTTP forbidden')), \
                     patch('pathlib.Path.mkdir', side_effect=AssertionError('Output forbidden')):
                    with self.assertRaisesRegex(AssertionError, 'Committed reviewed plan required'):
                        driver.main(args)
                    owner.assert_not_called()
                self.assertFalse(output.exists())


class InspectionTests(unittest.TestCase):
    def test_present_absent_and_unknown_for_all_resource_kinds(self):
        for kind in ('container','network','image'):
            reference='owned'
            for code,out,err,expected in [(0,json.dumps([dict(Id='a'*64,Name='/owned')]),'',State.PRESENT),
                    (1,'[]','Error response from daemon: No such '+kind+': owned',State.ABSENT),
                    (1,'','permission denied',State.UNKNOWN),(1,'','daemon error',State.UNKNOWN),
                    (0,'invalid JSON','',State.UNKNOWN),(0,'[]','',State.UNKNOWN),
                    (2,'','No such '+kind+': owned',State.UNKNOWN),
                    (1,'','permission denied; No such '+kind+': owned',State.UNKNOWN)]:
                reply=subprocess.CompletedProcess([],code,out,err)
                self.assertEqual(inspect_resource(lambda *a,**k:reply,kind,reference).state,expected)
            def timeout(*a,**kw):raise subprocess.TimeoutExpired('inspect',3)
            self.assertEqual(inspect_resource(timeout,kind,reference).state,State.UNKNOWN)


if __name__=='__main__':unittest.main()
