#!/usr/bin/env python3
"""Actual local K3s stack and synthetic load. Not live S2 or business-flow proof."""
import argparse,base64,hashlib,json,os,secrets,shutil,signal,subprocess,sys,time
from pathlib import Path
from urllib.parse import urlencode
import yaml
from native_cluster import Cluster
from native_readiness import rollout_ready
from native_archive import TAG
def terminate(*args):raise KeyboardInterrupt('Owned native fixture terminated')
signal.signal(signal.SIGTERM,terminate)
ROOT=Path(__file__).resolve().parents[2]
NAMES=['alloy','victorialogs','prometheus','grafana']
p=argparse.ArgumentParser();p.add_argument('--node-image',required=True);p.add_argument('--tools',type=Path,required=True);p.add_argument('--grafana-oci',type=Path,required=True);p.add_argument('--kustomize',required=True);p.add_argument('--output',type=Path,required=True);p.add_argument('--duration',type=int,default=1800);p.add_argument('--reuse',type=Path);p.add_argument('--prerequisites',type=Path,required=True);p.add_argument('--workload-reference',default=TAG)
p.add_argument('--baseline-only',action='store_true')
a=p.parse_args();a.output.mkdir(parents=True,exist_ok=True)
from native_preflight import archive_image
fixture_digest=archive_image(a.tools/'load-fixture.tar',expected_tag=a.workload_reference)
fixture_image=a.workload_reference.rsplit(':',1)[0]+'@'+fixture_digest
objects=list(yaml.safe_load_all(subprocess.check_output([a.kustomize,'build','infra/kubernetes/overlays/testing'],cwd=ROOT,text=True)))
lock=json.loads((ROOT/'tools/observability/components.lock.json').read_text())
password=secrets.token_hex(24)
def docs(kind):return [o for o in objects if o['kind']==kind]
def describe(c):
 for item in ['pods','events']:
  (a.output/(item+'.json')).write_text(c.kubectl('get',item,'-A','-o','json')+'\n')
with (Cluster.reuse(a.reuse,a.node_image,a.output) if a.reuse else Cluster(a.node_image,a.output,rotation=('5Mi',2),judge=True)) as c:
 def apply(group):return c.kubectl('apply','-f','-',content=yaml.safe_dump_all(group))
 def python(code):return c.exec('app','python3','-c',code,timeout=60)
 for name in ['launch-guard','load-fixture.tar','traefik.oci.tar','monitoring.oci.tar']:shutil.copyfile(a.tools/name,c.work/name)
 shutil.copyfile(a.grafana_oci,c.work/'grafana.oci.tar')
 # Seal the exact public rendered bytes independently of runtime Pod labels.
 from configuration import MONITORING_FILES,content_digest
 expected=dict(images={},workloads={})
 for name in NAMES:
  deployment=next(o for o in docs('Deployment') if o['metadata']['name']==name)
  spec=deployment['spec']['template']['spec']
  expected['images'][name]=spec['containers'][0]['image']
  selected=next(v['configMap']['name'] for v in spec['volumes'] if v['name']=='config')
  config=next(o['data'] for o in docs('ConfigMap') if o['metadata']['name']==selected)
  expected['workloads'][name]=content_digest({key:hashlib.sha256(config[key].encode()).hexdigest() for key in MONITORING_FILES[name][1]})
 expected['config_digest']=content_digest(expected['workloads'])
 (c.work/'expected-monitoring.json').write_text(json.dumps(expected))
 print(c.exec('app','env','M014_NATIVE_STACK=1','python3','/src/tools/observability/native-stack-node.py','setup',timeout=120),flush=True)
 permit=subprocess.Popen(['docker','exec','-e','M014_NATIVE_STACK=1',c.nodes['app'],'python3','/src/tools/observability/native-stack-node.py','permits'],stdout=(a.output/'fixture-permits.txt').open('w'),stderr=subprocess.STDOUT)
 logs=None
 try:
  # Separate observer process: log collection must never delay permit renewal.
  logs=subprocess.Popen(['docker','exec','-e','M014_NATIVE_STACK=1',c.nodes['app'],'python3','-B','/src/tools/observability/native_runtime_logs.py','/fixture/native-runtime-logs'],stdout=(a.output/'runtime-logs-observer.txt').open('w'),stderr=subprocess.STDOUT)
  c.exec('app','/bin/ctr','-n','k8s.io','images','import','--digests','--platform','linux/amd64','/fixture/monitoring.oci.tar',timeout=180)
  cached=c.exec('app','/bin/ctr','-n','k8s.io','images','ls').splitlines()
  for name in NAMES[:3]:
   image='docker.io/'+lock['components'][name]['image']
   if not any(row.startswith(image+' ') for row in cached):
    old=next(row.split()[0] for row in cached if len(row.split())>2 and row.split()[2]==image.partition('@')[2])
    c.exec('app','/bin/ctr','-n','k8s.io','images','tag',old,image)
    # OCI imports can retain a bare generated name in CRI's image cache.
    # Supply its canonical alias before Pods are admitted, as for Traefik.
    if '/' not in old.partition('@')[0]:
     c.exec('app','/bin/ctr','-n','k8s.io','images','tag',old,'docker.io/library/'+old)
  print(c.exec('app','/bin/ctr','-n','k8s.io','images','import','--digests','/fixture/grafana.oci.tar',timeout=180),flush=True)
  for role in ['app','judge']:c.exec(role,'/bin/ctr','-n','k8s.io','images','import','--digests','/fixture/load-fixture.tar',timeout=60)
  # Exact local derived manifest already frozen by the local OCI build.
  grafana=next(o for o in docs('Deployment') if o['metadata']['name']=='grafana')['spec']['template']['spec']['containers'][0]['image']
  c.exec('app','/bin/ctr','-n','k8s.io','images','tag','offline.invalid/astracode/grafana:fixture',grafana)
  rows=c.exec('app','/bin/ctr','-n','k8s.io','images','ls').splitlines()
  assert any(row.startswith(a.workload_reference+' ') and row.split()[2]==fixture_digest for row in rows),'Imported source differs from sealed archive'
  for role in ['app','judge']:
   imported=c.exec(role,'/bin/ctr','-n','k8s.io','images','ls').splitlines()
   assert any(row.startswith(a.workload_reference+' ') and row.split()[2]==fixture_digest for row in imported),'Wrong node source archive identity'
   c.exec(role,'/bin/ctr','-n','k8s.io','images','tag',a.workload_reference,fixture_image)
  apply(docs('Namespace'))
  for service in ['auth-service','problem-service','submission-service','judge-worker','envoy']:
   ns='astracode-judge' if service=='judge-worker' else 'astracode-app';role='judge' if service=='judge-worker' else 'app'
   pod=dict(apiVersion='v1',kind='Pod',metadata=dict(name=service,namespace=ns,labels={'app.kubernetes.io/name':service}),spec=dict(nodeSelector={'astracode.io/node-role':role},automountServiceAccountToken=False,containers=[dict(name=service,image=fixture_image,imagePullPolicy='Never',args=[service],resources=dict(requests=dict(cpu='10m',memory='32Mi'),limits=dict(cpu='100m',memory='128Mi')))]))
   apply([pod])
   apply([dict(apiVersion='v1',kind='Service',metadata=dict(name=service,namespace=ns),spec=dict(selector={'app.kubernetes.io/name':service},ports=[dict(name='metrics',port=9400,targetPort=9400),*([dict(name='http',port=8080,targetPort=8080)] if service=='envoy' else [])]))])
  from native_sources import verify_sources
  verify_sources(c,fixture_image,a.output/'source-startup.json')
  # The synthetic source Pods are created before production namespace admission;
  # they are explicitly not represented as accepted application templates.
  for kind in ['ServiceAccount','ConfigMap','StorageClass','PersistentVolume','PersistentVolumeClaim','Role','RoleBinding','NetworkPolicy','PodTemplate','ValidatingAdmissionPolicy','ValidatingAdmissionPolicyBinding']:
   apply(docs(kind))
  # Exercise the same derived endpoint policy and firewall used by bootstrap,
  # only inside these disposable private network namespaces.
  addresses={role:json.loads(c.docker('inspect',node))[0]['NetworkSettings']['Networks'][c.prefix]['IPAddress'] for role,node in c.nodes.items()}
  for role in ['app','judge']:
   script="from pathlib import Path;Path('/etc/astracode/bootstrap-network').write_text("+repr(role+' '+addresses['app']+' '+addresses['judge']+' 10.43.0.1\n')+")"
   c.exec(role,'python3','-c',script)
   if role=='app':
    for user in ['astra-activation','astra-secret-loader']:c.exec(role,'useradd','--system',user)
   c.exec(role,'bash','/src/infra/azure/cloud-init/host-firewall.sh')
  apply([dict(apiVersion='networking.k8s.io/v1',kind='NetworkPolicy',metadata=dict(name='alloy-api-endpoint',namespace='astracode-app'),spec=dict(podSelector=dict(matchLabels={'app.kubernetes.io/name':'alloy'}),policyTypes=['Egress'],egress=[dict(to=[dict(ipBlock=dict(cidr=addresses['app']+'/32'))],ports=[dict(protocol='TCP',port=6443)])]))])
  c.kubectl('-n','astracode-app','create','secret','generic','grafana-runtime','--from-literal=GF_SECURITY_ADMIN_USER=fixture-admin','--from-literal=GF_SECURITY_ADMIN_PASSWORD='+password)
  apply([o for o in docs('Service') if o['metadata']['name'] in NAMES])
  # Native closed admission positive/negative checks precede opening templates.
  time.sleep(3)
  intended={}
  for name in NAMES:
   deployment=next(o for o in docs('Deployment') if o['metadata']['name']==name)
   c.kubectl('create','--dry-run=server','-f','-',content=yaml.safe_dump(deployment))
   c.kubectl('-n','astracode-app','annotate','podtemplate/approved-'+name,'astracode.io/activation=authorized','--overwrite')
   deployment['spec']['replicas']=1
   apply([deployment])
   intended[name]=json.loads(c.kubectl('-n','astracode-app','get','deployment/'+name,'-o','json'))
  def ready():
   data=json.loads(c.kubectl('-n','astracode-app','get','deployments','-o','json'))
   replicasets=json.loads(c.kubectl('-n','astracode-app','get','replicasets','-o','json'))['items']
   pods=json.loads(c.kubectl('-n','astracode-app','get','pods','-o','json'))['items']
   return (len(data['items'])==4 and all(rollout_ready(o,replicasets,pods,intended[o['metadata']['name']]) for o in data['items']))
  try:c.wait(ready,'four native monitoring deployments',timeout=180)
  except Exception:
   describe(c)
   for name in NAMES:
    try:(a.output/(name+'-failure.txt')).write_text(c.kubectl('-n','astracode-app','logs','deployment/'+name,'--all-containers','--tail=80'))
    except Exception:pass
   raise
  print('NATIVE_STACK_READY',flush=True)
  Path(a.output/'active-fixture.json').write_text(json.dumps(dict(nodes=c.nodes,work=str(c.work),fixture_image=fixture_image)))
  identities={role:json.loads(c.docker('inspect',name))[0] for role,name in c.nodes.items()}
  handoff=a.output/'healthy-cluster.json'
  handoff.write_text(json.dumps(dict(image=c.image,prefix=c.prefix,nodes=c.nodes,work=str(c.work),ids={r:v['Id'] for r,v in identities.items()},host_pids={r:v['State']['Pid'] for r,v in identities.items()})))
  handoff.chmod(0o600)
  # Resource acceptance is last. The implementation owner supplies actual
  # prerequisite evidence after runtime/security/browser verification. Until
  # then keep the same healthy stack and permit process for those checks.
  if a.baseline_only:
   done=a.output/'baseline-finished.json';deadline=time.monotonic()+1800
   while not done.exists():
    if (a.output/'abort-validation').exists():raise RuntimeError('Baseline verification failed')
    if time.monotonic()>=deadline:raise RuntimeError('Baseline verification deadline')
    time.sleep(.5)
   from native_evidence import identity
   result=json.loads(done.read_text())
   assert result['status']=='PASS' and result['fixture']==identity(json.loads(handoff.read_text())),'Current fixture baseline result required'
   describe(c)
  else:
   deadline=time.monotonic()+7200
   while not a.prerequisites.exists():
    if (a.output/'abort-validation').exists():raise RuntimeError('Native prerequisites failed; resource measurement not started')
    if time.monotonic()>=deadline:raise RuntimeError('Native prerequisite evidence unavailable; no resource acceptance')
    time.sleep(.5)
   if (a.output/'abort-validation').exists():raise RuntimeError('Native acceptance aborted before resource gate')
   from native_evidence import identity,validate_prerequisites
   validate_prerequisites(a.prerequisites,identity(json.loads(handoff.read_text())))
   if a.duration<1800:raise ValueError('Full 30-minute resource acceptance required')
   from native_resource import measure
   measure(c,a.output,a.duration)
   describe(c)
   from native_diagnostics import capture
   capture(c,a.output)
 except BaseException:
  from native_diagnostics import capture
  capture(c,a.output)
  raise
 finally:
  # Preserve private, bounded original CRI snapshots before Cluster removes
  # the disposable node and its /fixture mount. They require secret review
  # before any publication, just like other raw failure diagnostics.
  observation=dict(status='UNAVAILABLE')
  try:
   (c.work/'native-runtime-logs.stop').touch()
   if logs is not None:
    try:observation['observer_exit']=logs.wait(timeout=8)
    except subprocess.TimeoutExpired:
     logs.terminate();observation['observer_exit']=logs.wait(timeout=5)
     observation['timeout']=True
   source=c.work/'native-runtime-logs'
   if source.is_dir():
    shutil.copytree(source,a.output/'runtime-logs')
    observation['observer_exit']=logs.returncode if logs is not None else None
    observation['status']='PRESERVED_PRIVATE' if observation['observer_exit']==0 and (source/'index.json').exists() else 'INCOMPLETE'
  except Exception as error:observation['error_type']=type(error).__name__
  (a.output/'runtime-logs-preservation.json').write_text(json.dumps(observation,indent=2)+'\n')
  permit.terminate()
  try:permit.wait(timeout=5)
  except subprocess.TimeoutExpired:permit.kill();permit.wait()
