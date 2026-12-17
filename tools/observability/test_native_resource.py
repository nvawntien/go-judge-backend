"""Deterministic resource acceptance refusal. No elapsed runtime is simulated as native proof."""
import copy,json,tempfile,time,unittest
from pathlib import Path
from unittest.mock import patch
from native_resource import evaluate,LIMITS,scalar,browser_ready,measure,memory_snapshot,INGESTED_ROWS_METRIC
from native_sources import MODES

def startup_evidence():
 return dict(status='PASS',image='pinned',modes={n:dict(status='PASS',pod_uid=n,node='judge' if n=='judge-worker' else 'app',container_id=n,image=dict(userSpecifiedImage='pinned'),container=dict(restartCount=0)) for n in MODES})
from native_evidence import identity,receipt,validate_prerequisites,PHASES
class AcceptanceThresholds(unittest.TestCase):
 def inputs(self):
  base=dict(sources={n:dict(uid=n,image='pinned',node='judge' if n=='judge-worker' else 'app',container_id=n,ready=True,restarts=0,health_status=200,metrics_status=200) for n in ['auth-service','problem-service','submission-service','judge-worker','envoy']},monotonic=0,utc=10000,evictions=[],components={name:dict(uid=name,image='pinned',ready=True,restarts=0,cpu=dict(usage_usec=0,throttled_usec=0),working_set=int(memory*.5),rss=100,memory_current=100,memory_events=dict(oom_kill=0),logs=[],api_connections=2 if name=='alloy' else 0) for name,(cpu,memory) in LIMITS.items()},storage=dict(uuid='filesystem',image_bytes=4294967296,used=400000000,parent_free=10000000000,plugin_bytes=237485520,wal=100,head_chunks=100),active_series=100,head_series=100,compactions=0,rows_ingested=0,samples_appended=0,k3s_cpu_ticks=0,ticks_per_second=100)
  samples=[]
  for t in range(0,1801,10):
   row=copy.deepcopy(base);row.update(monotonic=t,utc=10000+t)
   for c in row['components'].values():c['cpu']['usage_usec']=t*1000
   samples.append(row)
  queries=[dict(view=view,started_utc=(10000+t)*1000,finished_utc=(10000+t)*1000+100,elapsed_ms=100,status=200,valid=True) for view in ['system-overview','judging-overview','explore'] for t in range(0,1801,30)]
  return samples,queries
 def test_fixed_budget_pass_and_actual_sample_duration(self):
  samples,queries=self.inputs();value=evaluate(samples,queries,duration=1,source_startup=startup_evidence())
  self.assertEqual(value['status'],'PASS');self.assertEqual(value['duration_seconds'],1800);self.assertEqual(value['views']['explore']['p95_ms'],100)
 def test_missing_or_failing_acceptance_never_passes(self):
  for change in ['duration','gap','missing','nan','memory','cpu','restart','oom','readiness','replacement','series','storage','reserve','plugin','latency','query_error','view_missing','query_gap','eviction','uuid','source_missing','source_unhealthy','source_restarted']:
   with self.subTest(change=change):
    samples,queries=self.inputs();row=samples[-1]['components']['alloy']
    if change=='duration':samples.pop()
    elif change=='gap':del samples[1:8]
    elif change=='missing':del samples[-1]['head_series']
    elif change=='nan':samples[-1]['rows_ingested']=float('nan')
    elif change=='memory':row['working_set']=int(LIMITS['alloy'][1]*.81)
    elif change=='cpu':row['cpu']['usage_usec']=1800*1000000
    elif change=='restart':row['restarts']=1
    elif change=='oom':row['memory_events']['oom_kill']=1
    elif change=='readiness':row['ready']=False
    elif change=='replacement':row['uid']='other'
    elif change=='series':samples[-1]['active_series']=6001
    elif change=='storage':samples[-1]['storage']['used']=4294967296*.81
    elif change=='reserve':samples[-1]['storage']['parent_free']=8589934591
    elif change=='plugin':samples[-1]['storage']['plugin_bytes']=1
    elif change=='latency':
     for q in queries:q['elapsed_ms']=5001
    elif change=='query_error':queries[5]['valid']=False
    elif change=='view_missing':queries=[q for q in queries if q['view']!='explore']
    elif change=='query_gap':queries=[q for q in queries if not (10050000<q['started_utc']<11000000)]
    elif change=='eviction':samples[-1]['evictions']=['Evicted']
    elif change=='source_missing':del samples[-1]['sources']
    elif change=='source_unhealthy':samples[-1]['sources']['judge-worker']['health_status']=500
    elif change=='source_restarted':samples[-1]['sources']['judge-worker']['restarts']=1
    else:samples[-1]['storage']['uuid']='different'
    with self.assertRaises((AssertionError,KeyError)):evaluate(samples,queries,duration=2000,source_startup=startup_evidence())
 def test_replacement_before_first_resource_sample_cannot_become_new_baseline(self):
  for field,value in [('uid','replacement'),('image','other'),('node','app'),('container_id','other'),('restarts',1)]:
   samples,queries=self.inputs()
   for sample in samples:sample['sources']['judge-worker'][field]=value
   with self.subTest(field=field),self.assertRaises(AssertionError):evaluate(samples,queries,source_startup=startup_evidence())
 def test_missing_pod_memory_cannot_fall_back_to_container_or_zero(self):
  self.assertEqual(memory_snapshot(dict(workingSetBytes=100,rssBytes=50),dict(workingSetBytes=150))['working_set'],150)
  for pod in [{},dict(workingSetBytes=None),dict(workingSetBytes=float('nan'))]:
   with self.assertRaises((KeyError,AssertionError)):memory_snapshot(dict(workingSetBytes=100,rssBytes=50),pod)
 def test_locked_victorialogs_actual_ingestion_counter(self):
  # Actual pinned v1.55.0 response after one standalone JSON-line insert.
  self.assertEqual(scalar('vl_rows_ingested_total{type="jsonline"} 1',INGESTED_ROWS_METRIC),1)
  with self.assertRaises(AssertionError):scalar('vm_rows_ingested_total 1',INGESTED_ROWS_METRIC)
 def test_required_metric_presence_and_numeric_parse(self):
  self.assertEqual(scalar('counter{a="b"} 0\ncounter{a="c"} 1','counter'),1)
  for raw in ['','other 0','counter NaN','counter rubbish']:
   with self.assertRaises((AssertionError,ValueError)):scalar(raw,'counter')
 def test_browser_ready_identity_role_freshness_and_view_requirements(self):
  with tempfile.TemporaryDirectory() as tmp:
   out=Path(tmp);value=dict(status='PASS',fixture={'ids':'current'},role='Editor',isGrafanaAdmin=False,utc=time.time(),views={v:'PASS' for v in ['system-overview','judging-overview','explore']})
   for key,bad in [('status','BLOCKED'),('role','Viewer'),('fixture',{}),('utc',time.time()-31),('views',{})]:
    wrong=dict(value,**{key:bad});(out/'resource-browser-ready.json').write_text(json.dumps(wrong))
    with self.assertRaises(AssertionError):browser_ready(out,{'ids':'current'})
 def test_stale_completion_abort_or_start_refuses_resource_execution(self):
  for name in ['resource-start.json','resource-end.json','resource-result.json','resource-browser.json','abort-validation']:
   with tempfile.TemporaryDirectory() as tmp:
    out=Path(tmp);(out/name).touch()
    with self.assertRaisesRegex(AssertionError,'Stale resource marker'):measure(None,out,1800)
 def test_bound_phase_results_cannot_be_missing_tampered_or_other_fixture(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp);f=dict(ids={'app':'current'});proof=root/'proof.json';proof.write_text('{"status":"PASS"}')
   phases={p:receipt(root,f,p,['actual-command'],[proof],0) for p in PHASES};manifest=dict(status='PASS',fixture=f,phases=phases);p=root/'prerequisites.json';p.write_text(json.dumps(manifest))
   with self.assertRaises((AssertionError,FileNotFoundError,KeyError)):validate_prerequisites(p,f)
   with self.assertRaises(AssertionError):validate_prerequisites(p,{'ids':{'app':'stale'}})
   proof.write_text('{"status":"BLOCKED"}')
   with self.assertRaises((AssertionError,FileNotFoundError,KeyError)):validate_prerequisites(p,f)
   proof.unlink()
   with self.assertRaises(FileNotFoundError):validate_prerequisites(p,f)

 def test_actual_sampler_cadence_and_startup_identity_with_slow_transport(self):
  import contextlib,inspect,io,native_resource
  for scenario in ['old-sleep','bounded-cadence','replacement-before-window']:
   with self.subTest(scenario=scenario),tempfile.TemporaryDirectory() as tmp:
    root=Path(tmp);out=root/'stack';out.mkdir();now=[0.]
    meta=dict(image='locked',prefix='unique',nodes=dict(app='app',judge='judge'),ids={},host_pids={},work='private')
    (out/'healthy-cluster.json').write_text(json.dumps(meta));fixture=identity(meta)
    startup=dict(startup_evidence(),nodes=fixture['nodes']);(out/'source-startup.json').write_text(json.dumps(startup))
    marker=out/'resource-browser-ready.json';marker.write_text(json.dumps(dict(status='PASS',fixture=fixture,role='Editor',isGrafanaAdmin=False,utc=10000,views={v:'PASS' for v in ['system-overview','judging-overview','explore']})))
    from native_evidence import digest
    manifest=dict(browser_ready_sha256=digest(marker))
    base=self.inputs()[0][0]
    queries=[dict(view=view,started_utc=(10000+t)*1000,finished_utc=(10000+t)*1000+100,elapsed_ms=100,status=200,valid=True) for view in ['system-overview','judging-overview','explore'] for t in range(0,2101,30)]
    class Cluster:
     def exec(self,*args,**kwargs):
      # 20s node capture plus 1s management/transport overhead, below outer 30s.
      now[0]+=21;row=copy.deepcopy(base);row.update(monotonic=now[0],utc=10000+now[0],capture_seconds=20)
      for component in row['components'].values():component['cpu']['usage_usec']=int(now[0]*1000)
      if scenario=='replacement-before-window':row['sources']['judge-worker']['uid']='replacement'
      if now[0]>=1821:(out/'resource-browser.json').write_text(json.dumps(dict(status='PASS',fixture=fixture,queries=queries)))
      return json.dumps(row)
    selected=measure
    if scenario=='old-sleep':
     code=inspect.getsource(measure);self.assertIn('time.sleep(max(0,next_sample-time.monotonic()))',code)
     namespace=dict(vars(native_resource));exec(code.replace('time.sleep(max(0,next_sample-time.monotonic()))','time.sleep(10)'),namespace);selected=namespace['measure']
    with patch('native_evidence.validate_prerequisites',return_value=manifest),patch('time.monotonic',side_effect=lambda:now[0]),patch('time.time',side_effect=lambda:10000+now[0]),patch('time.sleep',side_effect=lambda seconds:now.__setitem__(0,now[0]+seconds)),contextlib.redirect_stdout(io.StringIO()):
     if scenario=='bounded-cadence':selected(Cluster(),out,1800)
     else:
      with self.assertRaises(AssertionError):selected(Cluster(),out,1800)
    result=json.loads((out/'resource-result.json').read_text())
    self.assertEqual(result['status'],'PASS' if scenario=='bounded-cadence' else 'BLOCKED')
    if scenario=='replacement-before-window':self.assertFalse((out/'resource-start.json').exists())
