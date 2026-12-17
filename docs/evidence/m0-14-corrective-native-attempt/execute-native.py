"""Operational copy of the reviewed outer lock/host/command pattern. One campaign."""
import datetime,fcntl,json,os,pathlib,signal,subprocess,sys,time
repo=pathlib.Path('/home/vantien/Projects/go/go-judge-system')
root=pathlib.Path(__file__).parent
head=pathlib.Path(__file__).with_name('approved-head').read_text().strip()
window_end=datetime.datetime.fromisoformat(sys.argv[1].replace('Z','+00:00')).timestamp()
active=None
def stop(signum,frame):
 if active is not None and active.poll() is None:active.send_signal(signal.SIGTERM)
 raise InterruptedError('Owned native campaign stop '+str(signum))
for sig in (signal.SIGTERM,signal.SIGINT,signal.SIGHUP):signal.signal(sig,stop)
sys.path.insert(0,str(repo/'tools/observability'))
from phase_c import host_snapshot
def utc():return datetime.datetime.now(datetime.timezone.utc).isoformat()
def write(name,value):(root/name).write_text(json.dumps(value,indent=2)+'\n')
def read(*args):return subprocess.check_output(args,cwd=repo,text=True,timeout=15).strip()
def run(label,command,timeout):
 global active
 ceiling=timeout;timeout=min(ceiling,window_end-time.time()-120)
 assert timeout>=600,'Insufficient owner window for startup, baseline checks and cleanup'
 start=time.monotonic();row=dict(command=command,started_utc=utc(),started_monotonic=start,timeout_seconds=timeout,reviewed_command_ceiling_seconds=ceiling,owner_window_end_utc=sys.argv[1],cleanup_headroom_seconds=120)
 with (root/(label+'.txt')).open('x') as stream:
  child=subprocess.Popen(command,cwd=repo,stdout=stream,stderr=subprocess.STDOUT,start_new_session=True,env=dict(os.environ,PYTHONDONTWRITEBYTECODE='1'))
  active=child
  row['pid']=child.pid;write(label+'-execution.json',row)
  try:code=child.wait(timeout=timeout)
  except BaseException as error:
   row['primary_failure']=dict(type=type(error).__name__,message=str(error))
   if child.poll() is None:child.send_signal(signal.SIGTERM)
   try:child.wait(timeout=120)
   except subprocess.TimeoutExpired:
    row['cleanup_unverified']=True;write(label+'-execution.json',row);raise RuntimeError('Native owner did not finish safe cleanup; no retry or unrelated cleanup')
   raise
  finally:
   row.update(finished_utc=utc(),finished_monotonic=time.monotonic(),exit_status=child.poll());write(label+'-execution.json',row)
 assert code==0,('Native campaign failed',code)
with open('/var/tmp/m014-native-measurement.lock','r+') as lock:
 fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
 assert read('git','rev-parse','HEAD')==head and not read('git','status','--porcelain')
 assert pathlib.Path('/dev/loop-control').exists() and pathlib.Path('/sys/module/loop').exists(),'Owner-resolved existing loop prerequisite required'
 state=host_snapshot(root);assert not state['conflicts'] and not state['reservations'],state
 assert state['memory']['MemAvailable']>=2*1024**3 and state['free_bytes']>=2*1024**3 and state['cpus']>=2
 active=read('docker','--context','default','ps','--format','{{.Names}}').splitlines();assert all(n=='buildx_buildkit_m013-s3-rehearsal0' for n in active)
 assert not read('docker','--context','default','ps','-aq','--filter','label=astracode.fixture=m014-task51')
 assert not read('docker','--context','default','network','ls','-q','--filter','name=m014-native')
 assert not read('losetup','--list','--noheadings')
 assert not (root/'native').exists()
 write('exclusive-window.json',dict(status='HELD',pid=os.getpid(),head=head,started_utc=utc(),owner_window_end_utc=sys.argv[1],host=state,other_running_containers=active,scope='Owner-confirmed coordination plus actual host guard and original measurement lock; no fabricated agent ACKs'))
 command=['/var/tmp/m014-resume-tools/python/bin/python','-B','tools/observability/native-acceptance.py','--tools',str(root/'tools'),'--grafana-oci','/var/tmp/m014-resume-grafana/grafana.oci.tar','--browser-module','/home/vantien/.cache/ms-playwright-go/1.57.0/package/index.mjs','--browser-executable','/home/vantien/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome','--node-image','sha256:176cdd7b0d7ca08f1787d75853b32540e3650802a0336e7c1274d5490962955c','--reuse-accepted-workload','--preflight',str(root/'preflight.json'),'--output',str(root/'native'),'--repair-window-seconds','0','--baseline-only']
 try:run('native-console',command,2580)
 finally:write('exclusive-window-released.json',dict(status='PENDING_INDEPENDENT_CLEANUP' if active is not None and active.poll() is not None else 'CLEANUP_UNVERIFIED',utc=utc(),head=head,owner_running=active is not None and active.poll() is None,advisory_lock_closes_on_wrapper_exit=True,independent_cleanup_required=True))
