"""Independent read-only resource/reference verification after an owner exits."""
import datetime,fcntl,json,subprocess
from pathlib import Path
from native_inspection import inspect_resource,State
from native_archive import TAG


def inspect_attempt(directory,*,process=None,pid_exists=None,lock_check=None):
    process=subprocess.run if process is None else process
    pid_exists=(lambda pid:Path('/proc',str(pid)).exists()) if pid_exists is None else pid_exists
    directory=Path(directory);result=json.loads((directory/'result.json').read_text());planned=json.loads((directory/'planned.json').read_text())
    commands=[];checks={}
    def docker(*args,**kw):
        command=['docker','--context','default',*args]
        row=dict(command=command,started_utc=datetime.datetime.now(datetime.timezone.utc).isoformat(),timeout_seconds=3)
        try:
            reply=process(command,capture_output=True,text=True,timeout=3)
            row.update(exit_status=reply.returncode,stdout=reply.stdout,stderr=reply.stderr);return reply
        except Exception as error:
            row.update(exit_status=None,error=type(error).__name__,message=str(error));raise
        finally:
            row['finished_utc']=datetime.datetime.now(datetime.timezone.utc).isoformat();commands.append(row)
    def absent(kind,name):
        seen=inspect_resource(docker,kind,name);checks[kind+':'+name]=dict(state=seen.state.value,error=seen.error)
        return seen.state is State.ABSENT
    def empty(*args):
        try:
            reply=docker(*args);return reply.returncode==0 and not reply.stdout.strip()
        except Exception as error:
            checks['inventory:'+str(args)]=dict(state='UNKNOWN',error=str(error));return False
    def reference(name,expected):
        seen=inspect_resource(docker,'image',name)
        checks['image:'+name]=dict(state=seen.state.value,expected=expected,actual=seen.value['Id'] if seen.value else None)
        return seen.state is State.ABSENT if expected is None else seen.state is State.PRESENT and seen.value['Id']==expected
    names=[absent('container',name) for name in planned['containers']]
    ids=json.loads((directory/'returned-ids.json').read_text()) if (directory/'returned-ids.json').exists() else {}
    returned=[absent('container',value) for value in ids.values()]
    owner=result['owner'];containers=empty('ps','-a','--filter','label=astracode.fixture.owner='+owner,'--format','{{.ID}}')
    networks=[absent('network',planned['network'])]
    if (directory/'network-returned-id.json').exists():networks.append(absent('network',json.loads((directory/'network-returned-id.json').read_text())['id']))
    networks.append(empty('network','ls','--filter','label=astracode.fixture.owner='+owner,'--format','{{.ID}}'))
    volumes=empty('volume','ls','--filter','label=astracode.fixture.owner='+owner,'--format','{{.Name}}')
    snapshot=result.get('prerequisites',{})
    snapshot_known=isinstance(snapshot,dict) and snapshot.get('status')=='PASS' and 'old_tag_image' in snapshot
    references=[snapshot_known and reference(TAG,snapshot['old_tag_image'])]
    if not snapshot_known:checks['shared-reference-snapshot']=dict(state='UNKNOWN',error='Initial reference snapshot unavailable')
    if planned.get('owned_image_reference'):references.append(absent('image',planned['owned_image_reference']))
    if result.get('retained_image_reference'):
        expected=result['evidence_equivalence']['artifact']['root_digest']
        references.extend([reference(result['retained_image_reference'],expected),reference(expected,expected)])
    def check_lock():
        with open('/var/tmp/m014-native-measurement.lock','r+') as f:fcntl.flock(f,fcntl.LOCK_EX|fcntl.LOCK_NB)
        return True
    try:lock_free=(lock_check or check_lock)()
    except OSError:lock_free=False
    complete=not pid_exists(result['owner_pid']) and all(names+returned+networks+references) and containers and volumes and lock_free
    return dict(status='VERIFIED' if complete else 'UNVERIFIED',scope='Independent resource/reference cleanup only; does not establish runtime acceptance',verified_utc=datetime.datetime.now(datetime.timezone.utc).isoformat(),owner_process_absent=not pid_exists(result['owner_pid']),all_planned_and_returned_containers_absent=all(names+returned) and containers,owned_networks_absent=all(networks),owned_volumes_absent=volumes,owned_published_ports_absent=all(names+returned) and containers,references_preserved=all(references),measurement_lock_independently_reacquired_and_released=lock_free,checks=checks,commands=commands)
