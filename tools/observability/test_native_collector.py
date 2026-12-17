"""Execute the real collector, Fixture transport and native_http contract offline.

Only Kubernetes/HTTP endpoints and elapsed waiting are doubled. No successful
collector child or Fixture.http replacement can bypass the source health call.
"""
import ast,datetime,contextlib,io,json,os,runpy,subprocess,sys,tempfile,unittest
from pathlib import Path
from urllib.parse import urlparse,parse_qs
from unittest.mock import patch
import native_cluster,native_http
from native_samples import LABELS,URL
from native_probe import WorkloadProbeError,management_failure
TOOLS=Path(__file__).resolve().parent

class CollectorTransport(unittest.TestCase):
 def collector(self,legacy=False,probe_failure=None,fault=None):
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp);handoff=root/'handoff.json';handoff.write_text('{"image":"pinned"}')
   output=root/'collector';events=[];state={};now=[0.];scaled=[True];oversized=[False];baseline_scrape=[None]
   (root/'source-startup.json').write_text(json.dumps(dict(status='PASS',image='pinned',modes={'auth-service':dict(pod_uid='original-auth',node='app',container_id='auth',image=dict(userSpecifiedImage='pinned'),container=dict(restartCount=0))})))
   def tick(seconds=0):now[0]+=max(seconds,.001);return now[0]
   def source(name):return state.setdefault(name,dict(sequence=0,samples=0,burst=1,failed_observations=False,service=name))
   def kubectl(*args,**kwargs):
    if args[:3]==('get','pods','-A'):
     events.append('health-pods')
     return json.dumps(dict(items=[dict(metadata=dict(name='auth-service',namespace='astracode-app',uid='replaced' if fault=='replacement' else 'original-auth'),spec=dict(nodeName='app',containers=[dict(image='pinned')]),status=dict(phase='Running',containerStatuses=[dict(ready=True,restartCount=0,containerID='containerd://auth')]))]))
    if 'workload-probe' in args:
     self.assertEqual(args[args.index('workload-probe')+1],'auth-service');self.assertGreater(kwargs['timeout'],0)
     samples=source('auth-service')['samples'];events.append('health-and-metrics-probe')
     if fault=='command' and samples==3100:
      result=subprocess.CompletedProcess(['/fixture','workload-probe','auth-service','3100'],2,json.dumps(dict(status='BLOCKED',mode='auth-service',endpoints=[dict(endpoint='metrics',http_status=200,error_category='compression',observed_at='original')])), 'command terminated with exit code 2')
      raise WorkloadProbeError(management_failure(result.args,result))
     return json.dumps(dict(status='PASS',mode='auth-service',metrics_service='wrong' if fault=='probe-identity' and samples else 'auth-service',health_status=500 if probe_failure=='health' and samples else 200,metrics_status=500 if probe_failure=='metrics' and samples else 200,endpoints=[dict(endpoint='health',http_status=200),dict(endpoint='metrics',http_status=200,valid_exposition=True,required_families=True,identity_verified=True,fixture_sample_count=samples-1 if fault=='count' and samples else samples,unique_slots=samples-1 if fault=='duplicate' and samples else samples)]))
    if 'scale' in args:scaled[0]=args[-1]=='--replicas=1';return '{}'
    if 'deployments' in args:return json.dumps(dict(items=[dict(metadata=dict(name='alloy',generation=1),status=dict(readyReplicas=1,observedGeneration=1,updatedReplicas=1))]))
    if 'pods' in args:
     if not scaled[0]:return '{"items":[]}'
     return json.dumps(dict(items=[dict(status=dict(podIP='10.42.0.2'))]))
    raise AssertionError(('Unexpected Kubernetes boundary',args))
   class Cluster:
    work=root
    output=root/'collector'
    prefix='fixture';nodes=dict(app='fixture-app')
    def kubectl(self,*args,**kwargs):return kubectl(*args,**kwargs)
    def exec(self,role,*args,content=None,**kwargs):
     if any('native_http.py' in arg for arg in args):return json.dumps(native_http.execute(json.loads(content)))
     if 'nft' in args:events.append('nft-fault-boundary');return ''
     if 'python3' in args:return json.dumps([dict(name='0.log',bytes=5000000),dict(name='1.log',bytes=5000000)])
     raise AssertionError(('Unexpected guest boundary',args))
    def wait(self,check,description,timeout):
     self_result=check();events.append(description);assert self_result,description
   def command(command,**kwargs):
    # The real native_http source branch must use exactly this narrow client.
    self.assertEqual(command[:2],['/bin/kubectl','--request-timeout=5s'])
    self.assertIn('workload-control',command);name=command[-1];values=json.loads(kwargs['input']);s=source(name)
    s['sequence']+=10
    for key,target in [('Samples','samples'),('Burst','burst'),('FailObservations','failed_observations')]:
     if key in values:s[target]=values[key]
    if name=='auth-service' and s['samples']==3100:oversized[0]=True
    events.append(('control',name,values))
    return subprocess.CompletedProcess(command,0,json.dumps(s),'')
   def lookup(command,**kwargs):
    name=next(arg.removeprefix('service/') for arg in command if arg.startswith('service/'))
    return json.dumps(dict(spec=dict(clusterIP={'alloy':'10.43.0.2','prometheus':'10.43.0.3','victorialogs':'10.43.0.4'}[name]))).encode()
   class Response:
    status=200
    def __init__(self,data):self.data=data.encode()
    def __enter__(self):return self
    def __exit__(self,*args):pass
    def read(self,size):return self.data[:size]
   def http(request,**kwargs):
    url=urlparse(request.full_url)
    if url.hostname=='10.43.0.2':return Response('loki_write_sent_entries_total 100\n')
    if url.hostname=='10.43.0.4':return Response('{"rows":10,"unique":10}\n')
    if url.path=='/api/v1/targets':
     samples=source('auth-service')['samples'];failed=samples==3100
     errors={'malformed':'gzip: invalid header','transport':'connection refused','generic':'scrape error'}
     labels=dict(LABELS)
     if fault=='target':labels['instance']='wrong:9400'
     at=0 if fault=='stale' else 1000+tick()
     if not oversized[0]:baseline_scrape[0]=at
     if fault=='stale-rejection' and failed:at=baseline_scrape[0]
     recovery_failure=fault=='recovery' and oversized[0] and not failed
     row=dict(labels=labels,scrapePool='applications',scrapeUrl=URL,health='down' if failed or recovery_failure else 'up',lastError=errors.get(fault,'sample limit exceeded') if failed or recovery_failure else '',lastScrape=datetime.datetime.fromtimestamp(at,datetime.timezone.utc).isoformat())
     events.append(('target',row));return Response(json.dumps(dict(status='success',data=dict(activeTargets=[row]))))
    query=parse_qs(url.query)['query'][0];rows=[]
    if query.startswith('up{'):
     value=0 if source('auth-service')['samples']==3100 else 1;rows=[dict(metric=dict(LABELS,__name__='up'),value=[1000+tick(),str(value)])]
    elif query.startswith('astra_fixture_sample{') and fault=='ingestion' and source('auth-service')['samples']:
     rows=[dict(metric=dict(LABELS,slot='0'),value=[1000+tick(),'1'])]
    elif query.startswith('timestamp(up'):
     rows=[dict(metric=dict(LABELS),value=[1000+tick(),str(1000+tick())])]
    elif query.startswith('astra_observation_success{'):
     value=0 if source('submission-service')['failed_observations'] else 1;rows=[dict(value=[0,str(value)])]
    events.append(('prom',query,rows))
    return Response(json.dumps(dict(data=dict(result=rows))))
   path=TOOLS/'native-collector.py';code=path.read_text()
   if legacy:
    line="    verify_sample_limit(f,startup,result['sample_limit'])"
    assert line in code
    code=code.replace(line,"    assert f.http('source','/health',source='auth-service')==''")
   argv=[str(path),'--handoff',str(handoff),'--output',str(output)]
   original=Path.exists
   def exists(path):return True if str(path)=='/.dockerenv' else original(path)
   with patch.dict(os.environ,M014_NATIVE_STACK='1'),patch.object(Path,'exists',exists),patch.object(native_cluster.Cluster,'reuse',return_value=Cluster()),patch('sys.argv',argv),patch('time.monotonic',side_effect=tick),patch('time.time',side_effect=lambda:1000+tick()),patch('time.sleep',side_effect=tick),patch('subprocess.run',side_effect=command),patch('subprocess.check_output',side_effect=lookup),patch('urllib.request.urlopen',side_effect=http),patch('subprocess.Popen',side_effect=AssertionError('No real child permitted')),contextlib.redirect_stdout(io.StringIO()):
    if legacy:
     with self.assertRaisesRegex(ValueError,'source control only'):exec(compile(code,str(path),'exec'),dict(__name__='__main__'))
    elif probe_failure or fault:
     with self.assertRaises((AssertionError,WorkloadProbeError)):exec(compile(code,str(path),'exec'),dict(__name__='__main__'))
    else:runpy.run_path(str(path),run_name='__main__')
   return json.loads((output/'result.json').read_text()),events
 def test_old_fail_new_pass_through_actual_collector_and_transport(self):
  old,events=self.collector(legacy=True)
  self.assertEqual(old['status'],'BLOCKED');self.assertIn('source control only',old['error'])
  self.assertEqual(len(old['checks']),3)
  result,events=self.collector();self.assertEqual(result['status'],'PASS');self.assertEqual(len(result['checks']),6)
  self.assertEqual(result['sample_limit_source_health']['auth-service']['health_status'],200)
  self.assertEqual(result['sample_limit_source_health']['auth-service']['metrics_status'],200)
  refusal=events.index('fresh exact 3000-sample limit rejection');health=events.index('health-and-metrics-probe');recovery=events.index('fresh exact scrape recovery')
  self.assertLess(health,refusal);self.assertLess(refusal,recovery)
  self.assertTrue(any(e[0]=='prom' and e[1].startswith('astra_fixture_sample{') and e[2]==[] for e in events if isinstance(e,tuple)))
 def test_real_health_and_metrics_failure_block_collector_completion(self):
  for endpoint in ['health','metrics']:
   with self.subTest(endpoint=endpoint):
    result,events=self.collector(probe_failure=endpoint);self.assertEqual(result['status'],'BLOCKED')
    self.assertNotIn('sample_limit_3000_failure_preserves_source_health',result['checks'])
 def test_scrape_cause_and_recovery_negative_matrix(self):
  for fault in ['malformed','transport','target','stale','stale-rejection','ingestion','generic','count','duplicate','probe-identity','replacement','recovery','command']:
   with self.subTest(fault=fault):
    result,events=self.collector(fault=fault)
    self.assertEqual(result['status'],'BLOCKED')
    self.assertNotIn('sample_limit_3000_failure_preserves_source_health',result['checks'])
    if fault=='command':
     self.assertEqual(result['primary_command_failure']['exit_status'],2)
     self.assertEqual(result['primary_command_failure']['endpoint_diagnostics'][0]['error_category'],'compression')
 def test_actual_docker_adapter_retains_primary_probe_failure(self):
  process=subprocess.CompletedProcess([],2,json.dumps(dict(status='BLOCKED',metrics='SENSITIVE_PAYLOAD',endpoints=[dict(endpoint='metrics',error_category='compression',error_message='SENSITIVE_PAYLOAD',observed_at='original')])), 'SENSITIVE_PAYLOAD')
  with patch('subprocess.run',return_value=process):
   with self.assertRaises(WorkloadProbeError) as caught:native_cluster.Cluster.docker('exec','fixed-node','/fixture','workload-probe','auth-service','3100')
  diagnostic=caught.exception.diagnostic
  self.assertEqual(diagnostic['exit_status'],2);self.assertEqual(diagnostic['endpoint_diagnostics'][0]['observed_at'],'original')
  self.assertNotIn('SENSITIVE_PAYLOAD',json.dumps(diagnostic))
 def test_probe_timeout_preserves_partial_diagnostics_without_invented_exit(self):
  raw=json.dumps(dict(status='BLOCKED',endpoints=[dict(endpoint='health',http_status=200,observed_at='original')])).encode()
  with patch('subprocess.run',side_effect=subprocess.TimeoutExpired(['fixed'],1,output=raw,stderr=b'private')):
   with self.assertRaises(WorkloadProbeError) as caught:native_cluster.Cluster.docker('exec','fixed','/fixture','workload-probe','auth-service')
  value=caught.exception.diagnostic
  self.assertIsNone(value['exit_status']);self.assertTrue(value['command_timeout']);self.assertEqual(value['endpoint_diagnostics'][0]['observed_at'],'original')
 def test_all_direct_source_http_callers_use_only_the_control_contract(self):
  calls=[]
  for path in TOOLS.glob('*.py'):
   for node in ast.walk(ast.parse(path.read_text())):
    if isinstance(node,ast.Call) and isinstance(node.func,ast.Attribute) and node.func.attr=='http' and node.args and isinstance(node.args[0],ast.Constant) and node.args[0].value=='source':
     calls.append((path.name,node.lineno));self.assertEqual(ast.literal_eval(node.args[1]),'/fixture')
     self.assertEqual(next(ast.literal_eval(k.value) for k in node.keywords if k.arg=='method'),'PUT')
  self.assertEqual([name for name,line in calls],['native_support.py'])
