"""Real local child processes only. No containers, nodes or native acceptance."""
import copy,json,os,signal,subprocess,sys,tempfile,time,unittest
from pathlib import Path
from native_evidence import PHASES,receipt,validate_prerequisites
from native_supervisor import Supervisor,verify_execution

class Supervision(unittest.TestCase):
 def test_original_exit_status_deadline_and_durable_execution(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp);s=Supervisor(root)
   child=s.spawn([sys.executable,'-c','raise SystemExit(7)'])
   self.assertEqual(child.wait(timeout=5),7)
   self.assertEqual(json.loads(child.path.read_text())['exit_code'],7)
   with self.assertRaises(AssertionError):s.execution(child)
   good=s.spawn([sys.executable,'-c','pass']);self.assertEqual(good.wait(timeout=5),0)
   proof=s.execution(good);s.heartbeat();verify_execution(root,proof,s.row)
   wrong=dict(proof,started_monotonic=proof['started_monotonic']-1)
   with self.assertRaises(AssertionError):verify_execution(root,wrong,s.row)
   hanging=s.spawn([sys.executable,'-c','import time;time.sleep(60)'],start_new_session=True)
   try:
    with self.assertRaises(subprocess.TimeoutExpired):hanging.wait(timeout=.02)
    self.assertTrue(json.loads(hanging.path.read_text())['deadline_exceeded'])
   finally:os.killpg(hanging.pid,signal.SIGTERM);self.assertEqual(hanging.wait(timeout=5),-signal.SIGTERM)
   with self.assertRaises(AssertionError):s.execution(hanging)
   s.finish('BLOCKED')
 def test_complete_gate_requires_original_live_identities_and_receipts(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp);s=Supervisor(root);children=[]
   try:
    roles=['owner','judge-observer','authority','edge','resource-browser']
    children=[s.spawn([sys.executable,'-c','import time;time.sleep(60)'],start_new_session=True) for role in roles]
    fixture=dict(ids={'app':'unique-app','judge':'unique-judge'});proof=root/'actual.json';proof.write_text('{"status":"PASS"}')
    phases={}
    for phase in PHASES:
     started=time.monotonic();execution=s.execution(started=started,command=['verify',phase])
     phases[phase]=receipt(root,fixture,phase,['verify',phase],[proof],started,execution=execution)
    manifest=dict(status='PASS',fixture=fixture,phases=phases,run_id=s.row['run_id'],live_processes=[dict(role=role,path=str(child.path.relative_to(root)),process=child.row['process']) for role,child in zip(roles,children)])
    path=root/'prerequisites.json';path.write_text(json.dumps(manifest));s.heartbeat()
    self.assertEqual(validate_prerequisites(path,fixture)['run_id'],s.row['run_id'])
    for damage in ['missing','failed','wrong-run','reconstructed-time','stale-parent','absent-original','changed-artifact']:
     with self.subTest(damage=damage):
      broken=copy.deepcopy(manifest)
      if damage=='missing':del broken['phases']['collector']
      elif damage=='failed':broken['phases']['collector']['status']='BLOCKED'
      elif damage=='wrong-run':broken['run_id']='reused'
      elif damage=='reconstructed-time':broken['phases']['collector']['execution']['finished_monotonic']+=1
      elif damage=='stale-parent':s.row['heartbeat_monotonic']=time.monotonic()-16;s.row['heartbeat_utc']=time.time();from native_supervisor import atomic;atomic(s.path,s.row)
      elif damage=='absent-original':(root/'receipts/collector.json').unlink()
      else:proof.write_text('{"status":"BLOCKED"}')
      path.write_text(json.dumps(broken))
      with self.assertRaises((AssertionError,FileNotFoundError,KeyError)):validate_prerequisites(path,fixture)
      s.heartbeat();(root/'receipts/collector.json').write_text(json.dumps(phases['collector']));proof.write_text('{"status":"PASS"}')
    path.write_text(json.dumps(manifest));os.killpg(children[-1].pid,signal.SIGTERM);children[-1].wait(timeout=5)
    with self.assertRaises(AssertionError):validate_prerequisites(path,fixture)
   finally:
    for child in children:
     if child.poll() is None:os.killpg(child.pid,signal.SIGTERM)
     child.wait(timeout=5)
    s.finish('BLOCKED')
 def test_term_is_recorded_without_claiming_sender_and_handlers_restore(self):
  with tempfile.TemporaryDirectory() as tmp:
   s=Supervisor(Path(tmp));previous=signal.getsignal(signal.SIGTERM);s.install_signals()
   try:
    with self.assertRaises(InterruptedError):os.kill(os.getpid(),signal.SIGTERM)
    row=json.loads(s.path.read_text());self.assertEqual(row['signal'],signal.SIGTERM);self.assertEqual(row['signal_sender'],'unknown')
   finally:s.finish('BLOCKED')
   self.assertEqual(signal.getsignal(signal.SIGTERM),previous)

class Cleanup(unittest.TestCase):
 def test_owner_records_cleanup_codes_and_preserves_private_work_on_failure(self):
  from unittest.mock import patch
  from native_cluster import Cluster
  for failed in [False,True]:
   with tempfile.TemporaryDirectory(prefix='m014-native-',dir='/var/tmp') as tmp,tempfile.TemporaryDirectory() as out:
    work=Path(tmp);(work/'private').write_text('synthetic')
    cluster=object.__new__(Cluster);cluster.work=work;cluster.output=Path(out);cluster.nodes={'app':'owned-app','judge':'owned-judge'};cluster.prefix='owned';cluster.network=True
    calls=[]
    def run(command,**options):
     self.assertIn('timeout',options);calls.append(command)
     return subprocess.CompletedProcess(command,1 if failed and 'rm' in command else 0,'','')
    with patch('subprocess.run',side_effect=run):
     if failed:
      with self.assertRaises(RuntimeError):cluster.__exit__()
     else:cluster.__exit__()
    result=json.loads((cluster.output/'cleanup-result.json').read_text())
    self.assertEqual(result['status'],'BLOCKED' if failed else 'PASS')
    self.assertEqual(work.exists(),failed)
    self.assertTrue(any('network' in command for command in calls))
