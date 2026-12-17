"""Independent read-only checks after the original native owner exits."""
import datetime,fcntl,json,pathlib,subprocess
root=pathlib.Path(__file__).parent;commands=[]
def command(*args):
 row=dict(command=list(args),timeout_seconds=15,started_utc=datetime.datetime.now(datetime.timezone.utc).isoformat());commands.append(row)
 r=subprocess.run(args,capture_output=True,text=True,timeout=15);row.update(exit_status=r.returncode,stdout=r.stdout,stderr=r.stderr);assert r.returncode==0,(args,r.returncode);return r.stdout.strip()
value=dict(status='UNVERIFIED',commands=commands);meta={};lock_free=False
try:
 path=root/'native/stack/healthy-cluster.json'
 if path.exists():meta=json.loads(path.read_text())
 assert meta,'Original native fixture identity unavailable; retain diagnostics for read-only reconciliation'
 containers=command('docker','--context','default','ps','-aq','--filter','label=astracode.fixture=m014-task51')
 networks=command('docker','--context','default','network','ls','-q','--filter','name=m014-native')
 loops=command('losetup','--list','--noheadings')
 cgroups={role:(pathlib.Path('/sys/fs/cgroup/system.slice')/('docker-'+ident+'.scope')).exists() for role,ident in meta.get('ids',{}).items()}
 work_exists=pathlib.Path(meta['work']).exists() if meta.get('work') else False
 record=json.loads((root/'native-console-execution.json').read_text());owner_alive=pathlib.Path('/proc',str(record['pid'])).exists()
 with open('/var/tmp/m014-native-measurement.lock','r+') as f:fcntl.flock(f,fcntl.LOCK_EX|fcntl.LOCK_NB);lock_free=True
 references={}
 for ref,expected in [('offline.invalid/astracode/observability-load:fixture','sha256:8676a2b64b314f07ce480f073cb5f94e3fd13f9b1ea9b3858896f35ad64836de'),('offline.invalid/astracode/observability-load:m014-reconcile-5c7fed30b601','sha256:8d2f3a298db3f8e0a42fd717a5c867e0acb3010a9b78e5367dcbca78d03bba2b')]:
  actual=command('docker','--context','default','image','inspect','--format','{{.Id}}',ref);references[ref]=dict(expected=expected,actual=actual);assert actual==expected
 assert not containers and not networks and not loops and not any(cgroups.values()) and not work_exists and not owner_alive and lock_free
 value.update(status='PASS',owned_containers=[],owned_networks=[],loop_devices=[],owned_cgroups=cgroups,private_work_present=work_exists,original_owner_absent=not owner_alive,measurement_lock_independently_reacquired_and_released=lock_free,references=references)
except BaseException as error:value['error']=type(error).__name__+': '+str(error)
value['verified_utc']=datetime.datetime.now(datetime.timezone.utc).isoformat();destination=root/'independent-cleanup.json';assert not destination.exists();destination.write_text(json.dumps(value,indent=2)+'\n');print(json.dumps({k:v for k,v in value.items() if k!='commands'},indent=2));raise SystemExit(0 if value['status']=='PASS' else 1)
