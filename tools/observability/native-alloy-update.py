#!/usr/bin/env python3
"""Immutable configuration replacement on an existing verified disposable cluster."""
import argparse
import copy
import hashlib
import json
from pathlib import Path
import sys
import time
from native_cluster import Cluster
from native_readiness import rollout_ready
from configuration import content_digest

p=argparse.ArgumentParser();p.add_argument('--handoff',type=Path,required=True);p.add_argument('--output',type=Path,required=True)
a=p.parse_args();meta=json.loads(a.handoff.read_text());a.output.mkdir(parents=True,exist_ok=True)
c=Cluster.reuse(a.handoff,meta['image'],a.output)
def kube(*args,body=None):return json.loads(c.kubectl('-n','astracode-app',*args,'-o','json',content=json.dumps(body) if body is not None else None))
def capture(name):
 for kind in ['deployment/alloy','replicasets','pods','events']:
  (a.output/(name+'-'+kind.replace('/','-')+'.json')).write_text(json.dumps(kube('get',kind),indent=2)+'\n')
before=kube('get','deployment/alloy');old_uid=before['metadata']['uid']
old_pods=kube('get','pods','-l','app.kubernetes.io/name=alloy')['items']
old=next(v['configMap']['name'] for v in before['spec']['template']['spec']['volumes'] if v['name']=='config')
original=kube('get','configmap/'+old)
content=original['data']['config.alloy']+'\n// Native immutable revision fixture.\n'
name='alloy-config-'+hashlib.sha256(content.encode()).hexdigest()[:10]
config=dict(apiVersion='v1',kind='ConfigMap',metadata=dict(name=name,namespace='astracode-app'),immutable=True,data={'config.alloy':content})
capture('before')
try:
 kube('create','-f','-',body=config)
 # An actual immutable ConfigMap rejects an in-place mutation.
 try:kube('patch','configmap/'+old,'--type=merge','-p',json.dumps(dict(data={'config.alloy':content})))
 except RuntimeError as error:
  if 'immutable' not in str(error):raise
 else:raise AssertionError('Immutable mounted configuration mutation accepted')
 bindings=json.loads((c.work/'expected-monitoring.json').read_text())
 bindings['workloads']['alloy']=content_digest({'config.alloy':hashlib.sha256(content.encode()).hexdigest()})
 bindings['config_digest']=content_digest(bindings['workloads'])
 temp=c.work/'expected-monitoring.next';temp.write_text(json.dumps(bindings));temp.replace(c.work/'expected-monitoring.json')
 for kind,path in [('podtemplate','template'),('deployment','spec.template')]:
  obj=kube('get',kind+'/'+('approved-alloy' if kind=='podtemplate' else 'alloy'))
  spec=obj['template']['spec'] if kind=='podtemplate' else obj['spec']['template']['spec']
  volumes=copy.deepcopy(spec['volumes'])
  next(v for v in volumes if v['name']=='config')['configMap']['name']=name
  patch=dict(template=dict(spec=dict(volumes=volumes)))
  if kind=='deployment':patch=dict(spec=patch)
  kube('patch',kind+'/'+('approved-alloy' if kind=='podtemplate' else 'alloy'),'--type=merge','-p',json.dumps(patch))
 intended=kube('get','deployment/alloy');started=time.monotonic()
 def ready():
  dep=kube('get','deployment/alloy');sets=kube('get','replicasets')['items'];pods=kube('get','pods')['items']
  return rollout_ready(dep,sets,pods,intended)
 c.wait(ready,'intended immutable Alloy configuration revision',timeout=120)
 capture('after')
 pods=kube('get','pods','-l','app.kubernetes.io/name=alloy')['items']
 if len(pods)!=1 or pods[0]['metadata']['uid']==old_pods[0]['metadata']['uid']:raise AssertionError('Replacement Alloy Pod identity missing')
 uid=pods[0]['metadata']['uid']
 # Verify real projected bytes through the production mounted-config reader.
 code="import sys,json;sys.path.insert(0,'/src/infra/azure/lifecycle');from configuration import mounted_config;import subprocess;rows=json.loads(subprocess.check_output(['/bin/crictl','ps','-o','json']))['containers'];row=next(x for x in rows if x['metadata']['name']=='alloy' and x['labels'].get('io.kubernetes.pod.uid')=="+repr(uid)+");detail=json.loads(subprocess.check_output(['/bin/crictl','inspect','-o','json',row['id']]));print(mounted_config('alloy',"+repr(uid)+",detail['status']['mounts']))"
 actual=c.exec('app','python3','-c',code)
 if actual!=bindings['workloads']['alloy']:raise AssertionError('Loaded Alloy configuration hash differs')
 result=dict(status='PASS',generation=intended['metadata']['generation'],old_pod_uid=old_pods[0]['metadata']['uid'],new_pod_uid=uid,new_configmap=name,actual_mounted_digest=actual,seconds=time.monotonic()-started,immutable_tamper_denied=True)
except BaseException as error:
 capture('failure');result=dict(status='BLOCKED',error=type(error).__name__+': '+str(error));raise
finally:
 (a.output/'result.json').write_text(json.dumps(result,indent=2)+'\n')
print(json.dumps(result))
