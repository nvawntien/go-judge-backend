#!/usr/bin/env python3
"""Synthetic root fixture authority; no cloud credentials or real operating grant."""
import base64
from datetime import datetime,timezone,timedelta
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import threading
import time
import uuid
sys.path.insert(0,'/src/infra/azure/lifecycle')
import telemetry_storage as storage
import native_loop
native_loop.install(storage)
from permits import sign,install
from configuration import mounted_config, content_digest
# Rancher image multicall CLI uses direct applets. This is a real CRI
# transport passed into the production permit installer, not a CRI model.
def cri(*args):
 return json.loads(subprocess.check_output(['/bin/crictl',*args],stderr=subprocess.PIPE,timeout=6))

def renew_monitoring(rows):
 # A disappearing CRI container must not prevent independent peer renewal.
 for row in rows:
  name=row.get('metadata',{}).get('name');name='grafana' if name=='grafana-plugin' else name
  if name not in ['alloy','victorialogs','prometheus','grafana']:continue
  if row.get('labels',{}).get('io.kubernetes.pod.namespace')!='astracode-app':continue
  try:
   state=cri('inspect','-o','json',row['id']);pid=state['info']['pid'];status=state['status']
   uid=row['labels']['io.kubernetes.pod.uid']
   if (type(pid) is not int or pid<=0 or status['id']!=row['id']
       or status['state']!='CONTAINER_RUNNING'
       or status['labels'].get('io.kubernetes.pod.uid')!=uid
       or status['labels'].get('io.kubernetes.pod.namespace')!='astracode-app'):
    raise ValueError('Invalid current CRI identity')
   namespace=os.readlink('/proc/'+str(pid)+'/ns/pid')
   expected=json.loads(Path('/fixture/expected-monitoring.json').read_text())
   actual=mounted_config(name,uid,status['mounts'])
   if actual!=expected['workloads'][name] or row['image']['userSpecifiedImage']!=expected['images'][name]:
    raise ValueError('Mounted configuration or image mismatch')
   # Reinspect after reading mounts; never sign a replaced process namespace.
   current=cri('inspect','-o','json',row['id'])
   if (current['status']['id']!=row['id'] or current['status']['state']!='CONTAINER_RUNNING'
       or current['info']['pid']!=pid or os.readlink('/proc/'+str(pid)+'/ns/pid')!=namespace):
    raise ValueError('Container changed during inspection')
   with storage.locked():attest=storage.attest()
   storage.current_attestation()
   binding=dict(environment='s3',workload=name,pod_uid=uid,session='synthetic-session',operation='synthetic-operation',image=row['image']['userSpecifiedImage'].partition('@')[2],config=expected['config_digest'],app_epoch='synthetic-app-epoch',judge_epoch='synthetic-judge-epoch',pid_namespace=namespace)
   grant=sign(binding,datetime.fromtimestamp(attest['expires'],timezone.utc)-timedelta(milliseconds=1),Path('/run/astracode/fixture.key'))
   install('app','s3',grant,Path('/run/astracode/fixture.pub'),inspect=cri,expected_workload=name)
   print(json.dumps(dict(kind='permit-renewed',utc=time.time(),workload=name,container=row['id'],pod_uid=uid,pid=pid,pid_namespace=namespace,attestation_expires=attest['expires'])),flush=True)
  except Exception as error:
   print(json.dumps(dict(kind='permit-renewal-failed',utc=time.time(),workload=name,container=row.get('id'),error_type=type(error).__name__)),flush=True)

def permit_worker(name,stop):
 # A fixed worker per component prevents a slow/stale CRI inspection from
 # spending another component's short attestation-bound permit lifetime.
 while not stop.is_set():
  try:
   if not Path('/run/astracode/native-telemetry.closed').exists():
    rows=cri('ps','-o','json')['containers']
    selected=[r for r in rows if ('grafana' if r.get('metadata',{}).get('name')=='grafana-plugin' else r.get('metadata',{}).get('name'))==name]
    renew_monitoring(selected)
  except Exception as error:
   print(json.dumps(dict(kind='permit-worker-failed',utc=time.time(),workload=name,error_type=type(error).__name__)),flush=True)
  stop.wait(.5)

if not Path('/.dockerenv').exists() or os.environ.get('M014_NATIVE_STACK')!='1':raise SystemExit('disposable native fixture only')
def run(*args):
 native_loop.prepare(args)
 return subprocess.check_output(args,text=True,stderr=subprocess.PIPE).strip()
if sys.argv[1]=='setup':
 for name in ['data','telemetry']:Path('/srv/astracode/'+name).mkdir(parents=True,exist_ok=True,mode=0o700)
 Path('/run/astracode').mkdir(exist_ok=True)
 Path('/usr/local/libexec/astra').mkdir(parents=True,exist_ok=True)
 shutil.copyfile('/src/infra/azure/cloud-init/app-disk.py','/usr/local/libexec/astra/app-disk');Path('/usr/local/libexec/astra/app-disk').chmod(0o755)
 shutil.copyfile('/fixture/launch-guard','/usr/local/libexec/astra/launch-guard');Path('/usr/local/libexec/astra/launch-guard').chmod(0o755)
 Path('/usr/local/bin/k3s').symlink_to('/bin/k3s')
 parent=Path('/fixture/parent.ext4')
 with parent.open('xb') as file:file.truncate(16*1024**3)
 parent_uuid=str(uuid.uuid4())
 run('mkfs.ext4','-q','-F','-m','0','-U',parent_uuid,str(parent))
 run('mount','-t','ext4','-o','loop,nodev,nosuid',str(parent),str(storage.PARENT))
 device=storage.mounted(storage.PARENT)['source']
 for path in ['/dev/disk/azure/data/by-lun/0','/dev/disk/azure/scsi1/lun0','/dev/disk/by-uuid/'+parent_uuid]:
  p=Path(path);p.parent.mkdir(parents=True,exist_ok=True);p.symlink_to(device)
 Path('/etc/astracode/app-data-uuid').write_text(parent_uuid+'\n')
 storage.initialize(storage.SIZE);storage.ensure_mounted()
 Path('/run/astracode/epoch').write_text('synthetic-app-epoch\n')
 for name in ['alloy','victorialogs','prometheus','grafana']:
  Path('/run/astracode/permits/'+name).mkdir(parents=True,mode=0o755)
 run('openssl','genpkey','-algorithm','Ed25519','-out','/run/astracode/fixture.key')
 run('openssl','pkey','-in','/run/astracode/fixture.key','-pubout','-out','/run/astracode/fixture.pub')
 print('native storage and synthetic permit fixture ready',flush=True)
elif sys.argv[1]=='permits':
 stop=threading.Event()
 for name in ['alloy','victorialogs','prometheus','grafana']:
  threading.Thread(target=permit_worker,args=(name,stop),name='permit-'+name,daemon=True).start()
 try:
  while True:time.sleep(3600)
 finally:stop.set()
