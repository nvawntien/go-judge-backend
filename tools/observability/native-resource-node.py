#!/usr/bin/env python3
"""Read-only component cgroup/kubelet/store observations in the owned guest."""
import json,os,re,subprocess,sys,time
from pathlib import Path
sys.path.insert(0,'/src/infra/azure/lifecycle')
import telemetry_storage as storage
from native_http import execute
NAMES=['alloy','victorialogs','prometheus','grafana']
def run(*args,timeout=10):
 remaining=capture_deadline-time.monotonic();assert remaining>0,'Resource capture deadline'
 return subprocess.check_output(args,text=True,stderr=subprocess.PIPE,timeout=min(timeout,10,remaining))
def kube(*args):return json.loads(run('/bin/kubectl',*args))
def metrics(service):
 raw=execute(dict(service=service,path='/metrics',format='text'),deadline=capture_deadline)
 if raw['status']!=200:raise ValueError('required self metrics unavailable')
 return raw['data']
from native_resource import scalar,memory_snapshot,INGESTED_ROWS_METRIC
def keyed(path):return {line.split()[0]:int(line.split()[1]) for line in path.read_text().splitlines()}
def size(path):return int(run('du','-s','-B1',str(path)).split()[0]) if path.exists() else 0
if not Path('/.dockerenv').exists() or os.environ.get('M014_NATIVE_STACK')!='1':raise SystemExit('disposable native node only')
started=time.monotonic();capture_deadline=started+20;pods=kube('-n','astracode-app','get','pods','-o','json')['items'];summary=kube('get','--raw=/api/v1/nodes/app/proxy/stats/summary')
pod_memory={container['name']:pod['memory'] for pod in summary['pods'] if pod['podRef']['namespace']=='astracode-app' for container in pod['containers'] if container['name'] in NAMES}
statistics={container['name']:container for pod in summary['pods'] if pod['podRef']['namespace']=='astracode-app' for container in pod['containers'] if container['name'] in NAMES}
rows=json.loads(run('/bin/crictl','ps','-o','json'))['containers'];components={}
for name in NAMES:
 pod=next(p for p in pods if p['metadata']['labels'].get('app.kubernetes.io/name')==name)
 status=next(c for c in pod['status']['containerStatuses'] if c['name']==name)
 row=next(c for c in rows if c['metadata']['name']==name and c['labels'].get('io.kubernetes.pod.uid')==pod['metadata']['uid'])
 detail=json.loads(run('/bin/crictl','inspect','-o','json',row['id']));pid=detail['info']['pid'];relative=Path('/proc/'+str(pid)+'/cgroup').read_text().split('0::')[1].strip();group=Path('/sys/fs/cgroup'+relative)
 cpu=keyed(group/'cpu.stat');memory=statistics[name]['memory'];files=[]
 for path in Path('/var/log/pods').glob('astracode-app_'+pod['metadata']['name']+'_*'+'/'+name+'/*'):
  if path.is_file():files.append(dict(name=path.name,bytes=path.stat().st_size))
 connections=[]
 if name=='alloy':
  for table in ['tcp','tcp6']:
   for line in Path('/proc/'+str(pid)+'/net/'+table).read_text().splitlines()[1:]:
    fields=line.split();port=int(fields[2].split(':')[-1],16)
    if fields[3]=='01' and port in [443,6443]:connections.append(dict(port=port))
 components[name]=dict(uid=pod['metadata']['uid'],image=row['image']['userSpecifiedImage'],ready=status['ready'] and any(c['type']=='Ready' and c['status']=='True' for c in pod['status']['conditions']),restarts=status['restartCount'],last_state=status.get('lastState',{}),cpu=cpu,**memory_snapshot(memory,pod_memory[name]),memory_current=int((group/'memory.current').read_text()),memory_events=keyed(group/'memory.events'),logs=files,api_connections=len(connections))
prom=metrics('prometheus');vlogs=metrics('victorialogs');alloy=metrics('alloy');mount=storage.verify_mount();filesystem=os.statvfs(storage.MOUNT);parent=os.statvfs(storage.PARENT)
plugin=storage.MOUNT/'grafana/plugins/victoriametrics-logs-datasource';plugin_bytes=sum(p.stat().st_size for p in plugin.rglob('*') if p.is_file())
query=execute(dict(service='prometheus',path='/api/v1/query?query=count(%7B__name__%3D~%22.%2B%22%7D)'),deadline=capture_deadline)
if query['status']!=200:raise ValueError('active series observation unavailable')
series=query['data']['data']['result'];assert len(series)==1,'Missing active series result'
active=float(series[0]['value'][1]);assert active>0
events=kube('-n','astracode-app','get','events','-o','json')['items'];uids={r['uid'] for r in components.values()}
evictions=[e for e in events if e.get('reason')=='Evicted' and e.get('involvedObject',{}).get('uid') in uids]
from native_sources import source_health
class SourceCluster:
 def kubectl(self,*args,timeout):return run('/bin/kubectl',*args,timeout=timeout)
sources=source_health(SourceCluster(),deadline=capture_deadline)
result=dict(sources=sources,utc=time.time(),monotonic=time.monotonic(),components=components,evictions=evictions,active_series=active,head_series=scalar(prom,'prometheus_tsdb_head_series'),samples_appended=scalar(prom,'prometheus_tsdb_head_samples_appended_total'),compactions=scalar(prom,'prometheus_tsdb_compactions_total'),rows_ingested=scalar(vlogs,INGESTED_ROWS_METRIC),storage=dict(image_bytes=storage.IMAGE.stat().st_size,used=storage.SIZE-filesystem.f_bfree*filesystem.f_frsize,parent_free=parent.f_bavail*parent.f_frsize,uuid=mount['uuid'],directories={n:size(storage.MOUNT/n) for n in NAMES},wal=size(storage.MOUNT/'prometheus/wal'),head_chunks=size(storage.MOUNT/'prometheus/chunks_head'),prometheus_blocks=[p.name for p in (storage.MOUNT/'prometheus').iterdir() if re.fullmatch('[0-9A-Z]{26}',p.name)],plugin_bytes=plugin_bytes),api_client_metrics=[line for line in alloy.splitlines() if line.startswith('rest_client_')],k3s_cpu_ticks=sum(int(v) for v in Path('/proc/1/stat').read_text().split()[13:15]),ticks_per_second=os.sysconf('SC_CLK_TCK'),capture_seconds=time.monotonic()-started)
assert time.monotonic()<=capture_deadline,'Resource capture deadline'
print(json.dumps(result))
