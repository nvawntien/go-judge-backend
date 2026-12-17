#!/usr/bin/env python3
"""One authorized fresh cluster, reused for all phases; never a retry loop."""
import argparse,copy,hashlib,json,os,subprocess,sys,time
from pathlib import Path
from native_support import Fixture
from native_diagnostics import capture
from native_plan import stage_command,validate_phase_parsers
from native_preflight import verify,workload_arguments
from native_evidence import identity,receipt,read_pass,PHASES
from native_supervisor import Supervisor
from native_retirement import authorize_retirement,observe_shutdown
from native_retained import capture as capture_retained,verify as verify_retained
from native_deadline import request_with_deadline
import signal
ROOT=Path(__file__).resolve().parents[2];TOOLS=Path(__file__).resolve().parent
p=argparse.ArgumentParser();p.add_argument('--node-image',required=True);p.add_argument('--tools',type=Path,required=True);p.add_argument('--grafana-oci',type=Path,required=True);p.add_argument('--output',type=Path,required=True);p.add_argument('--preflight',type=Path,required=True);p.add_argument('--browser-module',required=True);p.add_argument('--browser-executable',required=True);p.add_argument('--repair-window-seconds',type=int,default=0);p.add_argument('--baseline-only',action='store_true');workload_arguments(p);a=p.parse_args()
assert 0<=a.repair_window_seconds<=600
# An existing directory can contain stale acceptance markers even when startup
# handoff happens to look healthy. Never reuse it for a new authorization.
if a.output.exists():raise ValueError('Fresh output directory required')
preflight=verify(a)
a.output.mkdir(parents=True,mode=0o700)
assert validate_phase_parsers()==9
assert Path('/dev/loop-control').exists() and Path('/sys/module/loop').exists(),'existing loop prerequisites required'
# This explicitly authorized entrypoint uses reuse in this process as well as
# child helpers. Keep both under the same existing fixture guard.
os.environ['M014_NATIVE_DIAGNOSTIC']='1'
env=dict(os.environ,M014_NATIVE_DIAGNOSTIC='1',PYTHONDONTWRITEBYTECODE='1',PYTHONPATH=str(ROOT/'infra/azure/lifecycle'))
repairs_used=0
supervisor=Supervisor(a.output);supervisor.install_signals()
checkpoint_started=supervisor.row['started_monotonic']
children=[];streams=[];f=None;fixture=None;phases={};result=dict(checks={},scope='one fresh private native fixture; synthetic core workloads, actual monitoring controls')
def process(command,log,extra=None):
    stream=(a.output/log).open('w');streams.append(stream)
    item=supervisor.spawn(command,cwd=ROOT,env=dict(env,**(extra or {})),stdout=stream,stderr=subprocess.STDOUT,start_new_session=True);children.append(item);return item
def record(phase,command,paths,started=None,child=None,supporting=()):
    global checkpoint_started
    # Inline operations are observed within the original parent interval;
    # no child exit code or reconstructed producer timestamp is invented.
    execution=supervisor.execution(child,started=checkpoint_started,command=list(map(str,command)))
    row=receipt(a.output,fixture,phase,command,paths,execution['started_monotonic'],execution=execution)
    if supporting:
        from native_supervisor import atomic
        row['supporting_executions']=[supervisor.execution(c) for c in supporting]
        atomic(a.output/'receipts'/(phase+'.json'),row)
    checkpoint_started=time.monotonic();supervisor.heartbeat();return row
def stage(name,script,*args):
    global repairs_used
    attempt=0
    while True:
        attempt+=1
        directory=a.output/(name if attempt==1 else name+'-attempt-'+str(attempt))
        command=stage_command(sys.executable,script,handoff,directory,*args)
        started=time.monotonic();item=process(command,directory.name+'-console.txt');code=item.wait()
        path=directory/('denials-result.json' if name=='operator-denials' else 'result.json')
        try:
            if code:raise RuntimeError('Native phase '+name+' failed: '+str(code))
            phases[name]=record(name,command,[path],started,child=item)
            result['checks'][name]='PASS';return
        except (RuntimeError,AssertionError,FileNotFoundError) as error:
            capture(f.c,a.output)
            failure=dict(status='BLOCKED',fixture=fixture,phase=name,attempt=attempt,command=command,error=str(error),resource_gate='CLOSED',script_sha256=hashlib.sha256((TOOLS/script).read_bytes()).hexdigest())
            (a.output/(directory.name+'-failure.json')).write_text(json.dumps(failure,indent=2)+'\n')
            repair=a.output/'repair-phase.json';end=time.monotonic()+a.repair_window_seconds
            print('PHASE_FAILED_DIAGNOSTICS_HELD',name,attempt,flush=True)
            if repairs_used>=2:raise RuntimeError('Two authorized targeted phase repairs already used')
            while time.monotonic()<end and not repair.exists():
                if (a.output/'stack/abort-validation').exists() or owner.poll() is not None:raise error
                time.sleep(.25)
            if not repair.exists():raise error
            request=json.loads(repair.read_text());repair.rename(a.output/(directory.name+'-repair.json'))
            assert request['fixture']==fixture and request['phase']==name and request['attempt']==attempt
            assert request['script_sha256']==hashlib.sha256((TOOLS/script).read_bytes()).hexdigest()
            assert validate_phase_parsers()==9
            repairs_used+=1;result['targeted_repairs_used']=repairs_used
def wait_for(check,description,timeout):
    end=time.monotonic()+timeout
    while not check():
        supervisor.live()
        if owner.poll() is not None and not check():raise RuntimeError('Native owner exited during '+description)
        if time.monotonic()>end:raise RuntimeError('Timed out '+description)
        time.sleep(.25)
def curl_login():
    meta=json.loads(public.read_text());directory=Path(meta['cert_directory'])
    return request_with_deadline(['curl','--noproxy','*','-sS','--cacert',str(directory/'operator-ca.crt'),'--cert',str(directory/'certificate.crt'),'--key',str(directory/'certificate.key'),'--resolve',meta['host']+':443:'+meta['node_ip'],'--output','/dev/null','--write-out','%{http_code}','https://'+meta['host']+'/login'],[],subprocess.run,deadline=time.monotonic()+3)['status']
def baseline_scrape_ready(f,since):
    """Require the real post-resume target scrape and self-counter before sampling."""
    from native_samples import LABELS,URL,stamp
    from native_resource import scalar
    value=f.http('prometheus','/api/v1/targets?state=active')
    assert value['status']=='success' and isinstance(value['data']['activeTargets'],list),'Valid target inventory required'
    rows=[r for r in value['data']['activeTargets'] if r['labels'].get('job')=='applications' and r['labels'].get('service')=='auth-service']
    assert len(rows)<=1,'Duplicate Auth scrape targets'
    if not rows:return None
    row=rows[0];assert row['labels']==LABELS and row['scrapePool']=='applications' and row['scrapeUrl']==URL,'Exact Auth scrape target required'
    if row['health']!='up' or row['lastError']!='':return None
    observed=stamp(row['lastScrape']);now=time.time()
    if not since<=observed<=now or now-observed>70:return None
    raw=f.http('prometheus','/metrics',format='text')
    name='prometheus_tsdb_head_samples_appended_total'
    if not any(line.startswith(name+' ') or line.startswith(name+'{') for line in raw.splitlines()):return None
    appended=scalar(raw,name)
    if appended<=0:return None
    return dict(status='PASS',resume_started_utc=since,observed_utc=now,target=row,samples_appended=appended)
handoff=a.output/'stack/healthy-cluster.json';public=a.output/'operator/public.json';audit=a.output/'operator-audit.jsonl'
owner=None
try:
    owner=process([sys.executable,'-B',str(TOOLS/'native-stack.py'),'--node-image',a.node_image,'--tools',str(a.tools),'--grafana-oci',str(a.grafana_oci),'--kustomize',str(a.tools/'kustomize'),'--output',str(a.output/'stack'),'--prerequisites',str(a.output/'prerequisites.json'),'--workload-reference',a.workload_reference]+(['--baseline-only'] if a.baseline_only else []),'stack-console.txt')
    wait_for(handoff.exists,'four-component startup',360);f=Fixture(handoff,a.output/'initial-verification');fixture=identity(json.loads(handoff.read_text()));result['fixture']=fixture
    if a.baseline_only:
        from native_retirement import clock_identity,comparable_clocks
        clock_code="import json,sys;sys.path.insert(0,'/src/tools/observability');from native_retirement import clock_identity;print(json.dumps(clock_identity()))"
        host_clock=clock_identity();app_clock=json.loads(f.c.exec('app','python3','-B','-c',clock_code))
        comparable_clocks(host_clock,app_clock)
        (a.output/'clock-comparability.json').write_text(json.dumps(dict(status='PASS',host=host_clock,app=app_clock),indent=2)+'\n')
    startup=a.output/'stack/source-startup.json';source_proof=read_pass(startup);assert source_proof['nodes']==f.c.nodes
    from native_sources import MODES
    assert set(source_proof['modes'])==set(MODES) and all(row['status']=='PASS' for row in source_proof['modes'].values())
    phases['source-startup']=record('source-startup',['native_sources.verify_sources'],[startup],time.monotonic())
    for role in ['app','judge']:
        config=json.loads(f.c.kubectl('get','--raw=/api/v1/nodes/'+role+'/proxy/configz'))
        assert config['kubeletconfig']['containerLogMaxSize']=='5Mi' and config['kubeletconfig']['containerLogMaxFiles']==2
        (a.output/(role+'-effective-kubelet.json')).write_text(json.dumps(dict(status='PASS',configuration=config),indent=2)+'\n')
    if not a.baseline_only:
        production_expected=(f.work/'expected-monitoring.json').read_bytes()
        production_alloy=f.kube('get','deployment/alloy')
        stage('alloy-update','native-alloy-update.py');f.wait(lambda:f.ready(['alloy','victorialogs','prometheus','grafana']),'all components after exact config change',120)
        stage('retirement-policy','native-retirement-policy.py');stage('security','native-security.py')
        for name in ['submission-service','judge-worker']:
            value=f.c.exec('app','python3','-B','/src/tools/observability/native-query-fixture.py','--service',name)
            mapping=a.output/(name+'-mapping.json');mapping.write_text(value+'\n');phases['mapping-'+name]=record('mapping-'+name,['native-query-fixture.py','--service',name],[mapping],time.monotonic());(a.output/(name+'-query.json')).write_bytes((f.work/'native-query-result.json').read_bytes())
        # Return the immutable-revision test to the exact production bytes before
        # operator/lifecycle/resource acceptance, through the same approval order.
        (f.work/'expected-monitoring.next').write_bytes(production_expected);(f.work/'expected-monitoring.next').replace(f.work/'expected-monitoring.json')
        volumes=production_alloy['spec']['template']['spec']['volumes']
        for kind,target in [('podtemplate','approved-alloy'),('deployment','alloy')]:
            patch=dict(template=dict(spec=dict(volumes=volumes)))
            if kind=='deployment':patch=dict(spec=patch)
            f.c.kubectl('-n','astracode-app','patch',kind+'/'+target,'--type=merge','-p',json.dumps(patch))
        f.wait(lambda:f.ready(['alloy','victorialogs','prometheus','grafana']),'restored exact production configuration',120)
        restored=f.kube('get','deployment/alloy')
        assert restored['spec']['template']['spec']['volumes']==volumes
        assert (f.work/'expected-monitoring.json').read_bytes()==production_expected
        uid=f.kube('get','pods','-l','app.kubernetes.io/name=alloy')['items'][0]['metadata']['uid']
        code="import sys,json;sys.path.insert(0,'/src/infra/azure/lifecycle');from configuration import mounted_config;import subprocess;rows=json.loads(subprocess.check_output(['/bin/crictl','ps','-o','json']))['containers'];row=next(x for x in rows if x['metadata']['name']=='alloy' and x['labels'].get('io.kubernetes.pod.uid')=="+repr(uid)+");detail=json.loads(subprocess.check_output(['/bin/crictl','inspect','-o','json',row['id']]));print(mounted_config('alloy',"+repr(uid)+",detail['status']['mounts']))"
        actual=f.c.exec('app','python3','-B','-c',code)
        assert actual==json.loads(production_expected)['workloads']['alloy'],'Exact production mounted Alloy config required'
        restored_path=a.output/'production-restored.json';restored_path.write_text(json.dumps(dict(status='PASS',mounted_digest=actual,volumes=volumes,expected_sha256=hashlib.sha256(production_expected).hexdigest())))
        phases['production-restored']=record('production-restored',['production-mounted-config-reader'],[restored_path],time.monotonic())
    else:
        for name in ['submission-service','judge-worker']:
            value=f.c.exec('app','python3','-B','/src/tools/observability/native-query-fixture.py','--service',name)
            (a.output/(name+'-mapping.json')).write_text(value+'\n')
            read_pass(a.output/(name+'-mapping.json'))
    stage('operator','native-operator-setup.py','--crds',a.tools/'traefik-crds.yaml','--kustomize',a.tools/'kustomize')
    f.c.exec('judge','python3','-B','-c',"from pathlib import Path;Path('/run/astracode').mkdir(exist_ok=True);Path('/run/astracode/epoch').write_text('synthetic-judge-epoch\\n')")
    process(['docker','--context','default','exec','-e','M014_NATIVE_STACK=1',f.c.nodes['judge'],'python3','-B','/src/tools/observability/native-operator-node.py','judge-observer'],'judge-observer.txt')
    wait_for(lambda:(f.work/'judge-observation.json').exists(),'Judge original observations',5)
    process(['docker','--context','default','exec','-e','M014_NATIVE_STACK=1',f.c.nodes['app'],'python3','-B','/src/tools/observability/native-operator-node.py','authority'],'operator-authority.jsonl')
    f.wait(lambda:f.control('status')['monitoring']=='ready','production-adapted Journal monitoring ready',30)
    process(['docker','--context','default','exec','-u','astra-poller','-e','M014_NATIVE_STACK=1',f.c.nodes['app'],'python3','-B','/src/tools/observability/native-operator-node.py','edge'],'operator-audit.jsonl')
    f.control('grant',seconds=60);f.wait(lambda:curl_login()=='200','actual mTLS operator access',5)
    if not a.baseline_only:
        stage('operator-denials','native-operator-denials.py','--public',public,'--audit',audit)
        stage('host-firewall','native-host-firewall.py')
        stage('admitted','native-admitted.py','--public',public,'--audit',audit)
        browser_output=a.output/'browser';browser_output.mkdir()
        metadata=json.loads(public.read_text());ca=str(Path(metadata['cert_directory'])/'operator-ca.crt')
        browser=process(['node',str(TOOLS/'native-operator-browser.mjs'),a.browser_module,a.browser_executable,str(public),str(browser_output)],'browser-console.txt',dict(NODE_EXTRA_CA_CERTS=ca))
        stage('shared-listener','native-shared-listener.py','--public',public,'--browser-done',browser_output/'browser-result.json','--operator-audit',audit)
        assert browser.wait()==0,'Integrated browser failed'
        phases['browser']=record('browser',browser.args,[browser_output/'browser-result.json'],child=browser);result['checks']['browser']='PASS'
        stage('collector','native-collector.py')
    retained_before=a.output/'retained-before.json';retained_after=a.output/'retained-after.json'
    capture_retained(f,retained_before)
    authorize_retirement(f,public,audit,a.output/'retirement-authorization.json',subprocess.run)
    retire=process(['docker','--context','default','exec','-e','M014_NATIVE_STACK=1',f.c.nodes['app'],'python3','-B','/src/tools/observability/native-lifecycle-node.py','retire'],'lifecycle-retire.json')
    physical=observe_shutdown(f,public,retire,a.output/'physical-retirement-requests.json',subprocess.run)
    (a.output/'physical-retirement.json').write_text(json.dumps(physical,indent=2)+'\n')
    from native_sources import source_health,source_continuity
    core_health=source_health(f.c);source_continuity(core_health,source_proof)
    (a.output/'post-retirement-core-health.json').write_text(json.dumps(dict(status='PASS',sources=core_health)))
    resume_started_utc=time.time()
    resume=process(['docker','--context','default','exec','-e','M014_NATIVE_STACK=1',f.c.nodes['app'],'python3','-B','/src/tools/observability/native-lifecycle-node.py','resume'],'lifecycle-resume.json')
    assert resume.wait(timeout=90)==0,'Retained resume failed'
    f.wait(lambda:f.ready(['alloy','victorialogs','prometheus','grafana']),'retained restart of exact components',120)
    f.wait(lambda:f.control('status')['monitoring']=='ready','new operation current monitoring evidence',30)
    verify_retained(f,retained_before,retained_after)
    f.c.exec('app','python3','-B','/src/tools/observability/native-query-fixture.py')
    lifecycle_path=a.output/'native-lifecycle-result.json';lifecycle_path.write_text(json.dumps(dict(status='PASS',retire=read_pass(a.output/'lifecycle-retire.json'),resume=read_pass(a.output/'lifecycle-resume.json'))))
    phases['native-lifecycle-rollback']=record('native-lifecycle-rollback',['native-lifecycle-node.py','retire','resume'],[lifecycle_path,a.output/'physical-retirement.json',a.output/'retirement-authorization.json',a.output/'post-retirement-core-health.json',retained_before,retained_after],supporting=(retire,resume))
    result['checks']['native-lifecycle-rollback']='PASS'
    if a.baseline_only:
        readiness=[]
        def first_fresh_scrape():
            value=baseline_scrape_ready(f,resume_started_utc)
            if value is not None:readiness.append(value)
            return bool(readiness)
        # One configured 60-second scrape interval plus bounded startup headroom.
        wait_for(first_fresh_scrape,'fresh post-resume Auth scrape and actual TSDB sample counter',90)
        (a.output/'baseline-scrape-ready.json').write_text(json.dumps(readiness[0],indent=2)+'\n')
        # Two real snapshots span more than one 60-second scrape interval.
        # They are normal-operation observations, not a capacity measurement.
        samples=[]
        for index in range(2):
            sample=json.loads(f.c.exec('app','env','M014_NATIVE_STACK=1','python3','-B','/src/tools/observability/native-resource-node.py',timeout=30))
            source_continuity(sample['sources'],source_proof)
            assert not sample['evictions'] and sample['active_series']<=6000
            assert sample['storage']['used']<4294967296 and sample['storage']['parent_free']>=8589934592
            assert sample['storage']['plugin_bytes']==237485520
            assert all(v['ready'] and v['restarts']==0 and v['memory_events']['oom_kill']==0 for v in sample['components'].values())
            samples.append(sample)
            if index==0:time.sleep(65)
        assert samples[1]['monotonic']-samples[0]['monotonic']>=60
        assert all(samples[0]['components'][name]['uid']==samples[1]['components'][name]['uid'] and samples[0]['components'][name]['image']==samples[1]['components'][name]['image'] for name in samples[0]['components'])
        assert samples[1]['samples_appended']>samples[0]['samples_appended'],'Fresh Prometheus ingestion required'
        observation=dict(status='PASS',scope='synthetic normal operation; no sustained capacity claim',duration_seconds=samples[1]['monotonic']-samples[0]['monotonic'],samples=samples)
        (a.output/'baseline-observation.json').write_text(json.dumps(observation,indent=2)+'\n')
        result['checks']['normal-observation']='PASS'
        for role in ['app','judge']:
            f.c.exec(role,'env','M014_NATIVE_STACK=1','python3','-B','/src/tools/observability/native-operator-node.py','stop-fixture-children')
        (a.output/'stack/baseline-finished.json').write_text(json.dumps(dict(status='PASS',fixture=fixture))+'\n')
        assert owner.wait(timeout=120)==0,'Baseline stack cleanup failed'
        result['status']='PASS'
    else:
        (a.output/'prerequisite-results.json').write_text(json.dumps(result,indent=2)+'\n')
        for source in ['auth-service','problem-service','submission-service','judge-worker','envoy']:
            state=f.source(source,Samples=0,Burst=1,FailObservations=False);assert state['samples']==0 and state['burst']==1 and state['failed_observations'] is False
        assert f.ready(['alloy','victorialogs','prometheus','grafana'])
        resource_state=json.loads(f.c.exec('app','env','M014_NATIVE_STACK=1','python3','-B','/src/tools/observability/native-resource-node.py',timeout=30))
        source_continuity(resource_state['sources'],source_proof)
        assert resource_state['storage']['plugin_bytes']==237485520 and resource_state['storage']['parent_free']>=8589934592
        resource_state['status']='PASS';state_path=a.output/'resource-state.json';state_path.write_text(json.dumps(resource_state))
        phases['resource-state']=record('resource-state',['native-resource-node.py'],[state_path,a.output/'app-effective-kubelet.json',a.output/'judge-effective-kubelet.json'],time.monotonic())
        resource_browser=process(['node',str(TOOLS/'native-operator-browser.mjs'),a.browser_module,a.browser_executable,str(public),str(a.output/'resource-browser'),str(a.output/'stack')],'resource-browser-console.txt',dict(NODE_EXTRA_CA_CERTS=ca))
        wait_for(lambda:(a.output/'stack/resource-browser-ready.json').exists(),'authenticated Editor browser ready',60)
        ready=read_pass(a.output/'stack/resource-browser-ready.json');assert ready['fixture']==fixture and ready['role']=='Editor' and ready['isGrafanaAdmin'] is False
        assert set(phases)==set(PHASES)
        supervisor.heartbeat()
        roles={'owner':owner,'judge-observer':next(c for c in children if c.args[-1]=='judge-observer'),'authority':next(c for c in children if c.args[-1]=='authority'),'edge':next(c for c in children if c.args[-1]=='edge'),'resource-browser':resource_browser}
        for child in roles.values():assert child.poll() is None,'Required process exited before gate'
        manifest=dict(status='PASS',fixture=fixture,phases=phases,run_id=supervisor.row['run_id'],live_processes=[dict(role=role,path=str(child.path.relative_to(a.output)),process=child.row['process']) for role,child in roles.items()],browser_ready_sha256=hashlib.sha256((a.output/'stack/resource-browser-ready.json').read_bytes()).hexdigest())
        pending=a.output/'prerequisites.next';pending.write_text(json.dumps(manifest,indent=2)+'\n');pending.replace(a.output/'prerequisites.json')
        wait_for(lambda:(a.output/'stack/resource-start.json').exists(),'resource start',10)
        resource_deadline=time.monotonic()+2100
        while owner.poll() is None:
            assert time.monotonic()<resource_deadline,'Resource owner execution deadline'
            supervisor.live()
            if resource_browser.poll() not in [None,0]:raise RuntimeError('Resource browser failed')
            time.sleep(.5)
        assert owner.returncode==0,'Resource acceptance failed';assert resource_browser.wait(timeout=30)==0
        result['resource']=json.loads((a.output/'stack/resource-result.json').read_text());assert result['resource']['status']=='PASS'
        result['status']='PASS'
except BaseException as error:
    result.update(status='BLOCKED',error=type(error).__name__+': '+str(error))
    if f is not None:capture(f.c,a.output)
    (a.output/'stack').mkdir(exist_ok=True)
    (a.output/'stack/abort-validation').touch()
    raise
finally:
    if f is not None and (owner is None or owner.poll() is None):
        try:[f.c.exec(role,'env','M014_NATIVE_STACK=1','python3','-B','/src/tools/observability/native-operator-node.py','stop-fixture-children') for role in ['app','judge']]
        except Exception as error:result['fixture_child_cleanup_error']=type(error).__name__
    for item in children[1:]:
        if item.poll() is None:
            import signal
            try:os.killpg(item.pid,signal.SIGTERM)
            except ProcessLookupError:pass
        try:item.wait(timeout=5)
        except subprocess.TimeoutExpired:os.killpg(item.pid,signal.SIGKILL);item.wait(timeout=5)
    if owner is not None and owner.poll() is None:
        try:owner.wait(timeout=60)
        except subprocess.TimeoutExpired:owner.terminate();owner.wait(timeout=40)
    if owner is not None:owner.wait(timeout=5)
    supervisor.finish(result.get('status','BLOCKED'))
    for stream in streams:stream.close()
    (a.output/'result.json').write_text(json.dumps(result,indent=2)+'\n')
