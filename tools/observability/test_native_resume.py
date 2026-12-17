import copy,json,os,tempfile,unittest
from pathlib import Path
from native_resume import process_identity,same_process,recover_receipts
class RetainedContinuation(unittest.TestCase):
 def test_process_reuse_cannot_attach_to_changed_pid_identity(self):
  actual=process_identity(os.getpid());self.assertTrue(same_process(actual))
  self.assertFalse(same_process(dict(actual,start_ticks='changed')))
  self.assertFalse(same_process(dict(actual,command_sha256='changed')))
  self.assertFalse(same_process(dict(actual,pid=99999999)))
 def test_all_actual_results_required_and_exit_statuses_not_invented(self):
  paths=['stack/source-startup.json','alloy-update/result.json','retirement-policy/result.json','security/result.json','submission-service-mapping.json','judge-worker-mapping.json','production-restored.json','operator/result.json','operator-denials/denials-result.json','host-firewall/result.json','admitted-attempt-2/result.json','shared-listener/result.json','browser/browser-result.json','collector/result.json']
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp);fixture=dict(nodes={'app':'actual','judge':'actual-judge'})
   for relative in paths:
    p=root/relative;p.parent.mkdir(parents=True,exist_ok=True);p.write_text(json.dumps(dict(status='PASS',nodes=fixture['nodes'],checks=dict(criterion='PASS'))))
   (root/'stack/healthy-cluster.json').write_text(json.dumps(fixture));(root/'admitted-failure.json').write_text('{"status":"BLOCKED"}')
   (root/'admitted-repair.json').write_text(json.dumps(dict(fixture=fixture)))
   (root/'collector-console.txt').write_text((root/'collector/result.json').read_text()+'\n')
   result=recover_receipts(root,fixture,'python');self.assertEqual(len(result),14)
   self.assertTrue(all(r['process_exit_code'] is None and r['timing_scope'].startswith('receipt revalidation') for r in result.values()))
   with self.assertRaises(AssertionError):recover_receipts(root,dict(nodes={'app':'stale'}),'python')
   (root/'collector-console.txt').write_text('{"status":"BLOCKED"}\n')
   with self.assertRaises(AssertionError):recover_receipts(root,fixture,'python')
   (root/'collector-console.txt').write_text((root/'collector/result.json').read_text()+'\n');(root/'security/result.json').unlink()
   with self.assertRaises(FileNotFoundError):recover_receipts(root,fixture,'python')
