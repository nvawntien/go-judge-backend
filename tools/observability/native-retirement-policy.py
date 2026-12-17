#!/usr/bin/env python3
"""Native admission regressions for unchanged old ReplicaSet retirement only."""
import argparse,copy,json,time
from pathlib import Path
from native_cluster import Cluster
from native_readiness import rollout_ready
p=argparse.ArgumentParser();p.add_argument('--handoff',type=Path,required=True);p.add_argument('--output',type=Path,required=True);a=p.parse_args()
a.output.mkdir(parents=True,exist_ok=True);meta=json.loads(a.handoff.read_text());c=Cluster.reuse(a.handoff,meta['image'],a.output)
def kube(*args):return json.loads(c.kubectl('-n','astracode-app',*args,'-o','json'))
intended=kube('get','deployment/alloy')
sets=kube('get','replicasets')['items']
old=next(row for row in sets if row['metadata'].get('ownerReferences',[{}])[0].get('uid')==intended['metadata']['uid'] and row['spec']['template']['spec']['volumes']!=intended['spec']['template']['spec']['volumes'])
# Old name is recorded by the prior failed revision, not a template exception.
result=dict(checks={},started=time.time())
def patch(value,deny):
 try:
  c.kubectl('-n','astracode-app','patch','replicaset/'+old['metadata']['name'],'--dry-run=server','--type=merge','-p',json.dumps(value))
 except RuntimeError as error:
  if not deny or not any(marker in str(error) for marker in ['ValidatingAdmissionPolicy','is invalid']):raise
 else:
  if deny:raise AssertionError('Unsafe old ReplicaSet mutation accepted')
try:
 patch(dict(spec=dict(replicas=0)),False);result['checks']['unchanged_old_replicaset_zero_scale_allowed']='PASS'
 for name,value in [
  ('scale-up',dict(spec=dict(replicas=max(1,old['spec']['replicas']+1)))),
  ('image',dict(spec=dict(replicas=0,template=dict(spec=dict(containers=[dict(name='alloy',image='unapproved.invalid/fixture:latest')]))))),
  ('volume',dict(spec=dict(replicas=0,template=dict(spec=dict(volumes=[dict(name='config',configMap=dict(name='unapproved-config')),*[v for v in old['spec']['template']['spec']['volumes'] if v['name']!='config']]))))),
  ('ownership',dict(metadata=dict(ownerReferences=[]),spec=dict(replicas=0))),
  ('labels',dict(metadata=dict(labels={'astracode.io/template':'grafana'}),spec=dict(replicas=0))),
  ('selector',dict(spec=dict(replicas=0,selector=dict(matchLabels=dict(other='fixture')))))]:
  patch(value,True);result['checks'][name+'_denied']='PASS'
 def ready():return rollout_ready(kube('get','deployment/alloy'),kube('get','replicasets')['items'],kube('get','pods')['items'],intended)
 start=time.monotonic();c.wait(ready,'corrected protected Alloy immutable revision',timeout=120)
 result['checks']['intended_new_revision_ready']='PASS'
 result['seconds']=time.monotonic()-start
 result['deployment']=kube('get','deployment/alloy')
 result['pods']=kube('get','pods','-l','app.kubernetes.io/name=alloy')['items']
 result['replicasets']=kube('get','replicasets','-l','app.kubernetes.io/name=alloy')['items']
 result['status']='PASS'
except BaseException as error:
 result['status']='BLOCKED';result['error']=str(error);raise
finally:(a.output/'result.json').write_text(json.dumps(result,indent=2)+'\n')
print(json.dumps(dict(status=result['status'],checks=result['checks'],seconds=result.get('seconds'))))
