"""Seal complete committed fixture sources and the actual local execution inputs."""
import argparse,hashlib,json,re,subprocess,tarfile,time,uuid
from pathlib import Path
from native_probe import WorkloadProbeError
ROOT=Path(__file__).resolve().parents[2]
TAG='offline.invalid/astracode/observability-load:fixture'
RECONCILIATION='docs/evidence/m0-14-focused-phase-c/verified-reconciliation.json'
RECONCILIATION_SHA256='def58f00d9515e7b25b5f7a3a9c3a4c172b52943584520977721b1f847b419de'

def workload_arguments(parser):
    parser.add_argument('--workload-reference',default=TAG)
    parser.add_argument('--reuse-accepted-workload',action='store_true',help='Read-only reuse of exact accepted archive/executable evidence; never load or rerun modes')

def sha(path):return hashlib.sha256(Path(path).read_bytes()).hexdigest()
def sources():
    names=subprocess.check_output(['git','ls-files','tools/observability','infra/azure/lifecycle','infra/kubernetes','scripts/release'],cwd=ROOT,text=True).splitlines()
    return {n:sha(ROOT/n) for n in names if (ROOT/n).is_file()}
def inputs(a):
    accepted=[ROOT/'tools/observability/phase-c-retained-evidence.json',ROOT/RECONCILIATION] if getattr(a,'reuse_accepted_workload',False) else []
    return [*map(lambda n:a.tools/n,['kustomize','launch-guard','load-fixture.tar','monitoring.oci.tar','traefik.oci.tar','traefik-crds.yaml','plugin.zip']),a.grafana_oci,Path(a.browser_module),Path(a.browser_executable),Path(subprocess.check_output(['which','node'],text=True).strip()),Path(__import__('sys').executable).resolve(),*accepted]
def node_identity(image):
    return json.loads(subprocess.check_output(['docker','--context','default','image','inspect',image],text=True))[0]['Id']
def archive_image(archive,*,expected_tag='offline.invalid/astracode/observability-load:fixture'):
    from native_archive import verify_archive
    return verify_archive(archive,expected_tag=expected_tag)['root_digest']

def validate_workload_probe(probe,mode,samples):
    assert probe['status']=='PASS' and probe['mode']==mode and probe['health_status']==probe['metrics_status']==200
    assert probe['metrics_service']==('unknown' if mode=='envoy' else mode)
    assert [e['endpoint'] for e in probe['endpoints']]==['health','metrics']
    assert all(e['http_status']==200 and not e.get('error_category') for e in probe['endpoints'])
    metric=probe['endpoints'][1]
    assert metric['fixture_sample_count']==metric['unique_slots']==samples
    assert metric['valid_exposition'] and metric['required_families'] and metric['identity_verified']

def workload_runtime(image,mode,*,name=None,cpu_limit=None,run=None,clock=None,sleep=None):
    from native_sources import log_record
    run=subprocess.run if run is None else run
    clock=time.monotonic if clock is None else clock
    sleep=time.sleep if sleep is None else sleep
    name=name or 'm014-executable-'+uuid.uuid4().hex[:12]
    assert re.fullmatch(r'm014-executable-[a-z0-9-]{1,48}',name),'Owned executable fixture name required'
    assert cpu_limit in (None,'.1'),'Focused preflight uses only the existing 100m source cap'
    cpu_args=['--cpus',cpu_limit] if cpu_limit else []
    started=clock();value=dict(status='RUNNING',mode=mode,image=image,transitions=[]);failure=None;ident=None
    def docker(*args):
        command=['docker','--context','default',*args]
        try:
            response=run(command,text=True,capture_output=True,timeout=15)
        except subprocess.TimeoutExpired as error:
            if 'workload-probe' in args:
                from native_probe import management_failure
                diagnostic=management_failure(command,subprocess.CompletedProcess(command,None,error.stdout or '',error.stderr or ''))
                diagnostic['command_timeout']=True
                raise WorkloadProbeError(diagnostic) from error
            raise
        if response.returncode:
            if 'workload-probe' in args:
                from native_probe import management_failure
                raise WorkloadProbeError(management_failure(command,response))
            raise subprocess.CalledProcessError(response.returncode,command,output=response.stdout,stderr=response.stderr)
        return response.stdout.strip()
    try:
        ident=docker('run','-d','--name',name,'--network','none','--read-only','--cap-drop','ALL','--user','65532:65532','--memory','128m',*cpu_args,'--entrypoint','/fixture',image,mode)
        value['container_id']=ident
        end=clock()+10
        while True:
            state=json.loads(docker('inspect',name))[0];assert state['Id']==ident and state['Image']==image,'Unexpected executable container identity'
            assert state['State']['Running'],'Synthetic workload exited before readiness'
            try:
                probe=json.loads(docker('exec',name,'/fixture','workload-probe',mode))
                value['initial_probe']=probe
                validate_workload_probe(probe,mode,0)
                record=log_record(docker('logs','--tail','10',name),mode)
                control=run(['docker','--context','default','exec','-i',name,'/fixture','workload-control',mode],input=json.dumps(dict(Samples=0,Burst=1,FailObservations=False)),capture_output=True,text=True,timeout=10,check=True)
                controlled=json.loads(control.stdout);assert controlled['samples']==0 and controlled['burst']==1 and controlled['failed_observations'] is False and controlled['service']==mode
                break
            except (subprocess.CalledProcessError,AssertionError,WorkloadProbeError):
                if clock()>=end:raise
                sleep(.1)
        transitions=value['transitions']
        for samples in (3100,0):
            control=run(['docker','--context','default','exec','-i',name,'/fixture','workload-control',mode],input=json.dumps(dict(Samples=samples,Burst=1,FailObservations=False)),capture_output=True,text=True,timeout=10,check=True)
            readback=json.loads(control.stdout)
            transition=dict(samples=samples,readback=readback);transitions.append(transition)
            assert readback['samples']==samples and readback['burst']==1 and readback['failed_observations'] is False and readback['service']==mode,'Exact state transition required'
            checked=json.loads(docker('exec',name,'/fixture','workload-probe',mode,str(samples)))
            transition['probe']=checked
            validate_workload_probe(checked,mode,samples)
            current=json.loads(docker('inspect',name))[0]
            assert current['Id']==ident and current['Image']==image and current['RestartCount']==0 and not current['State']['OOMKilled'],'Workload identity/restart changed'
            transition.update(container_id=current['Id'],image=current['Image'])
        docker('stop','--time','5',name)
        final=json.loads(docker('inspect',name))[0]
        assert final['State']['ExitCode']==0 and not final['State']['OOMKilled'],'Unclean synthetic workload termination'
        value.update(status='PASS',probe=probe,record=record,control=controlled,exit_code=final['State']['ExitCode'],started_monotonic=started,finished_monotonic=clock())
        return value
    except BaseException as error:
        failure=error
        value.update(status='BLOCKED',error=type(error).__name__)
        if hasattr(error,'diagnostic'):value['primary_command_failure']=error.diagnostic
        error.runtime_observation=value
        raise
    finally:
        try:
            if ident is None:
                # A failed create/run can be a collision with somebody else's
                # existing container. Never remove it by the requested name.
                value['cleanup']=dict(container=name,owned_id=None,remove_attempted=False,status='UNVERIFIED')
            else:
                removed=run(['docker','--context','default','rm','-f',ident],capture_output=True,timeout=15)
                value['cleanup']=dict(container=name,owned_id=ident,remove_exit=removed.returncode)
                assert removed.returncode==0,'Owned executable container removal failed'
                remaining=json.loads(docker('ps','-a','--filter','id='+ident,'--format','json') or 'null')
                value['cleanup']['remaining']=remaining is not None
                assert remaining is None,'Owned executable container remains'
        except BaseException as cleanup_error:
            value.update(status='BLOCKED',cleanup_error=type(cleanup_error).__name__)
            if failure is None:
                cleanup_error.runtime_observation=value
                raise

def load_runtime(archive,*,expected_tag='offline.invalid/astracode/observability-load:fixture'):
    from native_inspection import inspect_resource,State
    image=archive_image(archive) if expected_tag=='offline.invalid/astracode/observability-load:fixture' else archive_image(archive,expected_tag=expected_tag)
    def docker(*args,**kw):return subprocess.run(['docker','--context','default',*args],text=True,capture_output=True,timeout=15)
    previous=inspect_resource(docker,'image',expected_tag)
    assert previous.state is not State.UNKNOWN,'Archive reference state UNKNOWN; loading refused'
    assert previous.state is State.ABSENT or previous.value['Id']==image,'Archive load would overwrite a pre-existing reference'
    subprocess.run(['docker','--context','default','image','load','--input',str(archive)],capture_output=True,text=True,timeout=30,check=True)
    assert node_identity(image)==image,'Archived immutable image unavailable'
    after=inspect_resource(docker,'image',expected_tag)
    assert after.state is State.PRESENT and after.value['Id']==image,'Loaded reference identity differs'
    command=['docker','--context','default','run','--rm','--network','none','--read-only','--cap-drop','ALL','--user','65532:65532','--memory','64m','--entrypoint','/fixture',image,'network-probe','http://127.0.0.1:1']
    response=subprocess.run(command,text=True,capture_output=True,timeout=15)
    from native_probe import classify
    value=classify(response,'network')
    assert value['reason']=='refused','Expected local closed-port executable positive control'
    from native_sources import MODES
    result=dict(status='RUNNING',image=image,executable_probe=value,modes={},archive_sha256=sha(archive))
    try:
        for mode in MODES:result['modes'][mode]=workload_runtime(image,mode)
        result['status']='PASS';return result
    except BaseException as error:
        result.update(status='BLOCKED',error=type(error).__name__,failed_runtime=getattr(error,'runtime_observation',None));raise
    finally:
        Path(archive).with_name('load-runtime-'+uuid.uuid4().hex+'.json').write_text(json.dumps(result,indent=2)+'\n')

def retained_runtime(archive,*,expected_tag=TAG):
    """Verify accepted bytes and protected cache references without any mutation.

    The legacy reference embedded in this accepted archive is imported only into
    disposable node namespaces. It is never loaded over the host's restored tag.
    Fresh archives can use their scoped reference through the existing load path.
    """
    from native_archive import verify_archive
    from native_equivalence import verify_retained
    from native_inspection import inspect_resource,State
    manifest=json.loads((ROOT/'tools/observability/phase-c-retained-evidence.json').read_text())
    evidence=verify_retained(manifest,ROOT)
    accepted=manifest['artifact']
    assert sha(archive)==accepted['archive_sha256'],'Native source archive differs from accepted executable evidence'
    graph=verify_archive(archive,accepted['embedded_executable_sha256'],expected_tag=expected_tag)
    for key in ('root_digest','selected_manifest_digest','config_digest','layer_digests','embedded_executable_sha256'):
        assert graph[key]==accepted[key],('Native artifact differs',key)
    assert sha(ROOT/RECONCILIATION)==RECONCILIATION_SHA256,'Accepted reconciliation receipt differs'
    receipt=json.loads((ROOT/RECONCILIATION).read_text())
    assert receipt['status']=='VERIFIED_RECONCILIATION' and receipt['independent_verification'] is True
    assert receipt['preserved_root_digest']==graph['root_digest'] and receipt['shared_reference']==TAG
    def docker(*args,**kw):
        assert args[:2]==('image','inspect'),'Accepted reuse is read-only'
        return subprocess.run(['docker','--context','default',*args],capture_output=True,text=True,timeout=3)
    observed=[]
    for reference,image in ((graph['root_digest'],graph['root_digest']),(receipt['preserved_reference'],graph['root_digest']),(TAG,receipt['restored_root_digest'])):
        seen=inspect_resource(docker,'image',reference)
        assert seen.state is State.PRESENT and seen.value['Id']==image,('Accepted cached image/reference unavailable or changed',reference,seen.state.value)
        observed.append(dict(reference=reference,image=image))
    return dict(status='PASS',image=graph['root_digest'],archive_sha256=graph['archive_sha256'],archive_reference=expected_tag,
                mode_evidence='ACCEPTED HISTORICAL ACTUAL EXECUTION; NOT RERUN',fresh_mode_execution=False,
                image_load_performed=False,equivalence=evidence,reconciliation_receipt_sha256=RECONCILIATION_SHA256,host_references=observed)

def runtime_evidence(a):
    reference=getattr(a,'workload_reference',TAG)
    if getattr(a,'reuse_accepted_workload',False):return retained_runtime(a.tools/'load-fixture.tar',expected_tag=reference)
    return load_runtime(a.tools/'load-fixture.tar',expected_tag=reference)

def verify(a):
    value=json.loads(a.preflight.read_text())
    assert value['status']=='PASS' and value['script_sha256']==sources(),'Complete final-source preflight required'
    assert value['commit']==subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip()
    assert not subprocess.check_output(['git','status','--porcelain'],cwd=ROOT,text=True),'Committed clean source required'
    assert value['node_image']==a.node_image==node_identity(a.node_image)
    assert value['inputs']=={str(p.resolve()):sha(p) for p in inputs(a)},'Tool/artifact identity changed'
    assert value.get('workload_reference',TAG)==getattr(a,'workload_reference',TAG) and value.get('reuse_accepted_workload',False)==getattr(a,'reuse_accepted_workload',False),'Preflight workload mode/reference changed'
    actual=runtime_evidence(a);assert value['load_runtime']['image']==actual['image'] and actual['status']=='PASS','Synthetic runtime artifact changed'
    assert Path('/dev/loop-control').exists() and Path('/sys/module/loop').exists()
    return value
if __name__=='__main__':
    p=argparse.ArgumentParser();p.add_argument('--tools',type=Path,required=True);p.add_argument('--grafana-oci',type=Path,required=True);p.add_argument('--browser-module',required=True);p.add_argument('--browser-executable',required=True);p.add_argument('--node-image',required=True);p.add_argument('--output',type=Path,required=True);workload_arguments(p);a=p.parse_args()
    from native_plan import validate_phase_parsers
    assert validate_phase_parsers()==9
    value=dict(status='PASS',commit=subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip(),script_sha256=sources(),node_image=node_identity(a.node_image),inputs={str(p.resolve()):sha(p) for p in inputs(a)},actual_phase_parsers=9,workload_reference=a.workload_reference,reuse_accepted_workload=a.reuse_accepted_workload,load_runtime=runtime_evidence(a))
    assert value['node_image']==a.node_image
    a.output.write_text(json.dumps(value,indent=2)+'\n')
