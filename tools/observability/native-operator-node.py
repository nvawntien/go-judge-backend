#!/usr/bin/env python3
"""Private native authority using the production Journal observation adapter.

Core verification/approval is an explicit synthetic precondition. Runtime CRI,
mount, peer, epoch files, timestamps, Journal, RPC and leases are actual native
inputs. No Azure window or canonical receipt is produced.
"""
from datetime import datetime,timedelta,timezone
import copy,fcntl,hashlib,json,os,subprocess,sys,threading,time,traceback,uuid
from pathlib import Path
if not Path('/.dockerenv').exists() or os.environ.get('M014_NATIVE_STACK')!='1':raise SystemExit('Disposable native fixture only')
sys.path[:0]=['/src/infra/azure/lifecycle','/src/infra/postgres/managed']
from activation_record import Journal,V2
from activation_client import ActivationClient
from edge_lease import serve
from configuration import MONITORING,mounted_config
from host_services import observe_nodes
import local_rpc,observer_proxy,telemetry_storage as storage
from native_retirement import clock_identity
STATE='/run/astracode/native-operator-state.sock';CONTROL='/run/astracode/native-operator-control.sock'
def event(kind,**value):
 print(json.dumps(dict(kind=kind,utc=datetime.now(timezone.utc).isoformat(),monotonic=time.monotonic(),**value)),flush=True)
def error(kind,exception):
 event(kind,error_type=type(exception).__name__,path=(getattr(exception,'filename',None) if str(getattr(exception,'filename','')).startswith(('/proc/','/srv/astracode/','/var/lib/kubelet/')) else None),frames=[dict(file=Path(f.filename).name,line=f.lineno,function=f.name) for f in traceback.extract_tb(exception.__traceback__)])
def judge_report():
 with Path('/fixture/judge-observation.lock').open('a') as lock:
  fcntl.flock(lock,fcntl.LOCK_EX)
  value=dict(epoch=Path('/run/astracode/epoch').read_text().strip(),boot_id=Path('/proc/sys/kernel/random/boot_id').read_text().strip(),exited=[],reported_at=time.time())
  path=Path('/fixture/judge-observation.next-'+str(os.getpid()));path.write_text(json.dumps(value));path.chmod(0o600);path.replace('/fixture/judge-observation.json')
  return value

mode=sys.argv[1]
if mode=='stop-fixture-children':
 import signal
 for proc in Path('/proc').iterdir():
  if not proc.name.isdigit() or int(proc.name)==os.getpid():continue
  try:args=(proc/'cmdline').read_bytes().split(b'\0')
  except FileNotFoundError:continue
  if b'/src/tools/observability/native-operator-node.py' in args and any(v in args for v in [b'authority',b'edge',b'judge-observer']):os.kill(int(proc.name),signal.SIGTERM)
 raise SystemExit()
if mode in ['judge-observer','judge-once']:
 while True:
  value=judge_report()
  if mode=='judge-once':print(json.dumps(value));raise SystemExit()
  time.sleep(.2)
if mode=='edge':
 import operator_access
 check=operator_access.permitted
 def audit(value,headers,peer,now=None):
  accepted=check(value,headers,peer,now);cert=operator_access.certificate_fingerprint(headers)
  event('authorization',accepted=accepted,peer=peer,scope=value.get('observability_operator'),peer_matches=peer in value.get('peers',[]),certificate_parsed=bool(cert),certificate_matches=cert in value.get('fingerprints',[]),host=headers.get('X-Forwarded-Host'),proto=headers.get('X-Forwarded-Proto'),method=headers.get('X-Forwarded-Method'),uri=headers.get('X-Forwarded-Uri'),client=headers.get('X-Forwarded-For'))
  return accepted
 operator_access.permitted=audit
 original=operator_access.OperatorLease.permits
 def decision(self,headers,peer):
  admitted=original(self,headers,peer);event('lease-decision',clock=clock_identity(),accepted=admitted,uri=headers.get('X-Forwarded-Uri'));return admitted
 operator_access.OperatorLease.permits=decision
 serve(Path('/etc/astracode/bootstrap-network').read_text().split()[1],lambda:ActivationClient(STATE,timeout=1),lambda:ActivationClient(STATE,timeout=1))
 raise SystemExit()
def cri(*args):return json.loads(subprocess.check_output(['/bin/crictl',*args],stderr=subprocess.PIPE,timeout=6))
class NativeApp:
 def observation(self):
  # Epoch/freshness survive telemetry races, matching node_agent's optional
  # monitoring observation semantics. Synthetic core source Pods have no
  # production core configuration, so they are not misrepresented as verified.
  view=dict(epoch=Path('/run/astracode/epoch').read_text().strip(),boot_id=Path('/proc/sys/kernel/random/boot_id').read_text().strip(),reported_at=time.time(),exited=[])
  rows=[]
  for item in cri('ps','-o','json')['containers']:
   name=item['metadata']['name']
   if name not in MONITORING or item['labels'].get('io.kubernetes.pod.namespace')!='astracode-app':continue
   try:
    detail=cri('inspect','-o','json',item['id']);uid=item['labels']['io.kubernetes.pod.uid']
    rows.append(dict(workload=name,uid=uid,container=item['id'],image=item['image']['userSpecifiedImage'],config=mounted_config(name,uid,detail['status']['mounts']),pid_namespace=os.readlink('/proc/'+str(detail['info']['pid'])+'/ns/pid')))
   except Exception as exception:error('telemetry-container-unavailable',exception)
  try:mount=storage.current_attestation()
  except Exception as exception:mount=None;error('mount-unavailable',exception)
  view['telemetry']=dict(mount=mount,containers=rows)
  try:view['operator_proxy']=observer_proxy.observe(cri)
  except Exception as exception:error('proxy-unavailable',exception)
  return view
class NativeJudge:
 def observation(self):
  value=json.loads(Path('/fixture/judge-observation.json').read_text())
  if not 0<=time.time()-value['reported_at']<10:raise ValueError('native Judge observation stale')
  return value
app=NativeApp();judge=NativeJudge()
def observe():return observe_nodes(app,judge)
now=datetime.now(timezone.utc);generation=str(uuid.uuid4());ticket=str(uuid.uuid4());session=str(uuid.uuid4())
expected=json.loads(Path('/fixture/expected-monitoring.json').read_text());release='sha256:'+hashlib.sha256(json.dumps(expected,sort_keys=True).encode()).hexdigest()
directory=Path('/srv/astracode/data/native-operator');directory.mkdir(mode=0o700)
journal=Journal(directory,'s3',{},None,observe);journal.generation=generation
views=observe();request=dict(id=ticket,release=release,session=generation,environment='s3',app_epoch=views['app']['epoch'],judge_epoch=views['judge']['epoch'],deadline=(now+timedelta(hours=2)).isoformat())
initial=dict(phase='ready',generation=generation,epochs=dict(app=request['app_epoch'],judge=request['judge_epoch']),expires=request['deadline'],heartbeat=now.isoformat(),app_seen=now.isoformat(),contest=False,tester_open=True,in_flight=None,last_verified=release,clean_drain=False,submission_uid=None,verified_releases={},operation=dict(request=request,phase='verified',run='native-fixture',monitoring='pending',expected=dict(release_format=V2,images=expected['images'],workloads=expected['workloads'])))
journal.save(initial)
fingerprint=hashlib.sha256(Path('/fixture/operator/certificate.der').read_bytes()).hexdigest();roster=Path('/etc/astracode/observability-operators.json');roster.write_text(json.dumps(dict(fingerprints=[fingerprint])));roster.chmod(0o640)
observation_lock=threading.RLock()
def refresh():
 with observation_lock:return refresh_locked()
def refresh_locked():
 views=observe();before=journal.read()['phase'];status=journal.observe_current(**views)
 with journal.lock:
  value=journal.read();value.update(heartbeat=datetime.now(timezone.utc).isoformat(),app_seen=datetime.now(timezone.utc).isoformat());journal.save(value)
 if status['phase']!=before:event('phase-transition',before=before,after=status['phase'],observed_epochs={r:views[r]['epoch'] for r in views})
 if journal.read()['operation']['monitoring']=='pending':journal.act('monitoring',operation=ticket,status='ready')
 return dict(status=status,observed_at=journal.observed_at.isoformat(),observed_epochs={r:views[r]['epoch'] for r in views},reported_at={r:views[r]['reported_at'] for r in views},monotonic=time.monotonic(),utc=time.time())
def grant(seconds=60):
 journal.revoke_operator('native-fixture',session)
 value=journal.grant_operator('native-fixture',ticket,release,session,(datetime.now(timezone.utc)+timedelta(seconds=seconds)).isoformat(),[fingerprint]);event('grant',expires=value['expires']);return value
def revoke():
 value=journal.revoke_operator('native-fixture',session);event('revoke');return value
def mutate(kind):
 with journal.lock:
  value=journal.read()
  if kind=='release':value['last_verified']='sha256:'+'0'*64
  elif kind=='restore':value['last_verified']=release
  elif kind=='close':value['phase']='draining'
  elif kind=='window':value['expires']=(datetime.now(timezone.utc)-timedelta(seconds=1)).isoformat()
  else:raise ValueError('unknown fixture mutation')
  journal.save(value)
 event('mutation',mutation=kind);return dict(changed=kind)
def fixture_operation():
 with observation_lock:return fixture_operation_locked()
def fixture_operation_locked():
 global ticket,session
 views=observe();ticket=str(uuid.uuid4());session=str(uuid.uuid4())
 with journal.lock:
  value=copy.deepcopy(initial);value['operation']['request']['id']=ticket;value['epochs']={r:views[r]['epoch'] for r in views};value['operation']['request'].update(app_epoch=value['epochs']['app'],judge_epoch=value['epochs']['judge'])
  journal.save(value)
 event('new-synthetic-core-precondition',operation=ticket);return dict(operation=ticket,scope='new synthetic prior verified core precondition')
def retire():
 # Observe the actual durable transition, not an RPC receipt-time surrogate.
 clock=clock_identity()
 started=time.monotonic()
 with journal.lock:
  before=journal.read();op=before['operation']['request']['id']
  previous=dict(operation=op,monitoring=before['operation']['monitoring'],operator_present='operator' in before)
  journal.act('monitoring',operation=op,status='retired')
  after=journal.read()
  result=dict(clock=clock,started_monotonic=started,committed_monotonic=time.monotonic(),before=previous,
              after=dict(operation=op,monitoring=after['operation']['monitoring'],operator_present='operator' in after))
 assert clock_identity()==clock,'Authority time namespace changed'
 event('authoritative-retirement',**result)
 return result
ordinary=dict(tester=True,smoke=False)
def tester_snapshot():return dict(**ordinary,until=(datetime.now(timezone.utc)+timedelta(seconds=2)).isoformat())
def ordinary_scope(tester,smoke):
 if type(tester)!=bool or type(smoke)!=bool:raise ValueError('fixture booleans required')
 ordinary.update(tester=tester,smoke=smoke);return dict(**ordinary)
def watcher():
 while True:
  try:refresh()
  except Exception as exception:error('observation-unavailable',exception)
  time.sleep(.5)
refresh();threading.Thread(target=watcher,daemon=True).start()
threading.Thread(target=local_rpc.serve,args=(STATE,'astra-poller',dict(operator=lambda:journal.act('operator'),tester=tester_snapshot)),daemon=True).start()
Path('/fixture/operator/public-session.json').write_text(json.dumps(dict(operation=ticket,release=release,scope='synthetic prior verified core; production observation adapter; native current evidence')))
local_rpc.serve(CONTROL,0,dict(grant=grant,revoke=revoke,mutate=mutate,observe=refresh,fixture_operation=fixture_operation,ordinary=ordinary_scope,retire=retire,status=lambda:dict(monitoring=journal.read()['operation']['monitoring'],phase=journal.read()['phase'],proxy=journal.observations['app'].get('operator_proxy'),observed_at=journal.observed_at.isoformat())))
