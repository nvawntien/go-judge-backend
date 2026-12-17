import copy,json,tempfile,unittest
from pathlib import Path
from native_sources import MODES,verify_sources
class SourcePrerequisites(unittest.TestCase):
 def test_all_five_before_admission_and_refusal_of_invalid_sources(self):
  for defect in [None,'image','node','restart','probe','logs','cri']:
   with self.subTest(defect=defect),tempfile.TemporaryDirectory() as tmp:
    class Cluster:
     nodes=dict(app='app',judge='judge')
     def kubectl(self,*args,**kwargs):
      mode=next((v.removeprefix('pod/') for v in args if v.removeprefix('pod/') in MODES),'auth-service');role='judge' if mode=='judge-worker' else 'app'
      if 'get' in args:return json.dumps(dict(metadata=dict(uid=mode),spec=dict(nodeName='wrong' if defect=='node' else role,containers=[dict(image='wrong' if defect=='image' else 'exact')]),status=dict(phase='Running',containerStatuses=[dict(ready=True,restartCount=1 if defect=='restart' else 0,state=dict(running={}))])))
      if 'exec' in args:return json.dumps(dict(status='BLOCKED' if defect=='probe' else 'PASS',mode=mode,health_status=200,metrics_status=200))
      if 'logs' in args:return json.dumps(dict(service=mode,message='wrong' if defect=='logs' else 'Synthetic fixture verdict',event='submission.verdict.persisted',correlation_id='synthetic',attempt_id='attempt',submission_id=1))
     def exec(self,*a,**kw):return json.dumps(dict(containers=[dict(id=m,metadata=dict(name=m),labels={'io.kubernetes.pod.uid':m},image=dict(userSpecifiedImage='wrong' if defect=='cri' else 'exact')) for m in MODES]))
     def wait(self,check,*a):assert check()
    path=Path(tmp)/'sources.json'
    if defect:
     with self.assertRaises(AssertionError):verify_sources(Cluster(),'exact',path)
     self.assertFalse(path.exists())
    else:
     result=verify_sources(Cluster(),'exact',path);self.assertEqual(set(result['modes']),set(MODES))
     self.assertEqual(result['modes']['judge-worker']['node'],'judge')
 def test_archive_identity_is_selected_without_consulting_mutable_tag(self):
  from native_preflight import archive_image
  from test_native_archive import Fixture
  from unittest.mock import patch
  fixture=Fixture();root=fixture.index([fixture.image()])
  with tempfile.TemporaryDirectory() as tmp:
   p=Path(tmp)/'load.tar'
   fixture.write(p,root)
   with patch('subprocess.run',side_effect=AssertionError('Mutable tag lookup forbidden')),patch('subprocess.check_output',side_effect=AssertionError('Mutable tag lookup forbidden')):
    self.assertEqual(archive_image(p),root['digest'])

class SourceHealthBudgets(unittest.TestCase):
 def test_batch_health_fits_fixed_budget_and_late_results_fail(self):
  from native_sources import source_health
  for latency in [1,3]:
   now=[0.];calls=[]
   class Cluster:
    def kubectl(self,*args,timeout):
     calls.append((args,timeout));now[0]+=latency
     if args[:3]==('get','pods','-A'):
      return json.dumps(dict(items=[dict(metadata=dict(name=n,namespace='astracode-judge' if n=='judge-worker' else 'astracode-app',uid=n),spec=dict(nodeName='judge' if n=='judge-worker' else 'app',containers=[dict(image='pinned')]),status=dict(phase='Running',containerStatuses=[dict(ready=True,restartCount=0,containerID='containerd://'+n)])) for n in MODES]))
     return json.dumps(dict(status='PASS',mode=args[-1],health_status=200,metrics_status=200))
   if latency==1:
    result=source_health(Cluster(),clock=lambda:now[0]);self.assertEqual(set(result),set(MODES));self.assertEqual(now[0],6)
    self.assertEqual(len(calls),6);self.assertEqual([timeout for args,timeout in calls],[10,9,8,7,6,5])
   else:
    with self.assertRaisesRegex(AssertionError,'Source health deadline'):source_health(Cluster(),clock=lambda:now[0])
 def test_parent_remaining_deadline_is_never_extended(self):
  from native_sources import source_health
  class Cluster:
   def kubectl(self,*args,**kwargs):raise AssertionError('expired probe launched')
  with self.assertRaisesRegex(AssertionError,'Source health deadline'):source_health(Cluster(),deadline=1,clock=lambda:2)
