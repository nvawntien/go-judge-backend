"""Real fixture renewal function with transient CRI and mount fault inputs."""
import ast,contextlib,copy,json,threading,unittest
from pathlib import Path
from datetime import datetime,timezone,timedelta
from types import SimpleNamespace
from unittest.mock import Mock

class Renewal(unittest.TestCase):
 def run_case(self,fault):
  tree=ast.parse(Path(__file__).with_name('native-stack-node.py').read_text());node=next(n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name=='renew_monitoring')
  rows=[dict(id=n,metadata=dict(name=n),labels={'io.kubernetes.pod.namespace':'astracode-app','io.kubernetes.pod.uid':n},image=dict(userSpecifiedImage='repo@sha256:'+n)) for n in ['alloy','prometheus']]
  expected=dict(images={n['id']:n['image']['userSpecifiedImage'] for n in rows},workloads={n['id']:'mounted' for n in rows},config_digest='config')
  calls=[];signed=[];issued=[];links=[]
  def inspect(*args):
   n=args[-1];calls.append(n);count=calls.count(n)
   pid=0 if fault=='zero' and n=='alloy' else 100 if n=='alloy' else 200
   state=dict(status=dict(id=n,state='CONTAINER_RUNNING',labels=rows[0 if n=='alloy' else 1]['labels'],mounts=[]),info=dict(pid=pid))
   if fault=='stale' and n=='alloy':state['status']['id']='other'
   if fault=='replacement' and n=='alloy' and count==2:state['info']['pid']=101
   return state
  def link(p):
   links.append(p)
   if fault=='namespace-change' and p=='/proc/100/ns/pid' and links.count(p)>1:return 'pid:[other]'
   if fault=='disappeared' and p=='/proc/100/ns/pid':raise FileNotFoundError(p)
   return 'pid:[1000]' if '100/' in p else 'pid:[2000]'
  def attest():
   if fault=='mount':raise ValueError('unverified mount')
   return dict(expires=1005.)
  def current():
   if fault=='expired':raise ValueError('expired attestation')
  def sign(binding,expiry,key):signed.append((binding,expiry.timestamp()));return dict(binding=binding)
  ns=dict(cri=inspect,os=SimpleNamespace(readlink=link),Path=lambda p:SimpleNamespace(read_text=lambda:json.dumps(expected)),json=json,storage=SimpleNamespace(locked=contextlib.nullcontext,attest=attest,current_attestation=current),mounted_config=lambda *a:'mounted',sign=sign,install=lambda *a,**k:issued.append(k['expected_workload']),datetime=datetime,timezone=timezone,timedelta=timedelta,time=SimpleNamespace(time=lambda:1000.),print=lambda *a,**k:None)
  exec(compile(ast.Module(body=[node],type_ignores=[]),'<actual-renewal>','exec'),ns);ns['renew_monitoring'](rows)
  return calls,signed,issued
 def test_zero_disappeared_stale_or_replaced_container_never_starves_peer(self):
  for fault in ['zero','disappeared','stale','replacement','namespace-change']:
   with self.subTest(fault=fault):
    calls,signed,issued=self.run_case(fault);self.assertEqual(issued,['prometheus']);self.assertEqual(len(signed),1);self.assertEqual(signed[0][0]['pid_namespace'],'pid:[2000]');self.assertLess(signed[0][1],1005.)
 def test_missing_or_expired_mount_cannot_issue_any_permit(self):
  for fault in ['mount','expired']:
   with self.subTest(fault=fault):self.assertEqual(self.run_case(fault)[1:],([],[]))
 def test_each_valid_container_gets_independently_bounded_permit(self):
  calls,signed,issued=self.run_case(None);self.assertEqual(issued,['alloy','prometheus']);self.assertEqual(calls,['alloy','alloy','prometheus','prometheus']);self.assertTrue(all(expiry==1004.999 for _,expiry in signed))

 def test_blocked_component_worker_cannot_delay_other_component(self):
  tree=ast.parse(Path(__file__).with_name('native-stack-node.py').read_text())
  node=next(n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name=='permit_worker')
  slow_entered=threading.Event();release=threading.Event();other_renewed=threading.Event();stop=threading.Event();seen=[]
  rows=[dict(metadata=dict(name=n)) for n in ['alloy','victorialogs','prometheus','grafana-plugin']]
  def renew(selected):
   name=selected[0]['metadata']['name'];seen.append(name)
   if name=='alloy':slow_entered.set();release.wait(timeout=2)
   if name=='prometheus':other_renewed.set()
  ns=dict(Path=lambda _:SimpleNamespace(exists=lambda:False),cri=lambda *a:dict(containers=rows),renew_monitoring=renew,print=lambda *a,**k:None,json=json,time=SimpleNamespace(time=lambda:1000.))
  exec(compile(ast.Module(body=[node],type_ignores=[]),'<actual-worker>','exec'),ns)
  workers=[threading.Thread(target=ns['permit_worker'],args=(name,stop)) for name in ['alloy','prometheus']]
  try:
   workers[0].start();self.assertTrue(slow_entered.wait(1));workers[1].start()
   self.assertTrue(other_renewed.wait(1),'blocked Alloy must not hold Prometheus renewal')
   self.assertIn('prometheus',seen)
  finally:
   stop.set();release.set()
   for worker in workers:worker.join(timeout=2)
   self.assertTrue(all(not worker.is_alive() for worker in workers))

 def test_worker_selects_only_matching_component_and_respects_closed_marker(self):
  tree=ast.parse(Path(__file__).with_name('native-stack-node.py').read_text())
  node=next(n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name=='permit_worker')
  rows=[dict(metadata=dict(name=n)) for n in ['alloy','grafana-plugin','grafana','prometheus']];seen=[]
  class Stop:
   done=False
   def is_set(self):return self.done
   def wait(self,_):self.done=True
  for closed in [False,True]:
   seen.clear();ns=dict(Path=lambda _:SimpleNamespace(exists=lambda:closed),cri=lambda *a:dict(containers=rows),renew_monitoring=lambda r:seen.extend(x['metadata']['name'] for x in r),print=lambda *a,**k:None,json=json,time=SimpleNamespace(time=lambda:1000.))
   exec(compile(ast.Module(body=[node],type_ignores=[]),'<actual-worker>','exec'),ns);ns['permit_worker']('grafana',Stop())
   self.assertEqual(seen,[] if closed else ['grafana-plugin','grafana'])
