#!/usr/bin/env python3
"""Actual API authorization/admission and Pod network denial on existing nodes."""
import argparse,copy,json
from pathlib import Path
from native_cluster import Cluster
p=argparse.ArgumentParser();p.add_argument('--handoff',type=Path,required=True);p.add_argument('--output',type=Path,required=True);a=p.parse_args();a.output.mkdir(parents=True,exist_ok=True)
meta=json.loads(a.handoff.read_text());c=Cluster.reuse(a.handoff,meta['image'],a.output)
results={}
def invoke(*args,denied=False):
 try:value=c.kubectl(*args)
 except RuntimeError as error:
  if not denied or not any(x in str(error) for x in ['Forbidden','forbidden','ValidatingAdmissionPolicy']):raise
  return str(error)
 if denied:raise AssertionError('Unauthorized native API operation accepted: '+str(args[:3]))
 return value
identity='--as=system:serviceaccount:astracode-app:alloy'
for namespace in ['astracode-app','astracode-judge']:
 invoke(identity,'-n',namespace,'get','pods')
 pod='submission-service' if namespace=='astracode-app' else 'judge-worker'
 invoke(identity,'-n',namespace,'logs',pod,'--tail=1')
 results['read_required_'+namespace]='PASS'
for name,args in [('secrets',('-n','astracode-app','get','secrets')),('nodes',('get','nodes')),('outside_namespace',('-n','kube-system','get','pods')),('exec',('get','--raw=/api/v1/namespaces/astracode-app/pods/submission-service/exec?command=true&stdout=true')),('node_proxy',('get','--raw=/api/v1/nodes/app/proxy/healthz'))]:
 invoke(identity,*args,denied=True);results['collector_'+name+'_denied']='PASS'
for name in ['alloy','victorialogs','prometheus','grafana']:
 obj=json.loads(c.kubectl('-n','astracode-app','get','deployment/'+name,'-o','json'))
 variants={
 'image':dict(spec=dict(template=dict(spec=dict(containers=[dict(name=name,image='unapproved.invalid/fixture:latest')])))),
 'privilege':dict(spec=dict(template=dict(spec=dict(hostPID=True)))),
 'replicas':dict(spec=dict(replicas=2)),
 'storage':dict(spec=dict(template=dict(spec=dict(volumes=[dict(name='config',hostPath=dict(path='/etc'))]))))}
 if name=='grafana':variants['plugin']=dict(spec=dict(template=dict(spec=dict(initContainers=[dict(name='grafana-plugin',image='unapproved.invalid/plugin:latest')]))))
 volumes=copy.deepcopy(obj['spec']['template']['spec']['volumes'])
 next(v for v in volumes if v['name']=='data')['persistentVolumeClaim']['claimName']='unapproved-claim'
 variants['storage']=dict(spec=dict(template=dict(spec=dict(volumes=volumes))))
 for case,patch in variants.items():
  invoke('-n','astracode-app','patch','deployment/'+name,'--dry-run=server','--type=merge','-p',json.dumps(patch),denied=True)
  results[name+'_'+case+'_denied']='PASS'
# Existing synthetic application Pods are outside the monitoring trust group.
# Probe from both nodes with the pinned Go helper; no injected probe agent or
# extra privileged container is admitted into a monitoring Pod.
ips={item['metadata']['name']:item['spec']['clusterIP'] for item in json.loads(c.kubectl('-n','astracode-app','get','services','-o','json'))['items']}
for namespace,pod in [('astracode-app','auth-service'),('astracode-judge','judge-worker')]:
 for name,port in [('grafana',3000),('victorialogs',9428),('prometheus',9090),('alloy',12345)]:
  try:c.kubectl('-n',namespace,'exec',pod,'--','/fixture','probe','http://'+ips[name]+':'+str(port)+'/')
  except RuntimeError as error:
   if 'denied or unreachable' not in str(error):
    # Docker adapter reports stderr only; the bounded helper's stdout is not
    # a permission bypass. Confirm its explicit process exit via raw invocation.
    import subprocess
    value=subprocess.run(['docker','--context','default','exec',c.nodes['app'],'/bin/kubectl','-n',namespace,'exec',pod,'--','/fixture','probe','http://'+ips[name]+':'+str(port)+'/'],capture_output=True,text=True,timeout=12)
    if value.returncode!=1 or 'denied or unreachable' not in value.stdout:raise
  else:raise AssertionError('Unrelated Pod reached private monitoring endpoint')
  results[pod+'_'+name+'_network_denied']='PASS'
(a.output/'result.json').write_text(json.dumps(dict(status='PASS',scope='native API/admission and actual Pod network enforcement; no browser acceptance',checks=results),indent=2)+'\n')
print(json.dumps(results))
