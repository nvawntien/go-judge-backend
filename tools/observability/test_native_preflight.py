"""Executable artifact checks must fail before node creation, even with good hashes."""
import json,subprocess,tarfile,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
from native_preflight import load_runtime
class ExecutablePreflight(unittest.TestCase):
 def test_dynamic_scratch_runtime_failure_is_never_a_pass(self):
  with tempfile.TemporaryDirectory() as tmp,patch('native_preflight.node_identity',return_value='sha256:'+'a'*64),patch('native_preflight.archive_image',return_value='sha256:'+'a'*64) as archive,patch('subprocess.run',side_effect=lambda command,**kw:subprocess.CompletedProcess(command,0,json.dumps([dict(Id='sha256:'+'a'*64)]),'') if command[3:5]==['image','inspect'] else subprocess.CompletedProcess(command,255,'','exec /fixture: no such file or directory')):
   with self.assertRaisesRegex(RuntimeError,'Probe execution failed'):load_runtime(Path(tmp)/'fixture.tar')
 def test_executable_probe_is_bound_to_actual_archive_and_has_no_network(self):
  image='sha256:'+'a'*64
  with tempfile.TemporaryDirectory() as tmp,patch('native_preflight.node_identity',return_value=image),patch('native_preflight.archive_image',return_value='sha256:'+'a'*64) as archive,patch('native_preflight.sha',return_value='archive'),patch('native_preflight.workload_runtime',return_value={'status':'PASS'}),patch('subprocess.run',side_effect=lambda command,**kw:subprocess.CompletedProcess(command,0,json.dumps([dict(Id=image)]),'') if command[3:5]==['image','inspect'] else subprocess.CompletedProcess(command,0,json.dumps(dict(kind='network_denial',reason='refused',status=0,elapsed_ms=0)),'')) as run:
   self.assertEqual(load_runtime(Path(tmp)/'fixture.tar')['status'],'PASS')
   archive.assert_called_once_with(Path(tmp)/'fixture.tar')
   command=run.call_args.args[0];self.assertEqual(command[command.index('--network')+1],'none');self.assertIn('--read-only',command);self.assertIn(image,command)
 def test_actual_firewall_producer_emits_common_receipt_shape(self):
  import runpy,sys,native_cluster
  from native_evidence import read_pass
  root=Path(__file__).resolve().parents[2]
  with tempfile.TemporaryDirectory() as tmp:
   directory=Path(tmp);out=directory/'out';work=directory/'work';(work/'operator').mkdir(parents=True);(work/'operator/certificate.der').write_bytes(b'synthetic certificate')
   handoff=directory/'healthy-cluster.json';handoff.write_text(json.dumps(dict(image='pinned')));(directory/'active-fixture.json').write_text(json.dumps(dict(fixture_image='pinned')))
   class Cluster:
    nodes=dict(app='fixture-app',judge='fixture-judge');prefix='fixture'
    def docker(self,*args):return json.dumps([dict(NetworkSettings=dict(Networks={'fixture':dict(IPAddress='172.18.0.2')}))])
    def kubectl(self,*args,**kw):
     if 'service/wrong-original-api' in args:return json.dumps(dict(spec=dict(clusterIP='10.43.0.2')))
     if any('pod/source-' in arg for arg in args):return json.dumps(dict(status=dict(phase='Running')))
     return '{}'
    def wait(self,check,*a,**kw):assert check()
    def exec(self,*args,**kw):return '200' if 'python3' in args else '{}'
   cluster=Cluster();cluster.work=work
   class Child:
    def terminate(self):pass
   def run(command,**kw):
    url=next(arg for arg in command if arg.startswith('http'))
    value=dict(kind='network_denial',reason='timeout',status=0,elapsed_ms=3000)
    if url=='https://10.43.0.1/readyz':value.update(kind='http',reason='response',status=401)
    if '18080' in url:value.update(kind='http',reason='response',status=403)
    return subprocess.CompletedProcess(command,0,json.dumps(value),'')
   argv=['native-host-firewall.py','--handoff',str(handoff),'--output',str(out)]
   with patch('sys.argv',argv),patch.object(native_cluster.Cluster,'reuse',return_value=cluster),patch('subprocess.run',side_effect=run),patch('subprocess.Popen',return_value=Child()),patch('builtins.print'):
    runpy.run_path(str(root/'tools/observability/native-host-firewall.py'),run_name='__main__')
   result=read_pass(out/'result.json');self.assertEqual(len(result['checks']),26);self.assertEqual(len(result['observations']),26)
   self.assertEqual(result['observations']['app_exact_api_service_post_dnat']['status'],401)

class WorkloadTransitions(unittest.TestCase):
 def runtime(self,fault=None,explicit_name=False):
  from native_preflight import workload_runtime
  image='sha256:'+'a'*64;events=[];samples=[0];stopped=[False];removed=[False]
  options=dict(name='m014-executable-plan-auth-service',cpu_limit='.1') if explicit_name else {}
  def execute(command,**kwargs):
   args=command[3:];events.append(args)
   out=''
   if args[0]=='run':out='original-container'
   elif args[0]=='inspect':out=json.dumps([dict(Id='original-container',Image=image,RestartCount=0,State=dict(Running=True,ExitCode=0,OOMKilled=False))])
   elif args[0]=='logs':out=json.dumps(dict(service='auth-service',message='Synthetic fixture verdict',event='submission.verdict.persisted',correlation_id='fixture',attempt_id='fixture',submission_id=1))
   elif 'workload-control' in args:
    requested=json.loads(kwargs['input']);samples[0]=requested['Samples'];out=json.dumps(dict(samples=samples[0],burst=1,failed_observations=False,service='auth-service'))
   elif 'workload-probe' in args:
    n=samples[0]
    if fault=='timeout' and n==3100:raise subprocess.TimeoutExpired(command,15,output=json.dumps(dict(status='BLOCKED',endpoints=[dict(endpoint='health',http_status=200,observed_at='original')])).encode(),stderr=b'private')
    out=json.dumps(dict(status='PASS',mode='auth-service',metrics_service='auth-service',health_status=200,metrics_status=200,endpoints=[dict(endpoint='health',http_status=200),dict(endpoint='metrics',http_status=200,fixture_sample_count=n-1 if fault=='count' and n else n,unique_slots=n,valid_exposition=True,required_families=True,identity_verified=True)]))
   elif args[0]=='stop':stopped[0]=True
   elif args[0]=='rm':removed[0]=True
   elif args[0]=='ps':
    assert removed[0]
    out='' if fault!='cleanup' else '{}'
   else:raise AssertionError(args)
   return subprocess.CompletedProcess(command,0,out,'')
  with patch('subprocess.run',side_effect=execute):
   if fault=='timeout':
    from native_probe import WorkloadProbeError
    with self.assertRaises(WorkloadProbeError) as caught:workload_runtime(image,'auth-service',**options)
    self.assertTrue(caught.exception.diagnostic['command_timeout']);self.assertIsNone(caught.exception.diagnostic['exit_status'])
    self.assertEqual(caught.exception.diagnostic['endpoint_diagnostics'][0]['observed_at'],'original')
    self.assertTrue(caught.exception.runtime_observation['cleanup']['remaining'] is False)
   elif fault:
    with self.assertRaises(AssertionError):workload_runtime(image,'auth-service',**options)
   else:
    result=workload_runtime(image,'auth-service',**options)
    self.assertEqual([r['samples'] for r in result['transitions']],[3100,0]);self.assertTrue(result['cleanup']['remaining'] is False)
    self.assertTrue(stopped[0]);self.assertTrue(removed[0])
    self.assertEqual([c[-1] for c in events if 'workload-probe' in c],['auth-service','3100','0'])
    if explicit_name:
     self.assertEqual(events[0][events[0].index('--name')+1],options['name']);self.assertEqual(events[0][events[0].index('--cpus')+1],'.1');self.assertIn(['rm','-f','original-container'],events)
  self.assertTrue(removed[0])
 def test_actual_runtime_driver_checks_zero_oversized_recovery_and_cleanup(self):self.runtime()
 def test_wrong_archived_sample_count_is_not_accepted(self):self.runtime('count')
 def test_cleanup_absence_is_required(self):self.runtime('cleanup')

 def test_archived_probe_timeout_retains_primary_diagnostics(self):self.runtime('timeout')

 def test_phase_c_names_are_known_before_any_runtime_creation(self):self.runtime(explicit_name=True)

class OwnedCleanup(unittest.TestCase):
 def test_name_collision_never_removes_an_existing_container(self):
  from native_preflight import workload_runtime
  commands=[]
  def command(argv,**kwargs):
   args=argv[3:];commands.append(args)
   return subprocess.CompletedProcess(argv,125 if args[0]=='run' else 0,'','name collision')
  with patch('subprocess.run',side_effect=command):
   with self.assertRaises(subprocess.CalledProcessError):workload_runtime('sha256:'+'a'*64,'auth-service',name='m014-executable-plan-auth-service',cpu_limit='.1')
  self.assertFalse(any(c[0]=='rm' for c in commands),'No returned owned ID: must preserve the colliding container')
