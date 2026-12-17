"""Maintained bounded Phase C owner. Import and archive mode have no runtime effects."""
import argparse,contextlib,datetime,fcntl,hashlib,json,os,pathlib,re,shutil,signal,subprocess,sys,time,urllib.request,urllib.error,urllib.parse,uuid
ROOT=pathlib.Path(__file__).resolve().parents[2]
import native_preflight as pre
import native_samples as samples
from native_sources import MODES
PROM='prom/prometheus@sha256:e04987641b57704f408e31f6373ba4138ecf27cb4a165d24aabb6c38fddd0f06'
TAG='offline.invalid/astracode/observability-load:fixture'
from native_archive import verify_archive
from native_inspection import inspect_resource, State
class Halt(RuntimeError):pass

def sha(p):return hashlib.sha256(pathlib.Path(p).read_bytes()).hexdigest()
def atomic(path,value):
    p=pathlib.Path(path);temporary=p.with_name(p.name+'.tmp')
    with temporary.open('w') as f:json.dump(value,f,indent=2);f.write('\n');f.flush();os.fsync(f.fileno())
    temporary.replace(p)
def text_value(v):return v.decode('utf-8',errors='replace') if isinstance(v,bytes) else v

def bindings(path):
    b=json.loads(pathlib.Path(path).read_text())
    assert all(sha(ROOT/p)==h for p,h in b['files'].items()),'Approved source binding differs'
    assert sha(ROOT/'docs/evidence/m0-14-phase-b/phase-c-prometheus.yml')==b['focused_config_sha256']
    return b

class Clock:
    monotonic=staticmethod(time.monotonic)
    sleep=staticmethod(time.sleep)
    time=staticmethod(time.time)
    def arm(self,end):signal.setitimer(signal.ITIMER_REAL,max(.001,end-self.monotonic()))
    @contextlib.contextmanager
    def signals(self):
        def stop(signum,frame):raise Halt('Owner signal/deadline '+str(signum))
        saved={s:signal.getsignal(s) for s in (signal.SIGALRM,signal.SIGTERM,signal.SIGINT,signal.SIGHUP)}
        try:
            for sig in saved:signal.signal(sig,stop)
            yield
        finally:
            signal.setitimer(signal.ITIMER_REAL,0)
            for sig,handler in saved.items():signal.signal(sig,handler)


def host_snapshot(directory):
    mem={l.split(':')[0]:int(l.split()[1])*1024 for l in pathlib.Path('/proc/meminfo').read_text().splitlines() if l.startswith(('MemAvailable:','MemTotal:'))}
    conflicts=[]
    for proc in pathlib.Path('/proc').iterdir():
        if not proc.name.isdigit() or int(proc.name) in (os.getpid(),os.getppid()):continue
        try:
            comm=(proc/'comm').read_text().strip();argv=(proc/'cmdline').read_bytes().decode(errors='replace').split('\0')
            scripts=[pathlib.Path(a).name for a in argv if pathlib.Path(a).name in {'native-acceptance.py','native-stack.py','native-resource-node.py','build-load.py','phase_c.py'}]
            if comm in ('postgres','go','make','k3s','stress-ng','fio') or scripts:conflicts.append(dict(pid=int(proc.name),comm=comm,scripts=scripts))
        except (OSError,PermissionError):pass
    reservations=[]
    for p in pathlib.Path('/var/tmp').glob('*window*.json'):
        value=json.loads(p.read_text());end=value.get('end_utc',value.get('end'))
        if end and datetime.datetime.fromisoformat(end.replace('Z','+00:00')).timestamp()>time.time():reservations.append(p.name)
    return dict(memory=mem,free_bytes=shutil.disk_usage(directory).free,cpus=os.cpu_count(),load=os.getloadavg(),conflicts=conflicts,reservations=reservations)


class Owner:
    def __init__(self,approved,plan,directory,*,process=None,http_open=None,clock=None,host=None,lock_factory=None,owner_id=None,pair_only=False,evidence_root=None,reconciliation=None,reconciliation_sha=None):
        if not __debug__:raise Halt('Optimized Python disables required fixture assertions')
        assert re.fullmatch('[a-f0-9]{40}',approved),'Exact approved commit required'
        self.approved=approved;self.plan_path=pathlib.Path(plan).resolve();self.plan=json.loads(self.plan_path.read_text())
        self.pair_only=pair_only;validate_plan(self.plan,pair_only=pair_only)
        self.evidence_root=ROOT if evidence_root is None else pathlib.Path(evidence_root)
        self.reconciliation=pathlib.Path(reconciliation) if reconciliation else None;self.reconciliation_sha=reconciliation_sha
        self.retained_reference=None
        self.process=subprocess.run if process is None else process
        self.http_open=urllib.request.urlopen if http_open is None else http_open
        self.clock=Clock() if clock is None else clock
        self.host=host_snapshot if host is None else host
        self.lock_factory=measurement_lock if lock_factory is None else lock_factory
        self.ident=owner_id or uuid.uuid4().hex[:12]
        assert re.fullmatch('[a-f0-9]{12}',self.ident)
        self.directory=pathlib.Path(directory).resolve();self.sequence=0
        self.mode_names={m:'m014-executable-'+self.ident+'-'+m for m in MODES}
        self.source='m014-focus-'+self.ident+'-source';self.prom='m014-focus-'+self.ident+'-prometheus';self.network='m014-focus-'+self.ident
        self.image_tag='offline.invalid/astracode/observability-load:m014-phase-c-'+self.ident
        self.build_attempted=False;self.owned_reference_checked=False;self.archive_references_verified=False
        self.names=([self.source,self.prom] if self.pair_only else [*self.mode_names.values(),self.source,self.prom]);self.ids={};self.image=None;self.network_id=None;self.old_tag=None
        self.lock=None;self.start=None;self.end=None;self.work_end=None;self.phase_end=None;self.cleanup=False;self.capture_busy=False;self.shared_preserved=False;self.tag_observed=False
        self.result=dict(status='PLANNED',owner=self.ident,executed_source=approved,owner_pid=os.getpid(),directory=str(self.directory),modes={},sample_limit={},commands=[],cleanup=[],build_stage_entered=False,workload_start_attempted=False,workload_execution_started=False,workload_execution_state='NOT_ATTEMPTED')
        self.planned=dict(owner=self.ident,containers=self.names,network=self.network,volumes=[],published_ports=[],label={'astracode.fixture.owner':self.ident,'astracode.fixture.scope':'m014-phase-c'},approved_source=approved,driver_sha256=sha(__file__),plan_sha256=sha(self.plan_path),maximum_seconds=600,cleanup_reserve_seconds=30,orchestration_headroom_seconds=10,execution_mode='pair-only' if pair_only else 'full',owned_image_reference=None if pair_only else self.image_tag)
    def prepare(self):
        self.directory.mkdir(mode=0o700,exist_ok=False);(self.directory/'commands').mkdir()
        (self.directory/'execution-owner.py.txt').write_bytes(pathlib.Path(__file__).read_bytes());atomic(self.directory/'planned.json',self.planned);self.save()
    def utc(self):return datetime.datetime.fromtimestamp(self.clock.time(),datetime.timezone.utc).isoformat()
    def seal(self):
        names=self.cmd('git','ls-files','tools/observability','infra/azure/lifecycle','infra/kubernetes','scripts/release').stdout.splitlines()
        return {n:sha(ROOT/n) for n in names if (ROOT/n).is_file()}
    def save(self):atomic(self.directory/'result.json',self.result)
    def event(self,kind,**values):
        value=dict(event=kind,utc=self.utc(),monotonic=self.clock.monotonic(),**values)
        with (self.directory/'events.jsonl').open('a') as f:f.write(json.dumps(value)+'\n');f.flush();os.fsync(f.fileno())
        print(json.dumps(value),flush=True)
    def remaining(self):
        limit=self.phase_end if self.phase_end is not None else (self.end-1 if self.cleanup else self.work_end)
        value=limit-self.clock.monotonic()
        if value<=0:raise Halt('Absolute execution/phase deadline')
        return value
    @contextlib.contextmanager
    def phase(self,name,seconds):
        limit=self.end-1 if self.cleanup else self.work_end
        assert limit-self.clock.monotonic()>=seconds,('Complete phase budget does not fit',name,seconds,limit-self.clock.monotonic())
        old=self.phase_end;old_name=getattr(self,'phase_name',None);self.phase_name=name;self.phase_end=min(limit,self.clock.monotonic()+seconds)
        self.result.setdefault('phases_started',[]).append(name)
        self.result.setdefault('phase_budgets',{})[name]=seconds
        self.event('phase-start',name=name,budget_seconds=seconds)
        self.clock.arm(self.phase_end)
        try:
            yield
            self.remaining()
        finally:
            self.phase_end=old;self.phase_name=old_name
            remaining=(self.end-1 if self.cleanup else self.work_end)-self.clock.monotonic()
            self.clock.arm(self.clock.monotonic()+max(.001,remaining))
    def record_primary(self,error,where):
        if 'primary_failure' not in self.result:
            value=dict(type=type(error).__name__,message=str(error),where=where,utc=self.utc(),monotonic=self.clock.monotonic())
            if hasattr(error,'diagnostic'):value['diagnostic']=error.diagnostic
            if hasattr(error,'runtime_observation'):value['runtime_observation']=error.runtime_observation
            self.result['primary_failure']=value;self.result['status']='FAILED';self.save()
    def run(self,command,*args,**kw):
        argv=list(map(str,command));requested=list(argv)
        assert not args,'Only structured subprocess arguments allowed'
        parts=argv[3:] if argv[:3]==['docker','--context','default'] else []
        if self.pair_only:
            assert argv[0] not in ('go','readelf'),'Pair-only cannot build or inspect a new executable'
            assert not parts or parts[0] not in ('build','run'),'Pair-only cannot build or execute five-mode preflight'
            assert not parts or parts[:1]!=['image'] or parts[1:2]==['inspect'],'Pair-only image mutation forbidden'
        if parts[:1]==['build']:
            assert '--tag' in parts and parts[parts.index('--tag')+1]==self.image_tag,'Only attempt-owned build reference allowed'
        if parts[:2]==['image','tag']:raise Halt('Image retagging is not an owner operation')
        if parts[:2]==['image','load']:assert self.archive_references_verified,'Unverified archive aliases refused'
        if parts[:2]==['image','rm']:assert parts[2:]==[self.image_tag] and self.build_attempted,'Only proven owned reference removal allowed'
        # Attach ownership metadata to the real reviewed preflight run command.
        # No fake process/result or replacement verifier is used.
        if parts[:1]==['run'] and '--name' in parts:
            name=parts[parts.index('--name')+1]
            if name in self.mode_names.values():
                argv=argv[:4]+['--label','astracode.fixture.owner='+self.ident,'--label','astracode.fixture.scope=m014-phase-c']+argv[4:]
        if parts[:2]==['rm','-f'] and len(parts)==3 and not self.capture_busy:
            ident=parts[2]
            info=self.present_container(ident)
            self.verify_owned(info)
            error=sys.exception()
            if error is not None:self.record_primary(error,'reviewed helper before removal')
            self.capture_container(info['Name'].lstrip('/'),info=info)
            if info['Name'].lstrip('/') in self.mode_names.values() and error is None and not self.cleanup:
                self.check_limits(info,100000000,134217728,'none');assert info['State']['ExitCode']==0
        available=self.remaining()
        individual=kw.get('timeout')
        individual=15 if individual is None else individual
        approved_max=120 if (argv[:2]==['go','build'] or parts[:1]==['build']) else (30 if parts[:2]==['image','load'] else 15)
        timeout=min(float(individual),available,approved_max)
        assert timeout>0
        check=kw.pop('check',False);kw['timeout']=timeout;kw['check']=False
        if not any(k in kw for k in ('stdout','stderr','capture_output')):kw['capture_output']=True
        self.sequence+=1;number=self.sequence;started=self.clock.monotonic();row=dict(index=number,requested_command=requested,effective_command=argv,timeout_seconds=timeout,started_utc=self.utc(),started_monotonic=started,phase=getattr(self,'phase_name',None),enclosing_deadline_monotonic=self.phase_end if self.phase_end is not None else (self.end-1 if self.cleanup else self.work_end))
        if kw.get('input') is not None:row['stdin']=text_value(kw['input'])
        if parts and parts[0] in ('run','start'):
            self.result.update(workload_start_attempted=True,workload_execution_state='UNKNOWN');self.save()
        try:
            row['started_monotonic']=self.clock.monotonic();row['started_utc']=self.utc()
            kw['timeout']=min(timeout,self.remaining());row['timeout_seconds']=kw['timeout']
            process=self.process(argv,**kw)
            row.update(exit_status=process.returncode,stdout=text_value(process.stdout),stderr=text_value(process.stderr))
        except BaseException as error:
            row.update(exit_status=None,error=type(error).__name__,stdout=text_value(getattr(error,'stdout',None)),stderr=text_value(getattr(error,'stderr',None)))
            raise
        finally:
            row.update(finished_utc=self.utc(),finished_monotonic=self.clock.monotonic())
            row['timely']=row['finished_monotonic']<row['enclosing_deadline_monotonic']
            atomic(self.directory/'commands'/f'{number:04d}.json',row)
            self.result['commands'].append(dict(index=number,path=f'commands/{number:04d}.json',exit_status=row.get('exit_status')))
        if parts and parts[0] in ('run','start') and process.returncode==0:
            self.result.update(workload_execution_started=True,workload_execution_state='CONFIRMED');self.save()
        if parts and parts[0] in ('run','create') and '--name' in parts and process.returncode==0:
            name=parts[parts.index('--name')+1];ident=text_value(process.stdout).strip()
            assert name in self.names and re.fullmatch('[a-f0-9]{64}',ident),'Expected returned owned container ID'
            self.ids[name]=ident;atomic(self.directory/'returned-ids.json',self.ids)
            if name in self.mode_names.values():
                info=self.present_container(ident);self.check_limits(info,100000000,134217728,'none')
                self.result.setdefault('mode_actual_limits',{})[name]=self.selected(info);self.save()
        self.remaining()
        if check and process.returncode:raise subprocess.CalledProcessError(process.returncode,argv,output=process.stdout,stderr=process.stderr)
        return process
    def cmd(self,*command,timeout=15,check=True,input=None):
        return self.run(list(command),text=True,capture_output=True,timeout=timeout,check=check,input=input)
    def docker(self,*command,**kw):return self.cmd('docker','--context','default',*command,**kw)
    def inspect(self,kind,name):
        return inspect_resource(self.docker,kind,name)
    def present_container(self,name):
        observation=self.inspect('container',name)
        if observation.state is not State.PRESENT:raise Halt('Container state '+observation.state.value+': '+name+' '+observation.error)
        return observation.value
    def verify_owned(self,info):
        name=info['Name'].lstrip('/');assert name in self.names
        assert info['Config'].get('Labels',{}).get('astracode.fixture.owner')==self.ident,'Unverified ownership label'
        assert info['Config']['Labels'].get('astracode.fixture.scope')=='m014-phase-c'
        assert re.fullmatch('[a-f0-9]{64}',info['Id']),'Invalid immutable container ID'
        expected=PROM.split('@')[1] if name==self.prom else self.image
        assert info['Image']==expected,'Unverified immutable image identity'
        if name in self.ids:assert self.ids[name]==info['Id'],'Returned ID mismatch'
        assert datetime.datetime.fromisoformat(info['Created'].replace('Z','+00:00')).timestamp()>=self.result['started_wall_time']-1,'Pre-existing resource'
        if info['State']['Running']:
            self.result.update(workload_execution_started=True,workload_execution_state='CONFIRMED')
        self.ids[name]=info['Id'];atomic(self.directory/'returned-ids.json',self.ids)
        return name
    def selected(self,info):
        h=info['HostConfig'];c=info['Config']
        return dict(id=info['Id'],name=info['Name'],image=info['Image'],created=info['Created'],state=info['State'],restart_count=info['RestartCount'],labels=c.get('Labels'),entrypoint=c.get('Entrypoint'),cmd=c.get('Cmd'),user=c.get('User'),limits={k:h.get(k) for k in ('Memory','NanoCpus','PidsLimit','ReadonlyRootfs','CapDrop','NetworkMode','PortBindings','Tmpfs','LogConfig','SecurityOpt')},mounts=info['Mounts'],networks=info['NetworkSettings']['Networks'],published_ports=info['NetworkSettings'].get('Ports'))
    def capture_container(self,name,info=None):
        if self.capture_busy:return
        self.capture_busy=True
        try:
            info=info or self.present_container(name)
            self.verify_owned(info)
            stamp=str(self.sequence);atomic(self.directory/f'container-{name}-{stamp}.json',self.selected(info))
            p=self.docker('logs','--tail','20',info['Id'],check=False,timeout=min(2,self.remaining()))
            atomic(self.directory/f'logs-{name}-{stamp}.json',dict(exit_status=p.returncode,stdout=p.stdout,stderr=p.stderr))
        finally:self.capture_busy=False
    def check_limits(self,info,cpu,memory,network):
        self.verify_owned(info);h=info['HostConfig']
        assert h['NanoCpus']==cpu and h['Memory']==memory and h['ReadonlyRootfs']
        assert h['NetworkMode']==network and not h.get('PortBindings') and all(not b for b in (info['NetworkSettings'].get('Ports') or {}).values())
        assert 'ALL' in h['CapDrop'] and info['RestartCount']==0 and not info['State']['OOMKilled']
        assert all(m['Type']!='volume' for m in info['Mounts']),'Anonymous/persistent volume refused'
        assert info['Config']['User']==('65534:65534' if info['Name'].lstrip('/')==self.prom else '65532:65532')
    def acquire(self):
        self.lock=self.lock_factory(self.plan['lock']);self.lock.acquire()
        self.start=self.clock.monotonic();self.end=self.start+600;self.work_end=self.end-40
        self.result.update(started_utc=self.utc(),started_monotonic=self.start,started_wall_time=self.clock.time(),absolute_end_monotonic=self.end,work_end_monotonic=self.work_end,lock_acquired=True)
        self.save();self.event('lock-acquired',maximum_seconds=600)
    def prerequisites(self):
        with self.phase('pre-execution-prerequisites',15):
            assert self.cmd('git','rev-parse','HEAD').stdout.strip()==self.approved
            assert not self.cmd('git','status','--porcelain').stdout,'Approved clean HEAD required'
            self.result['bindings']=bindings(self.plan_path.with_name(self.plan['source_bindings']));self.source_seal=self.seal();self.result['frozen_source_hashes']=self.source_seal
            state=self.host(self.directory)
            assert state['memory']['MemAvailable']>=2*1024**3 and state['free_bytes']>=2*1024**3 and state['cpus']>=2
            assert not state['conflicts'] and not state['reservations'],('Host resource conflict',state)
            names=self.docker('ps','-a','--format','{{.Names}}').stdout.splitlines();assert not(set(names)&set(self.names))
            active=self.docker('ps','--format','{{.Names}}').stdout.splitlines();assert all(n=='buildx_buildkit_m013-s3-rehearsal0' for n in active),('Unrelated running workload',active)
            networks=self.docker('network','ls','--format','{{.Name}}').stdout.splitlines();assert self.network not in networks
            existing=self.inspect('image',TAG)
            assert existing.state is not State.UNKNOWN,'Unknown initial tag state'
            self.old_tag=existing.value['Id'] if existing.state is State.PRESENT else None;self.tag_observed=True
            if not self.pair_only:
                owned=self.inspect('image',self.image_tag)
                assert owned.state is State.ABSENT,'Attempt-owned image reference collision/UNKNOWN'
                self.owned_reference_checked=True
            prom=self.inspect('image',PROM);assert prom.state is State.PRESENT and prom.value['Id']==PROM.split('@')[1]
            self.result['prerequisites']=dict(status='PASS',**state,unrelated_running_containers=active,old_tag_image=self.old_tag,prometheus_cached_id=prom.value['Id'])
            atomic(self.directory/'pre-execution.json',self.result['prerequisites']);self.save()
    def build(self):
        with self.phase('fresh-static-image-archive',120):
            self.result['build_stage_entered']=True;self.save()
            env=dict(os.environ,GOTOOLCHAIN='go1.25.8',CGO_ENABLED='0',GOOS='linux',GOARCH='amd64',PYTHONDONTWRITEBYTECODE='1')
            binary=self.directory/'load-fixture'
            self.run(['go','build','-o',str(binary),'tools/observability/load-fixture/main.go'],cwd=ROOT,env=env,text=True,capture_output=True,check=True,timeout=120)
            metadata=self.cmd('go','version','-m',str(binary)).stdout;elf=self.cmd('readelf','-h','-l',str(binary)).stdout
            assert all(v in metadata for v in ('go1.25.8','CGO_ENABLED=0','GOOS=linux','GOARCH=amd64')) and 'INTERP' not in elf
            shutil.copyfile(ROOT/'tools/observability/load-fixture/Dockerfile',self.directory/'Dockerfile')
            (self.directory/'.dockerignore').write_text('*\n!Dockerfile\n!load-fixture\n')
            assert self.owned_reference_checked,'Reference collision precheck required'
            self.build_attempted=True;self.save()
            self.docker('build','--network','none','--pull=false','--label','astracode.fixture.owner='+self.ident,'--label','astracode.fixture.scope=m014-phase-c','--tag',self.image_tag,str(self.directory),timeout=120)
            self.image=json.loads(self.docker('image','inspect',self.image_tag).stdout)[0]['Id']
            archive=self.directory/'load-fixture.tar';self.docker('image','save','--output',str(archive),self.image_tag)
            receipt=verify_archive(archive,sha(binary),expected_tag=self.image_tag);image=receipt['root_digest']
            assert receipt['loadable_references']==[self.image_tag];self.archive_references_verified=True
            assert image==self.image,'Built Docker identity must match observed root-index mapping'
            self.result['artifact']=dict(receipt,status='ARCHIVE_VERIFIED_NOT_LOADED',binary_sha256=sha(binary),binary_bytes=binary.stat().st_size,image=image,archive_bytes=archive.stat().st_size,dockerfile_sha256=sha(self.directory/'Dockerfile'),go_metadata=metadata,elf_headers=elf,loaded_archive_identity_verified=False)
            self.save()
            self.docker('image','load','--input',str(archive),timeout=30)
            loaded=self.inspect('image',image);assert loaded.state is State.PRESENT and loaded.value['Id']==self.image
            self.result['artifact'].update(status='PASS',docker_image_identity=loaded.value['Id'],docker_identity_status='ACTUAL LOAD AND INSPECT VERIFIED',loaded_archive_identity_verified=True)
            atomic(self.directory/'artifact.json',self.result['artifact']);self.save();self.event('artifact-verified',image=image)
    def modes(self):
        for mode in MODES:
            with self.phase('archived-mode-'+mode,35):
                value=pre.workload_runtime(self.image,mode,name=self.mode_names[mode],cpu_limit='.1',run=self.run,clock=self.clock.monotonic,sleep=self.clock.sleep)
                assert value['status']=='PASS' and value['exit_code']==0 and value['cleanup']['remaining'] is False
                assert value['image']==self.image and [t['samples'] for t in value['transitions']]==[3100,0]
                self.remaining();self.result['modes'][mode]=value;atomic(self.directory/('mode-'+mode+'.json'),value);self.save();self.event('archived-mode-pass',mode=mode)
    def retained_pair_preconditions(self):
        from native_equivalence import verify_retained
        with self.phase('retained-evidence-verification',15):
            manifest_path=self.evidence_root/'tools/observability'/self.plan['retained_evidence']
            manifest=json.loads(manifest_path.read_text())
            evidence=verify_retained(manifest,self.evidence_root)
            assert self.reconciliation and sha(self.reconciliation)==self.reconciliation_sha,'Approved independent reconciliation receipt required'
            receipt=json.loads(self.reconciliation.read_text())
            assert receipt['status']=='VERIFIED_RECONCILIATION' and receipt['independent_verification'] is True,'Unverified reconciliation'
            assert receipt['old_archive_sha256']==self.plan['reconciliation_archive_sha256'] and receipt['shared_reference']==TAG
            assert receipt['restored_root_digest']==self.plan['required_reconciled_shared_image'] and receipt['preserved_root_digest']==manifest['artifact']['root_digest']
            self.retained_reference=receipt['preserved_reference']
            assert re.fullmatch(r'offline\.invalid/astracode/observability-load:m014-reconcile-[a-f0-9]{12}',self.retained_reference),'Scoped preservation reference required'
            expected=manifest['artifact']['root_digest']
            seen=self.inspect('image',expected)
            assert seen.state is State.PRESENT and seen.value['Id']==expected,'Original immutable image absent/changed/UNKNOWN; no reload allowed'
            reference=self.inspect('image',self.retained_reference)
            assert reference.state is State.PRESENT and reference.value['Id']==expected,'Preserved current image reference differs'
            assert self.old_tag==self.plan['required_reconciled_shared_image'],'Shared tag reconciliation prerequisite unsatisfied'
            self.image=expected;self.result['evidence_equivalence']=evidence
            self.result['reconciliation_receipt_sha256']=self.reconciliation_sha
            self.result['retained_image_reference']=self.retained_reference
            self.result['reused_mode_evidence']=dict(source=manifest['executed_source'],modes=list(MODES),fresh_execution=False)
            self.save();self.remaining()
    def create_pair(self):
        with self.phase('isolated-pair-readiness',30):
            self.network_id=self.docker('network','create','--internal','--driver','bridge','--label','astracode.fixture.owner='+self.ident,self.network).stdout.strip()
            assert re.fullmatch('[a-f0-9]{64}',self.network_id),'Invalid returned network ID'
            atomic(self.directory/'network-returned-id.json',dict(id=self.network_id,name=self.network,owner=self.ident))
            common=['--label','astracode.fixture.owner='+self.ident,'--label','astracode.fixture.scope=m014-phase-c','--network',self.network,'--read-only','--cap-drop','ALL','--security-opt','no-new-privileges:true','--pids-limit','128','--log-opt','max-size=5m','--log-opt','max-file=2']
            self.docker('create','--name',self.source,*common,'--network-alias','auth-service.astracode-app.svc','--user','65532:65532','--memory','128m','--cpus','.1','--entrypoint','/fixture',self.image,'auth-service')
            config=ROOT/'docs/evidence/m0-14-phase-b/phase-c-prometheus.yml'
            self.docker('create','--name',self.prom,*common,'--user','65534:65534','--memory','512m','--cpus','.5','--tmpfs','/prometheus:rw,nosuid,nodev,noexec,size=1073741824,uid=65534,gid=65534','--tmpfs','/tmp:rw,nosuid,nodev,noexec,size=33554432,uid=65534,gid=65534','--mount','type=bind,src='+str(config)+',dst=/etc/prometheus/prometheus.yml,readonly','--entrypoint','/bin/prometheus',PROM,'--config.file=/etc/prometheus/prometheus.yml','--storage.tsdb.path=/prometheus','--storage.tsdb.retention.time=3d','--storage.tsdb.retention.size=1073741824B','--web.listen-address=0.0.0.0:9090')
            for name in (self.source,self.prom):
                info=self.present_container(name);self.verify_owned(info);assert info['State']['Status']=='created'
                self.docker('start',self.ids[name])
            source=self.present_container(self.source);prom=self.present_container(self.prom)
            self.check_limits(source,100000000,134217728,self.network);self.check_limits(prom,500000000,536870912,self.network)
            binds=[m for m in prom['Mounts'] if m['Type']=='bind']
            assert len(binds)==1 and binds[0]['Destination']=='/etc/prometheus/prometheus.yml' and binds[0]['RW'] is False
            assert all(m['Type'] in ('bind','tmpfs') for m in prom['Mounts'])
            assert set(prom['HostConfig']['Tmpfs'])=={'/tmp','/prometheus'}
            self.prom_ip=prom['NetworkSettings']['Networks'][self.network]['IPAddress'];self.prom_base='http://'+self.prom_ip+':9090'
            self.result['pair']=dict(source=self.selected(source),prometheus=self.selected(prom),config_sha256=sha(config),network=self.network,private_api=self.prom_base)
            def ready():
                try:
                    self.http('prometheus','/-/ready',plain=True);return True
                except urllib.error.HTTPError as e:
                    if e.code==503:return False
                    raise
                except urllib.error.URLError:return False
            self.wait(ready,'Prometheus private readiness',min(20,self.remaining()-1))
            version_process=self.docker('exec',self.ids[self.prom],'/bin/prometheus','--version')
            version=version_process.stdout+version_process.stderr
            assert re.search(r'\bversion 3\.16\.0\b',version),version
            self.result['pair']['actual_version']=version
            self.observe_source(0,'pair_initial');self.save();self.event('isolated-pair-ready',private_api=self.prom_base)
    def http(self,service,path,plain=False):
        assert service=='prometheus' and (path.startswith('/api/v1/') or path=='/-/ready')
        url=self.prom_base+path;started=self.clock.monotonic();status=None;body=None
        try:
            with self.http_open(url,timeout=min(5,self.remaining())) as r:
                status=r.status;raw=r.read(16*1024*1024+1);assert len(raw)<=16*1024*1024,'Explicit API response bound exceeded'
            body=raw.decode();self.remaining();return body if plain else json.loads(body)
        except urllib.error.HTTPError as error:
            status=error.code;body=error.read(65536).decode(errors='replace');raise
        finally:
            self.sequence+=1;atomic(self.directory/'commands'/f'{self.sequence:04d}-http.json',dict(kind='actual-private-http',url=url,started_monotonic=started,finished_monotonic=self.clock.monotonic(),observed_utc=self.utc(),status=status,body=body))
    def prom_query(self,expression,at=None):
        query=dict(query=expression)
        if at is not None:query['time']=format(at,'.9f')
        value=self.http('prometheus','/api/v1/query?'+urllib.parse.urlencode(query))
        assert isinstance(value,dict) and value.get('status')=='success' and isinstance(value.get('data'),dict),'Successful query response required'
        assert value['data'].get('resultType')=='vector' and isinstance(value['data'].get('result'),list),'Instant vector response required'
        return value['data']['result']
    def wait(self,check,description,timeout):
        deadline=min(self.phase_end,self.clock.monotonic()+timeout)
        while self.clock.monotonic()<deadline:
            accepted=check()
            if self.clock.monotonic()>=deadline:raise Halt('Observation completed after deadline: '+description)
            if accepted:return True
            self.clock.sleep(min(.25,max(0,deadline-self.clock.monotonic())))
        raise Halt('Bounded wait failed: '+description)
    def observe_source(self,expected,stage):
        info=self.present_container(self.source);self.check_limits(info,100000000,134217728,self.network);assert info['State']['Running']
        p=self.docker('exec',self.ids[self.source],'/fixture','workload-probe','auth-service',str(expected))
        value=json.loads(p.stdout);pre.validate_workload_probe(value,'auth-service',expected)
        self.result['sample_limit'][stage]=dict(observed_utc=self.utc(),monotonic=self.clock.monotonic(),container=self.selected(info),probe=value);self.save();return value
    def control(self,count,stage):
        p=self.docker('exec','-i',self.ids[self.source],'/fixture','workload-control','auth-service',input=json.dumps(dict(Samples=count,Burst=1,FailObservations=False)),timeout=10)
        v=json.loads(p.stdout);assert v['samples']==count and v['burst']==1 and v['service']=='auth-service' and v['failed_observations'] is False
        row=dict(readback=v,completed_wall=self.clock.time(),completed_monotonic=self.clock.monotonic(),utc=self.utc());self.result['sample_limit'][stage]=row;self.save();return row
    def real_scrapes(self):
        owner=self
        class Adapter:
            def http(self,service,path):return owner.http(service,path)
            def prom(self,expression):return owner.prom_query(expression)
            def prom_at(self,expression,at):return owner.prom_query(expression,at)
            def baseline_sources(self):
                probe=owner.observe_source(0,'baseline_source')
                prom=owner.present_container(owner.prom);owner.check_limits(prom,500000000,536870912,owner.network);assert prom['State']['Running']
                owner.remaining()
                return dict(source_container_id=owner.ids[owner.source],prometheus_container_id=prom['Id'],zero_sample_probe=probe)
        adapter=Adapter();e=self.result['sample_limit']
        with self.phase('real-prometheus-baseline',70):
            def baseline():
                observation=samples.baseline_observation(adapter,now=self.clock.time,isolated=True)
                e.setdefault('baseline_observations',[]).append(dict(observed_utc=self.utc(),monotonic=self.clock.monotonic(),**observation));self.save()
                if observation['state']!=samples.BaselineState.ACCEPTED.value:return False
                self.remaining();e['baseline']=dict(target=observation['target'],query=observation['query']);return True
            self.wait(baseline,'fresh baseline scrape',70);self.save();self.event('baseline-pass',target=e['baseline']['target'])
        with self.phase('valid-oversized-source',10):
            transition=self.control(3100,'oversized_control');self.observe_source(3100,'valid_oversized_exposition')
            after=max(samples.stamp(e['baseline']['target']['lastScrape']),transition['completed_wall'])
        with self.phase('actual-sample-limit-rejection',70):
            def rejected():
                row=samples.target(adapter);e['last_rejection_observation']=row
                stamp=samples.stamp(row['lastScrape']);assert stamp<=self.clock.time()
                if stamp<=after:return False
                if row['health']=='up':return False
                assert row['health']=='down' and row['lastError']==samples.SAMPLE_LIMIT_ERROR,('Wrong actual scrape cause',row['lastError'])
                observation=samples.scrape(adapter,row,0,now=self.clock.time())
                if not observation:return False
                e['rejection']=dict(target=row,query=observation);return True
            self.wait(rejected,'exact fresh sample-limit rejection',70);self.save();self.event('rejection-pass',target=e['rejection']['target'])
        with self.phase('valid-reset-source',10):
            transition=self.control(0,'reset_control');self.observe_source(0,'valid_reset_exposition')
            after=max(samples.stamp(e['rejection']['target']['lastScrape']),transition['completed_wall'])
        with self.phase('fresh-scrape-recovery',70):
            def recovered():
                row=samples.target(adapter);e['last_recovery_observation']=row
                stamp=samples.stamp(row['lastScrape']);assert stamp<=self.clock.time()
                if stamp<=after:return False
                assert row['health']=='up' and row['lastError']=='','Actual fresh recovery required'
                observation=samples.scrape(adapter,row,1,now=self.clock.time())
                if not observation:return False
                e['recovery']=dict(target=row,query=observation);return True
            self.wait(recovered,'fresh scrape recovery',70);self.observe_source(0,'recovered_source')
            final_prom=self.present_container(self.prom);self.check_limits(final_prom,500000000,536870912,self.network);assert final_prom['State']['Running']
            self.result['pair']['final_prometheus']=self.selected(final_prom);self.save();self.event('recovery-pass',target=e['recovery']['target'])
    def cleanup_all(self):
        self.cleanup=True;self.phase_end=self.end-1;self.clock.arm(self.phase_end)
        self.event('cleanup-start');self.result['cleanup_started_monotonic']=self.clock.monotonic()
        def attempt(kind,name,action):
            try:
                action();self.result['cleanup'].append(dict(kind=kind,name=name,status='VERIFIED'))
            except BaseException as error:
                self.result['cleanup'].append(dict(kind=kind,name=name,status='UNVERIFIED',error=type(error).__name__+': '+str(error)))
            self.save()
        for name in self.names:
            def remove(name=name):
                seen=self.inspect('container',name)
                if seen.state is State.ABSENT:return
                assert seen.state is State.PRESENT,'UNKNOWN container state: '+seen.error
                info=seen.value;self.verify_owned(info);self.capture_container(name,info)
                if info['State']['Running']:self.docker('stop','--time','2',info['Id'],timeout=3)
                self.docker('rm','-f',info['Id'],timeout=3)
                assert self.inspect('container',name).state is State.ABSENT,'Container absence unverified'
            attempt('container',name,remove)
        def network():
            seen=self.inspect('network',self.network)
            assert seen.state is not State.UNKNOWN,'UNKNOWN network state: '+seen.error
            if seen.state is State.PRESENT:
                info=seen.value
                assert info['Labels'].get('astracode.fixture.owner')==self.ident and info['Internal'] and info['Driver']=='bridge'
                assert self.network_id is not None and info['Id']==self.network_id,'Network returned identity unverified'
                atomic(self.directory/'network-before-removal.json',info);self.docker('network','rm',info['Id'],timeout=3)
                assert self.inspect('network',self.network).state is State.ABSENT,'Network absence unverified'
        attempt('network',self.network,network)
        def shared_tag():
            assert self.tag_observed,'Initial shared tag state unknown'
            seen=self.inspect('image',TAG);assert seen.state is not State.UNKNOWN,'UNKNOWN shared tag state'
            actual=seen.value['Id'] if seen.state is State.PRESENT else None
            assert actual==self.old_tag,'Shared tag unexpectedly changed; no automatic restoration'
            self.shared_preserved=True
        attempt('shared-tag',TAG,shared_tag)
        if self.pair_only and self.retained_reference:
            def retained_tag():
                seen=self.inspect('image',self.retained_reference)
                assert seen.state is State.PRESENT and seen.value['Id']==self.image,'Retained image reference changed/UNKNOWN'
            attempt('retained-image-reference',self.retained_reference,retained_tag)
        if not self.pair_only:
            def owned_tag():
                seen=self.inspect('image',self.image_tag)
                assert seen.state is not State.UNKNOWN,'UNKNOWN owned reference state'
                if seen.state is State.ABSENT:return
                assert self.build_attempted and self.owned_reference_checked,'Pre-existing collision is not ours to delete'
                value=seen.value;labels=value.get('Config',{}).get('Labels',{})
                assert labels.get('astracode.fixture.owner')==self.ident and labels.get('astracode.fixture.scope')=='m014-phase-c','Image owner unverified'
                if self.image is not None:assert value['Id']==self.image,'Owned image identity changed'
                self.docker('image','rm',self.image_tag,timeout=3)
                assert self.inspect('image',self.image_tag).state is State.ABSENT,'Owned reference absence unverified'
            attempt('owned-image-reference',self.image_tag,owned_tag)
            attempt('shared-tag-after-reference-cleanup',TAG,shared_tag)
        def volumes():
            values=self.docker('volume','ls','--filter','label=astracode.fixture.owner='+self.ident,'--format','{{.Name}}').stdout
            assert not values.strip(),'Owned volumes remain';self.result['no_owned_volumes']=True
        attempt('volumes',self.ident,volumes)
        self.result['cleanup_finished_utc']=self.utc();self.result['cleanup_finished_monotonic']=self.clock.monotonic();self.save()
    def execute(self,*,authorization=None,driver_sha256=None):
        if authorization!=self.approved or driver_sha256!=sha(__file__):
            raise Halt('Explicit exact-source execution authorization and reviewed driver hash required')
        if self.pair_only and (not self.reconciliation or not self.reconciliation_sha):
            raise Halt('Pair-only requires explicitly approved independent tag reconciliation receipt/hash')
        self.prepare()
        with self.clock.signals():
            try:
                self.acquire();self.prerequisites()
                if self.pair_only:self.retained_pair_preconditions()
                else:self.build();self.modes()
                self.create_pair();self.real_scrapes()
                assert self.seal()==self.source_seal and self.cmd('git','rev-parse','HEAD').stdout.strip()==self.approved and not self.cmd('git','status','--porcelain').stdout
                self.remaining();self.result['status']='PASS'
            except BaseException as error:
                self.record_primary(error,'owner');self.event('mandatory-failure',error_type=type(error).__name__,message=str(error))
            finally:
                try:
                    if self.start is not None:self.cleanup_all()
                except BaseException as error:self.result['cleanup_error']=type(error).__name__+': '+str(error);self.result['status']='FAILED'
                finally:
                    if self.lock:
                        try:
                            self.lock.release();self.result['lock_released']=self.start is not None
                            self.result['lock_never_acquired']=self.start is None
                        except BaseException as error:self.result['lock_released']=False;self.result['lock_error']=str(error)
                    if self.start is not None:
                        self.result.update(finished_utc=self.utc(),finished_monotonic=self.clock.monotonic(),total_seconds=self.clock.monotonic()-self.start)
                        if self.result['total_seconds']>=600 or any(r['status']=='UNVERIFIED' for r in self.result['cleanup']) or not self.shared_preserved or not self.result.get('lock_released'):
                            self.result['status']='FAILED'
                    self.save()
        return 0 if self.result['status']=='PASS' else 1


class measurement_lock:
    def __init__(self,path):self.path=path;self.stream=None;self.held=False
    def acquire(self):
        self.stream=open(self.path,'r+');fcntl.flock(self.stream,fcntl.LOCK_EX|fcntl.LOCK_NB);self.held=True
    def release(self):
        if self.stream:
            if self.held:fcntl.flock(self.stream,fcntl.LOCK_UN)
            self.stream.close();self.held=False


def validate_plan(plan,*,pair_only=False):
    frozen=json.loads((ROOT/'docs/evidence/m0-14-phase-b/phase-c-plan.json').read_text())
    for key in ('static_build','preflight','prometheus','isolated_source','network','target','deadlines','query_helpers'):
        assert plan[key]==frozen[key],('Frozen runtime plan differs',key)
    resources=dict(frozen['owned_resources'])
    if pair_only:resources['containers']='one source and one Prometheus container; historical modes are not executed'
    assert plan['owned_resources']==resources,'Scoped resource inventory differs'
    assert plan['total_window_seconds']==600 and plan['cleanup_reserve_seconds']==30
    assert plan['replacements']==plan['runtime_repairs']==0 and plan['modes']==list(MODES)
    assert plan['lock']=='/var/tmp/m014-native-measurement.lock'
    assert plan['samples']==[0,3100,0] and plan['prometheus']['image']==PROM
    assert plan['prometheus']['sample_limit']==3000 and plan['prometheus']['version']=='v3.16.0'
    assert plan['prometheus']['scrape_interval']=='60s' and plan['prometheus']['scrape_timeout']=='5s'
    assert plan['deadlines']==dict(build_seconds=120,initial_readiness_seconds=30,rejection_seconds=70,recovery_seconds=70,http_seconds=5,docker_command_seconds=15,cleanup_seconds=30,baseline_seconds=70)
    assert plan['target']==dict(scrapePool='applications',labels=samples.LABELS,scrapeUrl=samples.URL,lastError=samples.SAMPLE_LIMIT_ERROR)
    assert plan['network']==dict(driver='bridge',internal=True,published_ports=[],host_network=False)
    assert plan['orchestration_headroom_seconds']==10
    assert plan.get('execution_mode','full')==('pair-only' if pair_only else 'full'),'Explicit matching execution mode required'
    assert plan['baseline_helper']=='native_samples.baseline_observation'


def main(argv=None):
    parser=argparse.ArgumentParser(description=__doc__)
    sub=parser.add_subparsers(dest='operation',required=True)
    archive=sub.add_parser('verify-archive',help='Read-only; no Docker, build, load or process execution')
    archive.add_argument('--archive',type=pathlib.Path,required=True);archive.add_argument('--expected-binary-sha256',required=True);archive.add_argument('--expected-archive-sha256')
    inspect=sub.add_parser('inspect-cleanup',help='Independent read-only inspection; creates only a new receipt')
    inspect.add_argument('--attempt',type=pathlib.Path,required=True);inspect.add_argument('--output',type=pathlib.Path,required=True)
    for operation in ('execute','execute-pair'):
        run=sub.add_parser(operation,help='Requires separate exact-head/driver authorization')
        run.add_argument('--approved-commit',required=True);run.add_argument('--plan',type=pathlib.Path,required=True);run.add_argument('--output',type=pathlib.Path,required=True)
        run.add_argument('--authorize-execution-for',required=True);run.add_argument('--driver-sha256',required=True)
        if operation=='execute-pair':
            run.add_argument('--reconciliation-receipt',type=pathlib.Path,required=True);run.add_argument('--reconciliation-receipt-sha256',required=True)
    args=parser.parse_args(argv)
    if args.operation=='inspect-cleanup':
        from native_cleanup import inspect_attempt
        assert not args.output.exists(),'Never overwrite a historical receipt'
        value=inspect_attempt(args.attempt);atomic(args.output,value)
        return 0 if value['status']=='VERIFIED' else 1
    if args.operation=='verify-archive':
        if args.expected_archive_sha256:assert sha(args.archive)==args.expected_archive_sha256,'Historical archive hash differs'
        print(json.dumps(verify_archive(args.archive,args.expected_binary_sha256),indent=2));return 0
    pair=args.operation=='execute-pair'
    assert args.plan.resolve()==pathlib.Path(__file__).with_name('phase-c-pair-plan.json' if pair else 'phase-c-plan.json'),'Committed reviewed plan required'
    owner=Owner(args.approved_commit,args.plan,args.output,pair_only=pair,reconciliation=getattr(args,'reconciliation_receipt',None),reconciliation_sha=getattr(args,'reconciliation_receipt_sha256',None))
    return owner.execute(authorization=args.authorize_execution_for,driver_sha256=args.driver_sha256)

if __name__=='__main__':sys.exit(main())
