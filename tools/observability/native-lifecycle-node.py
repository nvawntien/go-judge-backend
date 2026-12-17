#!/usr/bin/env python3
"""Production retirement/v1 transition and retained filesystem on native K3s."""
import hashlib,json,os,subprocess,sys,time
from pathlib import Path
sys.path.insert(0,'/src/infra/azure/lifecycle')
import local_rpc,telemetry_storage as storage,telemetry_runtime as runtime
import native_loop
native_loop.install(storage)
from telemetry_retire import detach,quiet
from kube_rollout import Cluster
from configuration import MONITORING
from permits import revoke
if not Path('/.dockerenv').exists() or os.environ.get('M014_NATIVE_STACK')!='1':raise SystemExit('disposable native fixture only')
def call(method,params=None):return local_rpc.call('/run/astracode/native-operator-control.sock',method,params or {},timeout=15)
class NativeCluster(Cluster):
 def call(self,*args,patch=None,body=None):
  command=['/bin/kubectl','--request-timeout=5s','-n','astracode-app',*args]
  content=patch if patch is not None else body
  if patch is not None:command+=['--type=merge','--patch-file=/dev/stdin']
  value=subprocess.run([*command,'-o','json'],input=json.dumps(content) if content is not None else None,text=True,capture_output=True,timeout=8,check=True)
  return json.loads(value.stdout) if value.stdout.strip() else None
cluster=NativeCluster('app',None)
def cri(*args):return json.loads(subprocess.check_output(['/bin/crictl',*args],stderr=subprocess.PIPE,timeout=6))
closed=Path('/run/astracode/native-telemetry.closed')
class Authority:
 def retire_monitoring(self,request):
  closed.touch();call('retire')
  for name in MONITORING:revoke(Path('/run/astracode'),name)
 def close_monitoring(self,request):cluster.close_monitoring_templates()
if sys.argv[1]=='retire':
 identity=storage.verify_mount();sentinel=storage.MOUNT/'alloy/retained-native-sentinel';sentinel.write_text('synthetic retained data')
 request={};result=runtime.activate(request,dict(release_format='application/vnd.astracode.release.v1+json'),cluster,Authority(),lambda:None)
 assert result=='retired',result
 assert call('status')['monitoring']=='retired'
 operation=json.loads(Path('/fixture/operator/public-session.json').read_text())['operation']
 # Use the actual current ticket after earlier negative-session operations.
 state=json.loads(Path('/srv/astracode/data/native-operator/deployment.json').read_text());operation=state['operation']['request']['id']
 def close(operation):
  assert operation==state['operation']['request']['id'];Authority().retire_monitoring({})
 outcome=detach(operation,cluster,close,is_quiet=lambda c:quiet(c,cri),timeout=60)
 assert storage.mounted(storage.MOUNT) is None and not list(storage.MOUNT.iterdir())
 (storage.PARENT/'native-core-write-without-telemetry').write_text('core parent independent')
 assert outcome['uuid']==identity['uuid']
 # Existing bytes are reused. Never format retained state to obtain readiness.
 storage.initialize(storage.SIZE);storage.ensure_mounted();assert sentinel.read_text()=='synthetic retained data';assert storage.image_identity()['uuid']==identity['uuid']
 print(json.dumps(dict(status='PASS',v1_transition=result,retirement=outcome,retained_sentinel=True,parent_write_without_mount=True,scope='actual monitoring lifecycle; synthetic prior core state; no database/Kafka drain claim')))
elif sys.argv[1]=='resume':
 # New explicit offline core precondition; the retired operation stays retired.
 call('fixture_operation');closed.unlink()
 for name in MONITORING:
  cluster.call('patch','podtemplate/approved-'+name,patch=dict(metadata=dict(annotations={'astracode.io/activation':'authorized'})))
  cluster.scale(name,1)
 print(json.dumps(dict(status='PASS',resumed=True)))
else:raise ValueError('unknown native lifecycle phase')
