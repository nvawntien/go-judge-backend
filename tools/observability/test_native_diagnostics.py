"""Previous-container failure evidence is scoped and best effort."""
import json,tempfile,unittest
from pathlib import Path
from native_diagnostics import capture

class PreviousLogs(unittest.TestCase):
 def test_only_restarted_monitoring_containers_and_failure_recorded(self):
  def pod(name,namespace,container,restarts):
   return dict(metadata=dict(name=name,namespace=namespace),status=dict(containerStatuses=[dict(name=container,restartCount=restarts)]))
  rows=[pod('victorialogs-old','astracode-app','victorialogs',1),pod('grafana-broken','astracode-app','grafana',2),pod('alloy-healthy','astracode-app','alloy',0),pod('auth-sensitive','astracode-app','auth-service',1),pod('external','other','prometheus',1)]
  class Cluster:
   nodes={};calls=[]
   def kubectl(self,*args):
    self.calls.append(args)
    if args==('get','pods','-A','-o','json'):return json.dumps(dict(items=rows))
    if '--previous' in args:
     if 'pod/grafana-broken' in args:raise RuntimeError('sensitive detail not recorded')
     return 'previous output'
    return '{}'
  cluster=Cluster()
  with tempfile.TemporaryDirectory() as tmp:
   out=capture(cluster,Path(tmp));self.assertEqual((out/'previous-victorialogs-old-victorialogs.txt').read_text(),'previous output\n')
   prev=[row for row in cluster.calls if '--previous' in row]
   self.assertEqual(len(prev),2)
   self.assertEqual(json.loads((out/'capture.json').read_text())['failures'],[dict(probe='previous-grafana-broken-grafana',error_type='RuntimeError')])
   self.assertNotIn('sensitive detail',(out/'capture.json').read_text())
 def test_missing_pod_inventory_fails_diagnostic_without_fabricating_logs(self):
  class Cluster:
   nodes={}
   def kubectl(self,*args):
    if args==('get','pods','-A','-o','json'):raise RuntimeError('unavailable')
    return '{}'
  with tempfile.TemporaryDirectory() as tmp:
   out=capture(Cluster(),Path(tmp));rows=json.loads((out/'capture.json').read_text())['failures']
   self.assertTrue(any(row['probe']=='pods' for row in rows))
   self.assertTrue(any(row['probe']=='previous-logs-inventory' for row in rows))
   self.assertFalse(list(out.glob('previous-*.txt')))
 def test_kubelet_success_with_missing_container_log_is_recorded_unavailable(self):
  class Cluster:
   nodes={}
   def kubectl(self,*args):
    if args==('get','pods','-A','-o','json'):
     return json.dumps(dict(items=[dict(metadata=dict(name='victorialogs-test',namespace='astracode-app'),status=dict(containerStatuses=[dict(name='victorialogs',restartCount=1)]))]))
    if '--previous' in args:return 'unable to retrieve container logs for containerd://956e9dc4b853'
    return '{}'
  with tempfile.TemporaryDirectory() as tmp:
   out=capture(Cluster(),Path(tmp));rows=json.loads((out/'capture.json').read_text())['failures']
   self.assertIn(dict(probe='previous-victorialogs-test-victorialogs',error_type='RuntimeError'),rows)
   self.assertFalse((out/'previous-victorialogs-test-victorialogs.txt').exists())
