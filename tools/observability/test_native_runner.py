"""Actual entrypoint orchestration with process/cluster/clock/artifact doubles.

No Docker call, browser, node creation or runtime/resource acceptance occurs.
"""
import copy,hashlib,json,os,runpy,signal,subprocess,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
import native_support,native_preflight,native_diagnostics,native_supervisor,native_retirement,native_sources,native_retained
from native_evidence import PHASES,validate_prerequisites
from test_native_resource import startup_evidence
ROOT=Path(__file__).resolve().parents[2]

class Orchestration(unittest.TestCase):
 def run_launcher(self,failure=None,workload_reference=None,baseline=False):
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp);out=root/'fresh';work=root/'work';work.mkdir()
   expected=dict(workloads=dict(alloy='exact-production'));(work/'expected-monitoring.json').write_text(json.dumps(expected));(work/'native-query-result.json').write_text('{}');(work/'judge-observation.json').write_text('{}')
   fixture=dict(image='sha256:'+'1'*64,prefix='m014-native-12345678',nodes=dict(app='m014-native-12345678-app',judge='m014-native-12345678-judge'),ids=dict(app='app-id',judge='judge-id'),host_pids=dict(app=11,judge=12),work=str(work))
   events=[];children=[];clock=[100.];volumes=[dict(name='config',configMap=dict(name='production'))]
   def write(path,value):path.parent.mkdir(parents=True,exist_ok=True);path.write_text(json.dumps(value)+'\n')
   def tick(n=0):clock[0]+=max(n,.01);return clock[0]
   class FakeCluster:
    nodes=fixture['nodes']
    def kubectl(self,*args,**kw):
     events.append(('kube',args))
     if args[:3]==('get','pods','-A'):
      return json.dumps(dict(items=[dict(metadata=dict(name=n,namespace='astracode-judge' if n=='judge-worker' else 'astracode-app',uid=n),spec=dict(nodeName='judge' if n=='judge-worker' else 'app',containers=[dict(image='pinned')]),status=dict(phase='Running',containerStatuses=[dict(ready=True,restartCount=0,containerID='containerd://'+n)])) for n in native_sources.MODES]))
     if 'pod/' in ' '.join(args):
      mode=next(a.removeprefix('pod/') for a in args if a.startswith('pod/'));return json.dumps(dict(metadata=dict(uid=mode),spec=dict(containers=[dict(image='pinned')]),status=dict(phase='Running',containerStatuses=[dict(ready=True,restartCount=0)])))
     if 'workload-probe' in args:return json.dumps(dict(status='PASS',mode=args[-1],health_status=200,metrics_status=200))
     if any('configz' in arg for arg in args):return json.dumps(dict(kubeletconfig=dict(containerLogMaxSize='5Mi',containerLogMaxFiles=2)))
     if 'patch' in args:events.append(('restore',args[3]))
     return '{}'
    def exec(self,role,*args,**kw):
     events.append(('exec',role,args))
     if any('clock_identity' in arg for arg in args):
      value=native_retirement.clock_identity()
      if failure=='clock-mismatch':value['boot_id']='95526baa-707d-4e55-bc67-f9c3cfa43fea'
      return json.dumps(value)
     if any('mounted_config' in arg for arg in args):return 'wrong' if failure=='restore' else 'exact-production'
     if any('native-query-fixture.py' in arg for arg in args):return json.dumps(dict(status='PASS',actual_rows=2))
     if any('native-resource-node.py' in arg for arg in args):return json.dumps(dict(monotonic=tick(),evictions=['evicted'] if failure=='baseline-eviction' else [],active_series=7000 if failure=='baseline-series' else 100,samples_appended=1 if failure=='baseline-no-scrape' else int(clock[0]),components={n:dict(uid=n,image='pinned',ready=True,restarts=0,memory_events=dict(oom_kill=1 if failure=='baseline-oom' else 0)) for n in ['alloy','victorialogs','prometheus','grafana']},sources={n:dict(uid='replacement' if failure=='source-replacement' and n=='judge-worker' else n,image='pinned',node='judge' if n=='judge-worker' else 'app',container_id=n,ready=True,restarts=0,health_status=200,metrics_status=200) for n in native_sources.MODES},storage=dict(plugin_bytes=237485520,parent_free=10000000000,used=100)))
     return ''
   class FakeFixture:
    c=FakeCluster()
    def __init__(self,handoff,output):
     events.append(('attach',));assert os.environ['M014_NATIVE_DIAGNOSTIC']=='1';assert json.loads(handoff.read_text())==fixture;self.work=work
    def kube(self,*args):
     if 'deployment/alloy' in args:return dict(spec=dict(template=dict(spec=dict(volumes=copy.deepcopy(volumes)))))
     return dict(items=[dict(metadata=dict(uid='alloy-restored'))])
    def ready(self,names):return True
    def wait(self,check,description,timeout):assert check(),description
    def control(self,*a,**k):return dict(monitoring='ready')
    def http(self,*a,**k):
     from native_samples import LABELS,URL
     from datetime import datetime,timezone,timedelta
     if len(a)>1 and a[1]=='/api/v1/targets?state=active':
      target=dict(labels=dict(LABELS,instance='wrong') if failure=='baseline-wrong-target' else LABELS,scrapePool='applications',scrapeUrl=URL,health='up',lastError='',lastScrape=(datetime.now(timezone.utc)-timedelta(seconds=120) if failure=='baseline-stale-scrape' else datetime.now(timezone.utc)).isoformat())
      return dict(status='success',data=dict(activeTargets=[target]))
     if len(a)>1 and a[1]=='/metrics':
      events.append(('counter-probe',))
      if failure=='baseline-counter-missing' or (failure=='baseline-counter-delayed' and sum(e[0]=='counter-probe' for e in events)<3):return '# counter not yet initialized'
      return 'prometheus_tsdb_head_samples_appended_total{type="float"} 123'
     return ''
    def source(self,*a,**k):return dict(samples=0,burst=1,failed_observations=False)
   class Child:
    def __init__(self,command,**options):
     self.args=command;self.pid=1000+len(children);self.returncode=None;self.owner='native-stack.py' in ' '.join(command);self.background=command[-1] in ['authority','edge','judge-observer'];self.reaped=False
     assert options['env']['M014_NATIVE_DIAGNOSTIC']=='1';assert options['env']['PYTHONDONTWRITEBYTECODE']=='1';assert options['start_new_session']
     children.append(self);events.append(('launch',command))
     if self.owner:
      write(out/'stack/healthy-cluster.json',fixture)
      write(out/'stack/source-startup.json',dict(startup_evidence(),nodes=fixture['nodes']))
     script=next((Path(x).name for x in command if x.endswith('.py')),None)
     if script and '--output' in command and not self.owner:
      directory=Path(command[command.index('--output')+1]);name=directory.name
      if name!=failure and not (failure=='missing-result' and name=='security'):
       file='denials-result.json' if name=='operator-denials' else 'result.json'
       write(directory/file,dict(status='PASS',checks=dict(actual='PASS')))
      if name=='operator':write(out/'operator/public.json',dict(cert_directory=str(work),node='app',node_ip='private',host='fixture'))
      if name==failure or (failure=='repair-security' and name=='security') or (failure=='repair-exhausted' and name.startswith('security')):self.returncode=2
      if failure=='bad-result' and name=='security':write(directory/'result.json',dict(status='BLOCKED'))
     if command[-1]=='retire':options['stdout'].write(json.dumps(dict(status='PASS'))+'\n');options['stdout'].flush()
     if command[-1]=='resume':options['stdout'].write(json.dumps(dict(status='PASS',resumed=True))+'\n');options['stdout'].flush()
     if command[0]=='node':
      assert command[2:4]==['browser-module','browser-executable'];assert command[4]==str(out/'operator/public.json')
      if len(command)==6:write(out/'browser/browser-result.json',dict(status='BLOCKED' if failure=='browser' else 'PASS',checks=dict(explore='PASS')))
      else:
       self.background=True
       assert command[6]==str(out/'stack');write(out/'stack/resource-browser-ready.json',dict(status='BLOCKED' if failure=='browser-ready' else 'PASS',fixture=fixture,role='Editor',isGrafanaAdmin=False,views={v:'PASS' for v in ['system-overview','judging-overview','explore']},utc=0))
    def poll(self):
     if self.owner and self.returncode is None and (out/'stack/baseline-finished.json').exists():
      events.append(('baseline-cleanup',));self.returncode=0
     if self.owner and self.returncode is None and (out/'prerequisites.json').exists():
      manifest=validate_prerequisites(out/'prerequisites.json',fixture);assert set(manifest['phases'])==set(PHASES)
      events.append(('resource-gate',));write(out/'stack/resource-start.json',{});write(out/'stack/resource-result.json',dict(status='PASS'));self.returncode=0;events.append(('owner-cleanup',))
      for c in children:
       if c.args[0]=='node' and len(c.args)==7:c.returncode=0
     return self.returncode if self.owner or self.background else (self.returncode or 0)
    def wait(self,timeout=None):
     self.reaped=True
     if failure=='signal' and 'native-collector.py' in ' '.join(self.args) and not getattr(self,'signaled',False):
      self.signaled=True;os.kill(os.getpid(),signal.SIGTERM)
     if self.owner and self.returncode is None and (out/'stack/baseline-finished.json').exists():
      events.append(('baseline-cleanup',));self.returncode=0
     if self.owner and self.returncode is None:
      assert (out/'stack/abort-validation').exists();events.append(('owner-cleanup',));self.returncode=1
     if self.background and self.returncode is None:self.returncode=-15
     return self.returncode or 0
    def terminate(self):self.returncode=-15
   def run(command,**kw):
    assert command[0]=='curl';status='403' if any('native-lifecycle-node.py' in ' '.join(c.args) and c.args[-1]=='retire' for c in children) else '200'
    return subprocess.CompletedProcess(command,0,status,'')
   def authorize(f,public,audit,output,run):
    if failure=='retirement':raise AssertionError('retirement denied')
    write(output,dict(status='PASS'))
   def retained_capture(f,output):
    events.append(('retained-before',))
    if failure=='retained-before':raise AssertionError('original retained data unavailable')
    write(output,dict(status='PASS',original_record='old-log-and-metric'))
   def retained_verify(f,before,output):
    events.append(('retained-after',))
    assert json.loads(before.read_text())['original_record']=='old-log-and-metric'
    if failure=='retained-after':raise AssertionError('old retained data lost despite fresh health')
    write(output,dict(status='PASS',original_record='old-log-and-metric'))
   def process_identity(pid):
    child=next((c for c in children if c.pid==pid),None)
    sha=hashlib.sha256(b'\0'.join(os.fsencode(str(v)) for v in child.args)+b'\0').hexdigest() if child else str(pid)
    return dict(pid=pid,start_ticks='original',command_sha256=sha,state='R')
   def same_process(expected):return expected['pid']==os.getpid() or any(c.pid==expected['pid'] and c.returncode is None for c in children)
   def capture(*a):
    events.append(('diagnostics',));write(out/'captured.json',dict(status='PASS'))
    if failure in ['repair-security','repair-exhausted']:write(out/'repair-phase.json',dict(fixture=fixture,phase='security',attempt=sum(1 for c in children if 'native-security.py' in ' '.join(c.args)),script_sha256=hashlib.sha256((ROOT/'tools/observability/native-security.py').read_bytes()).hexdigest()))
   def kill(pid,sig):
    events.append(('kill',pid,sig))
    next(c for c in children if c.pid==pid).returncode=-sig
   successful=failure in [None,'repair-security','baseline-counter-delayed']
   argv=['native-acceptance.py','--node-image',fixture['image'],'--tools',str(root),'--grafana-oci',str(root/'grafana.tar'),'--output',str(out),'--preflight',str(root/'preflight.json'),'--browser-module','browser-module','--browser-executable','browser-executable']
   if baseline:argv+=['--baseline-only']
   if workload_reference is not None:argv+=['--workload-reference',workload_reference,'--reuse-accepted-workload']
   original=Path.exists
   def exists(path):return True if str(path) in ['/dev/loop-control','/sys/module/loop'] else original(path)
   with patch.dict(os.environ,{},clear=True),patch('sys.argv',argv),patch.object(native_preflight,'verify',return_value={'status':'PASS'}),patch('subprocess.Popen',side_effect=Child),patch('subprocess.run',side_effect=run),patch.object(native_support,'Fixture',FakeFixture),patch.object(native_diagnostics,'capture',side_effect=capture),patch.object(Path,'exists',exists),patch('time.monotonic',side_effect=tick),patch('time.sleep',side_effect=tick),patch('os.killpg',side_effect=kill),patch.object(native_supervisor,'process_identity',side_effect=process_identity),patch.object(native_supervisor,'same_process',side_effect=same_process),patch.object(native_retirement,'authorize_retirement',side_effect=authorize),patch.object(native_retirement,'observe_shutdown',side_effect=lambda f,p,c,o,r:(c.wait(timeout=90)==0 and dict(status='PASS'))),patch.object(native_retained,'capture',side_effect=retained_capture),patch.object(native_retained,'verify',side_effect=retained_verify):
    if failure in ['repair-security','repair-exhausted']:argv+=['--repair-window-seconds','10']
    # Real parser validation is covered separately; the launcher invokes the
    # same shared stage_command used there. Do not let doubles run real CLIs.
    with patch('native_plan.validate_phase_parsers',return_value=9):
     if not successful:
      with self.assertRaises((RuntimeError,AssertionError,FileNotFoundError,InterruptedError)):runpy.run_path(str(ROOT/'tools/observability/native-acceptance.py'),run_name='__main__')
     else:runpy.run_path(str(ROOT/'tools/observability/native-acceptance.py'),run_name='__main__')
   self.assertEqual(sum(c.owner for c in children),1)
   if failure=='repair-exhausted':self.assertEqual(sum('native-security.py' in ' '.join(c.args) for c in children),3)
   self.assertTrue(all(c.reaped for c in children))
   self.assertEqual(('resource-gate',) in events,successful and not baseline)
   if not successful:self.assertLess(events.index(('diagnostics',)),events.index(('owner-cleanup',)))
   elif baseline:
    self.assertIn(('baseline-cleanup',),events)
    self.assertTrue((out/'clock-comparability.json').exists())
    self.assertTrue((out/'baseline-observation.json').exists())
    self.assertTrue((out/'baseline-scrape-ready.json').exists())
    if failure=='baseline-counter-delayed':self.assertGreaterEqual(sum(e[0]=='counter-probe' for e in events),3)
    self.assertFalse((out/'prerequisites.json').exists())
    self.assertFalse(any('native-collector.py' in ' '.join(c.args) for c in children))
    self.assertEqual(json.loads((out/'result.json').read_text())['status'],'PASS')
   else:
    scripts=[Path(c.args[2]).name for c in children if c.args[0]!= 'node' and len(c.args)>2 and c.args[1]=='-B']
    if failure=='repair-security':scripts.remove('native-security.py')
    self.assertEqual(scripts,['native-stack.py','native-alloy-update.py','native-retirement-policy.py','native-security.py','native-operator-setup.py','native-operator-denials.py','native-host-firewall.py','native-admitted.py','native-shared-listener.py','native-collector.py'])
    restoration=next(i for i,e in enumerate(events) if e[0]=='restore');operator=next(i for i,e in enumerate(events) if e[0]=='launch' and 'native-operator-setup.py' in ' '.join(e[1]));self.assertLess(restoration,operator)
    self.assertEqual(json.loads((out/'result.json').read_text())['status'],'PASS')
    self.assertEqual([c.args[-1] for c in children if 'native-operator-node.py' in ' '.join(c.args)],['judge-observer','authority','edge'])
    self.assertTrue(any('native-lifecycle-node.py' in ' '.join(c.args) and c.args[-1]=='resume' for c in children))
    self.assertLess(events.index(('retained-before',)),next(i for i,e in enumerate(events) if e[0]=='launch' and e[1][-1]=='retire'))
    self.assertLess(events.index(('retained-after',)),events.index(('resource-gate',)))
    stack=next(c for c in children if c.owner).args
    self.assertEqual(stack[stack.index('--workload-reference')+1],workload_reference or native_preflight.TAG)
 def test_complete_entrypoint_success(self):self.run_launcher()
 def test_baseline_only_finishes_without_resource_gate(self):self.run_launcher(baseline=True)
 def test_baseline_waits_for_real_post_resume_scrape_counter(self):self.run_launcher('baseline-counter-delayed',baseline=True)
 def test_baseline_clock_mismatch_fails_before_operator(self):self.run_launcher('clock-mismatch',baseline=True)
 def test_baseline_refuses_missing_security_persistence_and_normal_evidence(self):
  for boundary in ['retirement','retained-before','retained-after','baseline-oom','baseline-eviction','baseline-series','baseline-no-scrape','baseline-counter-missing','baseline-stale-scrape','baseline-wrong-target']:
   with self.subTest(boundary=boundary):self.run_launcher(boundary,baseline=True)
 def test_scoped_workload_reference_reaches_actual_stack_command(self):self.run_launcher(workload_reference='offline.invalid/astracode/observability-load:m014-native-'+'a'*12)
 def test_explicit_fixture_only_repair_reuses_owner_and_retains_failure(self):self.run_launcher('repair-security')
 def test_two_repairs_is_a_global_bound_and_never_opens_resource_gate(self):self.run_launcher('repair-exhausted')
 def test_mandatory_failure_diagnostics_cleanup_reaping_and_resource_refusal(self):
  for boundary in ['alloy-update','security','restore','operator-denials','browser','collector','browser-ready','missing-result','bad-result','retirement','signal','source-replacement','retained-before','retained-after']:
   with self.subTest(boundary=boundary):self.run_launcher(boundary)
 def test_stale_output_rejected_before_any_process_or_handoff_read(self):
  for marker in ['stack/healthy-cluster.json','prerequisites.json','stack/abort-validation','stack/resource-result.json']:
   with self.subTest(marker=marker),tempfile.TemporaryDirectory() as tmp:
    out=Path(tmp);p=out/marker;p.parent.mkdir(parents=True,exist_ok=True);p.write_text('{}')
    argv=['native-acceptance.py','--node-image','sha256:'+'1'*64,'--tools',tmp,'--grafana-oci',tmp,'--output',tmp,'--preflight',tmp,'--browser-module','unused','--browser-executable','unused']
    with patch('sys.argv',argv),patch('subprocess.Popen') as spawn:
     with self.assertRaisesRegex(ValueError,'Fresh output'):runpy.run_path(str(ROOT/'tools/observability/native-acceptance.py'),run_name='__main__')
     spawn.assert_not_called()
