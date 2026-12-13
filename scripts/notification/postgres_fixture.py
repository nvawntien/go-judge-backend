#!/usr/bin/env python3
"""One invocation and lock/deadline for fixed owning fixtures; no inherited enrollment."""
from decimal import Decimal
import base64,contextlib,datetime,fcntl,hashlib,json,os,re,shutil,signal,socket,subprocess,sys,tempfile,time,uuid
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
TOTAL_SECONDS=300
CLEANUP_SECONDS=30
C06_PREP_SECONDS=40
C06_TEST_SECONDS=225
C06_POST_SECONDS=5
C06_HEAP_BYTES=32*1024*1024
C06_POSTGRES_IMAGE_ID='sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec'
GOOSE_330_SHA256='cce6e6371670f0654adc0ece407b81a22e53ba51e24e17a80ff7a0e25cda8548'
AUTH_DIRECTORY_CANDIDATE=Path('openspec/changes/integrate-notifications-core/contracts/auth-directory')
AUTH_DIRECTORY_TESTS=['TestAuthDirectoryCandidateSQLPopulationBounds','TestAuthDirectoryCandidateSQLConcurrentRecovery','TestAuthDirectoryCandidateSQLPrivilegeAndMinimization','TestAuthDirectoryCandidateSQLExpiryCapacityAndSigning','TestAuthDirectoryCandidateSQLCancellationAndCatalog']
class FixtureFailure(Exception):pass
class CommandFailure(FixtureFailure):
    def __init__(self,code,out,err):super().__init__('command exited '+str(code));self.code=code;self.out=out;self.err=err
class FixtureTimeout(FixtureFailure):pass

# Actual feature tests, never a fallback to Foundation coverage. Missing source
# is rejected before any engine/container access; owners supply their own tests.
POSTGRES_PACKAGE='./services/notification/internal/adapter/outbound/persistence/postgres'
REALTIME_PACKAGE='./services/notification/internal/adapter/inbound/http/handler/realtime'
KAFKA_PACKAGE='./services/notification/internal/adapter/inbound/kafka'
# Reuse the repository's pinned broker; never pull/build inside an enrolled run.
KAFKA_IMAGE='bitnamilegacy/kafka@sha256:aa0b2aee8c5610dd1d18d48b4f1df0dbe3267b5d4c338d36c9af9cbf0529c0b0'
COMBINED_TESTS={
 'problem':('./services/problem/internal/adapter/outbound/persistence/postgres',
            'TestReviewLifecycleSQLAuthenticatedBroker','review_broker_sql_test.go'),
 'notification':(POSTGRES_PACKAGE,'TestCommittedModerationBrokerDurability','moderation_committed_broker_live_test.go'),
}
EFFECT_TARGET_CANDIDATE='openspec/changes/archive/2026-12-13-add-notifications-core/contracts/effect-target-insert-guard.candidate.sql'
EMAIL_CANDIDATE=Path('openspec/changes/add-notification-email-delivery/contracts')
PLANS={
 'email-delivery':(POSTGRES_PACKAGE,[],{
  'TestReminderIntakeExactAliasesSQL':'reminder_intake_live_test.go',
  'TestOfficialEmailDeliverySQL':'email_delivery_official_live_test.go',
  'TestManagedDeliveryRoleSQL':'email_delivery_official_live_test.go'}),
 'problem-prefix':('./services/problem/internal/adapter/outbound/persistence/postgres',[],{
  'TestCommunityRuntimeSchemaPostgres':'community_runtime_schema_live_test.go'}),
 'email-candidate':(POSTGRES_PACKAGE,[],{
  'TestEmailCandidateSQLPostLockDeadline':'email_delivery_candidate_sql_test.go',
  'TestEmailCandidateSQLDurableInvariants':'email_delivery_campaign_sql_test.go'}),
 'auth-directory-candidate':('./services/auth/internal/adapter/outbound/persistence/postgres',[],{
  name:'moderator_directory_live_test.go' for name in AUTH_DIRECTORY_TESTS}),
 'inbox-realtime':(POSTGRES_PACKAGE,[],{
  'TestInboxRealtimeCommittedFlow':'inbox_realtime_live_test.go'}),
 'foundation-effect-startup':(POSTGRES_PACKAGE,[],{'TestEffectTargetGuardStartupACL':'managed_test.go'}),
 'foundation-effect-baseline':(POSTGRES_PACKAGE,[],{'TestFoundationEffectTargetBaselineAmbiguityReproduction':'effect_target_baseline_reproduction_test.go'}),
 'foundation-effect-repair':(POSTGRES_PACKAGE,[],{
  'TestFoundationEffectTargetInsertCandidate':'effect_target_insert_candidate_test.go',
  'TestFoundationEffectTargetInsertConcurrencyCandidate':'effect_target_insert_candidate_test.go',
  'TestFoundationEffectTargetGuardPermissionsCandidate':'effect_target_insert_candidate_test.go',
  'TestEffectTargetGuardStartupACL':'managed_test.go'}),
 'foundation':(POSTGRES_PACKAGE,[],{
  'TestFoundationSchemaInvariants':'schema_test.go',
  'TestFoundationInvariantBindings':'invariants_test.go',
  'TestFoundationEffectOrigins':'invariants_test.go'}),
 'managed':(POSTGRES_PACKAGE,[],{'TestManagedRuntimeRoleSQL':'managed_live_test.go'}),
 'inbox':(POSTGRES_PACKAGE,[],{
  'TestInboxSnapshotConsistency':'inbox_live_test.go',
  'TestReadRetryAfterMutation':'inbox_read_live_test.go'}),
 'coordination':(POSTGRES_PACKAGE,[],{
  'TestDigestNumberedPrefixFanoutSQL':'digest_fanout_live_test.go',
  'TestCoordinationRuntimePrivilegesSQL':'digest_fanout_live_test.go',
  'TestModerationSQLAtomicity':'moderation_live_test.go',
  'TestModerationSQLReplayAndConflict':'moderation_live_test.go',
  'TestModerationSQLPrivacy':'moderation_live_test.go',
  'TestManagedRuntimeRoleSQL':'managed_live_test.go'}),
 'moderation':(POSTGRES_PACKAGE,[],{
  'TestModerationSQLAtomicity':'moderation_live_test.go',
  'TestModerationSQLReplayAndConflict':'moderation_live_test.go',
  'TestModerationSQLPrivacy':'moderation_live_test.go'}),
 'moderation-kafka':(KAFKA_PACKAGE,[],{
  'TestModerationKafkaRebalanceReplayAndHold':'moderation_broker_live_test.go'}),
 'realtime-revision':(POSTGRES_PACKAGE,[],{
  'TestRevisionLiveSnapshotIsolation':'revision_acceptance_live_test.go',
  'TestRevisionLiveCommittedPolling':'revision_acceptance_live_test.go',
  'TestRevisionLiveVisibilityAndAuthorization':'revision_acceptance_live_test.go',
  'TestRevisionLiveCanceledSnapshotReleasesConnection':'revision_acceptance_live_test.go'}),
 'realtime-performance':(REALTIME_PACKAGE,['-tags=notification_fixture'],{
  'TestRealtimePerformanceAcceptance':'central_performance_fixture_test.go'}),
 'realtime':(REALTIME_PACKAGE,['-tags=notification_fixture'],{
  'TestRealtimeReplicaAcceptance':'central_live_fixture_test.go'}),
}
def resolve_plan(root, name):
    if name=='moderation-combined':
        files=[]
        for package,test,filename in COMBINED_TESTS.values():
            path=root/package/filename
            if not path.is_file() or not re.search(r'^func '+test+r'\(',path.read_text(),re.M):
                raise FixtureFailure('Missing exact paired owning fixture selector: '+test)
            files.append(path)
        return tuple(v[0] for v in COMBINED_TESTS.values()),[],[v[1] for v in COMBINED_TESTS.values()],files
    if name not in PLANS:raise FixtureFailure('No registered '+name+' SQL test source; ask central to register actual owner tests, never substitute Foundation probes')
    package,flags,groups=PLANS[name]
    files=[]
    for test,file in groups.items():
        path=root/package/file
        if not path.is_file() or not re.search(r'^func '+test+r'\(',path.read_text(),re.M):raise FixtureFailure('Missing actual '+name+' test source: '+test)
        files.append(path)
    if name=='realtime':
        helper=root/package/'replica_live_fixture_test.go'
        if not helper.is_file() or 'func runC04OwningReplicaFixture(' not in helper.read_text():raise FixtureFailure('Missing actual member C04 helper; adopt registration on the owning Realtime branch')
        files.extend([helper,root/package/'replica_live_transport_test.go'])
        if not all(p.is_file() for p in files):raise FixtureFailure('Incomplete Realtime fixture sources')
    if name=='realtime-performance':
        for filename,function in [('performance_live_fixture_test.go','runC06OwningRealtimePerformanceFixture'),('performance_measurement_test.go','summarizeC06'),('replica_live_fixture_test.go','validateC04Enrollment'),('replica_live_transport_test.go','startC04HTTP')]:
            path=root/package/filename
            if not path.is_file() or not re.search(r'^func '+function+r'\(',path.read_text(),re.M):raise FixtureFailure('Missing actual C06 member helper: '+filename)
            files.append(path)
    return package,flags,list(groups),files

def c06_enrollment(root, env):
    auth=env.get('NOTIFICATION_C06_MEASUREMENT_AUTH_REF')
    if env.get('NOTIFICATION_C06_MEASUREMENT_ALLOW')!='1' or not auth or auth!=env.get('NOTIFICATION_RESOURCE_AUTH_REF'):
        raise FixtureFailure('C06 needs separate explicit measurement authority, not standing fixture permission')
    ledger=json.loads((root/'docs/architecture/notification/ledger.json').read_text())
    foundation=ledger['foundation']
    child=json.loads((root/'docs/architecture/notification/children/add-notification-realtime.json').read_text())
    c05=child['tasks']['C05']
    if foundation.get('published') is not True or not re.fullmatch('[0-9a-f]{40}',foundation.get('ready_commit') or ''):
        raise FixtureFailure('C06 execution requires genuine published F-READY')
    if c05.get('status')!='complete' or not c05.get('evidence'):
        raise FixtureFailure('C06 execution requires actual accepted C05 evidence')
    # Full receipt/dependency/approval consistency is checked by existing validate-lifecycle.py
    # before Docker; these booleans alone never establish remote approval or readiness.
    return foundation['ready_commit']

def go_duration_ns(value):
    parts=re.findall(r'(\d+(?:\.\d+)?)(ns|us|µs|μs|ms|s|m|h)',value)
    if not parts or ''.join(a+b for a,b in parts)!=value:raise FixtureFailure('Invalid C06 duration evidence')
    scale={'ns':1,'us':1000,'µs':1000,'μs':1000,'ms':1000000,'s':1000000000,'m':60000000000,'h':3600000000000}
    result=sum((Decimal(a)*scale[b] for a,b in parts),Decimal(0))
    if result!=int(result):raise FixtureFailure('Nonintegral C06 nanosecond evidence')
    return int(result)

def c06_observations(log):
    rows=re.findall(r'C06 sample owner=(\d+) tab=(\d+) round=(\d+) version=(\d+) status=(\S+) latency=(\S+) commit_ack=(\S+)',log)
    expected={(o,t,r) for o in range(2) for t in range(3) for r in range(10)}
    seen=set();latencies=[];acks={}
    for o,t,r,v,status,latency,ack in rows:
        o,t,r,v=map(int,(o,t,r,v));identity=(o,t,r)
        if identity not in expected or identity in seen or status!='received' or v!=[100,1000][o]+r+1:raise FixtureFailure('C06 missing/conflicting/nonmatching sample')
        seen.add(identity);latencies.append(go_duration_ns(latency));a=go_duration_ns(ack)
        if (o,r) in acks and acks[o,r]!=a:raise FixtureFailure('C06 owner/round commit evidence differs across tabs')
        acks[o,r]=a
    if seen!=expected or len(acks)!=20:raise FixtureFailure('C06 requires all60 samples/20 owner-round commits')
    p95=sorted(latencies)[56]
    summaries=re.findall(r'C06 nearest-rank expected=60 received=60 timed_out=0 round_cut_short=0 missing=0 failed=0 over_target=(\d+) p95=(\S+) max_observed=(\S+)',log)
    if len(summaries)!=1 or int(summaries[0][0])!=sum(n>10000000000 for n in latencies) or go_duration_ns(summaries[0][1])!=p95 or p95>10000000000 or go_duration_ns(summaries[0][2])!=max(latencies):raise FixtureFailure('C06 latency evidence incomplete or above p95 bound')
    polls=[]
    pattern=r'C06 node=(\d+) owners=2 tabs_per_owner=3 duration=(\S+) polls=(\d+) pgx_queries=(\d+) poll_duration_total=(\S+) max_batch=(\d+) peak_poll_reads=(\d+) peak_query_connections=(\d+) pool_total=(\d+) pool_acquired=(\d+)'
    for row in re.findall(pattern,log):
        node,duration,count,queries,total,batch,reads,peak,connections,acquired=row
        node,count,queries,batch,reads,peak,connections,acquired=map(int,(node,count,queries,batch,reads,peak,connections,acquired))
        ns=go_duration_ns(duration);poll_ns=go_duration_ns(total)
        if node not in (0,1) or ns<=0 or count<1 or queries<1 or count>ns//2000000000+2 or batch>2 or reads>1 or peak>4 or connections>4 or acquired>connections:raise FixtureFailure('C06 polling/pool evidence exceeds default bounds')
        polls.append({'node':node,'polls':count,'pgx_queries':queries,'elapsed_ns':ns,'polls_per_second':count*1000000000/ns,'poll_total_ns':poll_ns,'poll_mean_ns':poll_ns/count,'max_batch':batch,'peak_poll_reads':reads,'peak_query_connections':peak,'pool_total':connections,'pool_acquired':acquired})
    if len(polls)!=2 or {p['node'] for p in polls}!={0,1}:raise FixtureFailure('C06 needs separate evidence for both replicas')
    heaps=re.findall(r'C06 in-process Go heap sampled at load boundaries: baseline=(\d+) peak=(\d+) growth=(\d+) budget=(\d+)',log)
    if len(heaps)!=1:raise FixtureFailure('C06 load heap evidence missing')
    baseline,peak,growth,budget=map(int,heaps[0])
    if budget!=C06_HEAP_BYTES or growth!=max(peak,baseline)-baseline or growth>budget:raise FixtureFailure('C06 sampled heap threshold failed')
    memory=re.findall(r'C06 process_memory heap_baseline=(\d+) heap_peak_sampled=(\d+) heap_drain=(\d+) rss_baseline=(\d+) rss_peak_sampled=(\d+) rss_kernel_hwm=(\d+) sampler_interval=100ms',log)
    if len(memory)!=1:raise FixtureFailure('C06 process RSS/drain evidence missing')
    hb,hp,hd,rb,rp,rh=map(int,memory[0])
    if hp<hb or rb<=0 or rp<rb or rh<rp:raise FixtureFailure('C06 process memory evidence inconsistent')
    if 'C06 wrapper_cleanup_checked=true backend_segment_only=true browser_nfr_p05_accepted=false' not in log:raise FixtureFailure('C06 wrapper cleanup/measurement boundary evidence missing')
    process=re.findall(r'C06 process pid=(\d+)',log)
    listeners=re.findall(r'C06 listener node=([01]) address=127\.0\.0\.1:(\d+)',log)
    if len(process)!=1 or int(process[0])<=0 or len(listeners)!=2 or {int(n) for n,p in listeners}!={0,1} or len({p for n,p in listeners})!=2 or any(not 0<int(p)<65536 for n,p in listeners):raise FixtureFailure('C06 process/listener identity evidence incomplete')
    return {'process_pid':int(process[0]),'listener_ports':{n:int(p) for n,p in listeners},'backend_segment_only':True,'browser_nfr_p05_accepted':False,'samples':60,'owner_round_commits':20,'p95_ns':p95,'maximum_ns':max(latencies),'polling':polls,'load_heap_baseline':baseline,'load_heap_peak':peak,'load_heap_growth':growth,'load_heap_budget':budget,'process_heap_baseline':hb,'process_heap_peak_sampled':hp,'process_heap_drain':hd,'process_rss_baseline':rb,'process_rss_peak_sampled':rp,'process_rss_kernel_hwm':rh}

def local_broker_port():
    # Race with a foreign binder is a failed invocation, never a retry or remote fallback.
    with socket.socket() as listener:
        listener.bind(('127.0.0.1',0));return str(listener.getsockname()[1])

def utc():return datetime.datetime.now(datetime.timezone.utc).isoformat().replace('+00:00','Z')
class Runner:
    def __call__(self,args,*,timeout,env,cwd,input=None):
        process=subprocess.Popen(args,cwd=cwd,env=env,stdin=subprocess.PIPE if input is not None else subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True,encoding='utf-8',errors='replace',start_new_session=True)
        # Termination/drain/join share the supplied command envelope; they never
        # consume an extra timeout beyond the supervisor's cleanup reservation.
        drain_budget=min(2,timeout/10);join_budget=min(1,timeout/10)
        try:out,err=process.communicate(input,timeout=timeout-drain_budget-join_budget)
        except subprocess.TimeoutExpired as initial:
            with contextlib.suppress(ProcessLookupError):os.killpg(process.pid,signal.SIGKILL)
            # Drain both pipes and join the killed process. communicate returns the
            # entire captured stream, including the prefix from the timed-out call.
            # An escaped descendant retaining a pipe cannot consume cleanup time.
            confirmed=True
            try:out,err=process.communicate(timeout=drain_budget)
            except subprocess.TimeoutExpired as drained:
                confirmed=False
                out=drained.output if drained.output is not None else initial.output
                err=drained.stderr if drained.stderr is not None else initial.stderr
                process.stdout.close();process.stderr.close()
                try:process.wait(timeout=join_budget)
                except subprocess.TimeoutExpired:
                    # Keep available evidence even if the killed leader failed to join.
                    failure=subprocess.TimeoutExpired(args,timeout,output=out,stderr=err)
                    if env.get('SLICE') in ('email-candidate','moderation-combined'):failure.process_cleanup_verified=False
                    raise failure from None
            failure=subprocess.TimeoutExpired(args,timeout,output=out,stderr=err)
            if env.get('SLICE') in ('email-candidate','moderation-combined'):failure.process_cleanup_verified=confirmed
            raise failure from None
        except BaseException as failure:
            with contextlib.suppress(ProcessLookupError):os.killpg(process.pid,signal.SIGKILL)
            if env.get('SLICE') in ('email-candidate','moderation-combined'):
                failure.process_cleanup_verified=False
                try:
                    with contextlib.suppress(subprocess.TimeoutExpired):process.wait(timeout=join_budget)
                finally:process.stdout.close();process.stderr.close()
            else:process.wait()
            raise
        if process.returncode:raise CommandFailure(process.returncode,out,err)
        return out

def stage_event_assets(root, target, inventory):
    """Copy only regular event files from the sealed tree, never ignored tooling."""
    prefix=Path('docs/architecture/contracts/events')
    target.mkdir(mode=0o750)
    target.chmod(0o750)
    hashes={}
    for entry in inventory.rstrip('\0').split('\0'):
        meta,sep,name=entry.partition('\t')
        if not sep or not re.fullmatch(r'100(644|755) blob [0-9a-f]{40}',meta):
            raise FixtureFailure('Expected regular committed event assets')
        path=Path(name)
        if not path.is_relative_to(prefix) or '..' in path.parts or path.as_posix()!=name:
            raise FixtureFailure('Invalid event inventory path')
        src=root/path
        if src.resolve()!=src or not src.is_file():
            raise FixtureFailure('Expected exact event source path')
        data=src.read_bytes()
        # Match the Git object ID before recording the fixture SHA-256.
        if hashlib.sha1(b'blob '+str(len(data)).encode()+b'\0'+data,usedforsecurity=False).hexdigest()!=meta.split()[-1]:
            raise FixtureFailure('Event bytes differ from sealed tree')
        dest=target/path.relative_to(prefix)
        for parent in reversed(dest.parents):
            if parent!=target and parent.is_relative_to(target):
                parent.mkdir(exist_ok=True)
                parent.chmod(0o750)
        dest.write_bytes(data)
        dest.chmod(0o640)
        hashes[name]=hashlib.sha256(data).hexdigest()
    if not all((target/name).is_file() for name in ('registry.json','envelope.schema.json')):
        raise FixtureFailure('Missing event registry or envelope')
    return hashes

class Supervisor:
    def __init__(self,env,*,runner=None,clock=time.monotonic,root=ROOT,state=None,lock_path=None):
        self.env=dict(env);self.runner=runner or Runner();self.clock=clock;self.root=root;self.state=state;self.lock_path=lock_path or Path(tempfile.gettempdir())/'astracode-owning-postgres-fixtures.lock'
        self.performance=False;self.phase='prepare';self.post_deadline=None;self.started=None;self.requested=False;self.created=False;self.name='astracode-notification-'+uuid.uuid4().hex;self.kafka_name=self.name+'-kafka';self.token=uuid.uuid4().hex;self.combined=False
        self.receipt={'fixture_name':self.name,'owner_token':self.token,'fixture_result':'not_started','cleanup_verified':None,'resource_observation':None,'commands':[]}
    def retain_diagnostics(self,label,row,out,err,env,reason):
        # Keep ALL available bounded-command output, not just its tail. A timeout
        # is incomplete measurement evidence even if all60 sample lines arrived.
        def text(value):return value.decode('utf-8',errors='replace') if isinstance(value,bytes) else (value or '')
        details='--- stdout ---\n'+text(out)+'\n--- stderr ---\n'+text(err)
        secrets={v for k,v in env.items() if v and any(part in k.upper() for part in ('PASSWORD','SECRET','TOKEN'))}
        if self.env.get('SLICE') in ('email-candidate','email-delivery') or self.combined:secrets.update(getattr(self,'email_redactions',[]))
        secrets=sorted(secrets,key=len,reverse=True)
        for value in secrets:details=details.replace(value,'[redacted]')
        path=self.state/(label+'.'+reason+'.log');data=details.encode('utf-8');path.write_bytes(data)
        row['diagnostics']={'path':path.name,'sha256':hashlib.sha256(data).hexdigest(),'bytes':len(data),'capture':'all_available_output','stdout_available':out is not None,'stderr_available':err is not None}
        if self.env.get('SLICE')=='email-candidate':row['diagnostics']['evidence_status']='incomplete'
        if self.performance and label=='TestRealtimePerformanceAcceptance':
            self.receipt['c06_measurement_evidence']={'status':'incomplete','reason':reason,'diagnostics':row['diagnostics'],'captured_sample_records':len(re.findall(r'C06 sample owner=',details))}
    def email_process_cleanup(self,row,verified):
        if self.env.get('SLICE') in ('email-candidate','moderation-combined'):
            row['process_cleanup_verified']=verified
            self.receipt['process_cleanup_verified']=self.receipt.get('process_cleanup_verified',True) and verified
    def command(self,label,args,*,env=None,input=None,cleanup=False,limit=60):
        end=min(self.deadline,getattr(self,'cleanup_step_deadline',self.deadline)) if cleanup else self.deadline-CLEANUP_SECONDS
        if self.performance and not cleanup:
            if self.phase=='prepare':end=min(end,self.started+C06_PREP_SECONDS)
            elif self.phase=='post':end=min(end,self.post_deadline)
        remaining=end-self.clock()
        if remaining<=0:raise FixtureTimeout('no '+('cleanup' if cleanup else 'work')+' budget remains')
        start=self.clock();row={'stage':label,'result':'running'};self.receipt['commands'].append(row)
        try:
            value=self.runner(args,timeout=min(limit,remaining),env=env or self.env,cwd=self.root,input=input)
            row['result']='passed';return value
        except CommandFailure as err:
            row.update(result='failed',exit_code=err.code)
            self.retain_diagnostics(label,row,err.out,err.err,env or self.env,'failure')
            self.email_process_cleanup(row,True)
            raise
        except subprocess.TimeoutExpired as err:
            row['result']='timed_out'
            self.retain_diagnostics(label,row,err.output,err.stderr,env or self.env,'timeout')
            self.email_process_cleanup(row,getattr(err,'process_cleanup_verified',False))
            raise FixtureTimeout(label+' timed out') from err
        except BaseException as err:
            row['result']='failed'
            self.email_process_cleanup(row,getattr(err,'process_cleanup_verified',False))
            raise
        finally:row['elapsed_seconds']=round(self.clock()-start,6)
    def docker(self,label,*args,**kwargs):return self.command(label,['docker','--context','default',*args],**kwargs)
    def inspect(self,label,*,cleanup=False):
        text=self.docker(label,'container','ls','--all','--no-trunc','--filter','name=^/'+self.name+'$','--format','{{json .}}',cleanup=cleanup,limit=5)
        rows=[json.loads(line) for line in text.splitlines() if line.strip()]
        if not rows:return None
        return json.loads(self.docker(label+'_detail','inspect',self.name,cleanup=cleanup,limit=5))[0]
    def inspect_named(self,label,name,*,cleanup=False,limit=5):
        text=self.docker(label,'container','ls','--all','--no-trunc','--filter','name=^/'+name+'$','--format','{{json .}}',cleanup=cleanup,limit=limit)
        rows=[json.loads(line) for line in text.splitlines() if line.strip()]
        if not rows:return None
        if len(rows)!=1:raise FixtureFailure('unexpected fixture container observation count')
        return json.loads(self.docker(label+'_detail','inspect',name,cleanup=cleanup,limit=limit))[0]
    def cleanup_named(self,label,name,*,requested,created,source):
        if not requested:return True,'no_container_requested'
        try:
            found=self.inspect_named(label+'_inspect',name,cleanup=True,limit=2)
            if found is None:return (True,'absent_after_confirmed_creation') if created else (False,'create_response_uncertain_absence_not_proof')
            labels=found['Config'].get('Labels',{})
            if labels.get('astracode.notification.owner')!=self.token or labels.get('astracode.notification.fixture')!=source:
                return False,'foreign_identity_not_removed'
            identity=found.get('Id','')
            if not re.fullmatch(r'[0-9a-f]{64}',identity):return False,'container_identity_unverified'
            self.docker(label+'_remove','rm','-f',identity,cleanup=True,limit=4)
            absent=self.inspect_named(label+'_verify',name,cleanup=True,limit=2) is None
            return absent,'removed_and_absence_verified' if absent else 'still_present'
        except BaseException as err:return False,'cleanup_failed:'+type(err).__name__
    def cleanup(self):
        if self.combined:
            self.cleanup_step_deadline=min(self.deadline,self.clock()+12)
            kafka_ok,kafka_result=self.cleanup_named('cleanup_kafka',self.kafka_name,requested=getattr(self,'kafka_requested',False),created=getattr(self,'kafka_created',False),source=self.receipt.get('source_sha'))
            self.cleanup_step_deadline=min(self.deadline,self.clock()+12)
            pg_ok,pg_result=self.cleanup_named('cleanup_postgres',self.name,requested=self.requested,created=self.created,source=self.receipt.get('source_sha'))
            del self.cleanup_step_deadline
            census=True
            if self.requested or getattr(self,'kafka_requested',False):
                try:
                    observed=self.docker('cleanup_paired_census','ps','--all','--filter','label=astracode.notification.owner='+self.token,'--filter','label=astracode.notification.fixture='+self.receipt.get('source_sha',''),'--format','{{.ID}}',cleanup=True,limit=4)
                    census=not observed.strip()
                except BaseException:census=False
            self.receipt.update(cleanup_verified=pg_ok and kafka_ok and census,cleanup_result='paired',cleanup_proofs={'postgres':pg_result,'kafka':kafka_result,'owner_source_census_empty':census})
            work=getattr(self,'kafka_work',None)
            if work is not None and pg_ok and kafka_ok:
                try:
                    if work.is_symlink() or work.parent!=self.state or not work.is_dir():raise FixtureFailure('unexpected Kafka fixture work path')
                    shutil.rmtree(work)
                    self.receipt['kafka_temp_cleanup_verified']=not work.exists()
                except BaseException as err:self.receipt.update(kafka_temp_cleanup_verified=False,kafka_temp_cleanup_result=type(err).__name__)
            else:self.receipt['kafka_temp_cleanup_verified']=False
            return
        if not self.requested:self.receipt.update(cleanup_verified=True,cleanup_result='no_container_request');return
        try:
            found=self.inspect('cleanup_inspect',cleanup=True)
            if found is None:
                self.receipt.update(cleanup_verified=bool(self.created),cleanup_result='absent' if self.created else 'create_response_uncertain_absence_not_proof');return
            labels=found['Config'].get('Labels',{})
            if labels.get('astracode.notification.owner')!=self.token or labels.get('astracode.notification.fixture')!=self.receipt.get('source_sha'):
                self.receipt.update(cleanup_verified=False,cleanup_result='foreign_identity_not_removed');return
            self.docker('cleanup_remove','rm','-f',self.name,cleanup=True,limit=10)
            absent=self.inspect('cleanup_verify',cleanup=True) is None
            self.receipt.update(cleanup_verified=absent,cleanup_result='removed_and_absence_verified' if absent else 'still_present')
        except BaseException as err:self.receipt.update(cleanup_verified=False,cleanup_result='cleanup_failed:'+type(err).__name__)
    def problem_prefix(self, port, source, owner_password, runtime_password):
        database = 'problem_db'
        self.docker('problem_database', 'exec', self.name, 'createdb', '-U', 'postgres', database, limit=5)
        sql = ('exec', '-i', self.name, 'psql', '-X', '-v', 'ON_ERROR_STOP=1', '-U', 'postgres', '-d', database)
        identity_env = dict(self.env, PROBLEM_PREFIX_TEST_OWNER_PASSWORD=owner_password,
                            PROBLEM_PREFIX_TEST_PASSWORD=runtime_password)
        # Docker resolves the key-only env arguments from the parent's private env.
        self.docker('problem_identities', 'exec', '-e', 'PROBLEM_PREFIX_TEST_PASSWORD',
                    '-e', 'PROBLEM_PREFIX_TEST_OWNER_PASSWORD', *sql[1:],
                    '-v', 'marker=astra-problem-prefix:'+source, env=identity_env, input=r"""
\getenv pw PROBLEM_PREFIX_TEST_PASSWORD
\getenv owner_pw PROBLEM_PREFIX_TEST_OWNER_PASSWORD
CREATE ROLE problem_owner NOLOGIN;
CREATE ROLE problem_runtime NOLOGIN;
CREATE ROLE problem_fixture LOGIN INHERIT PASSWORD :'owner_pw' IN ROLE problem_owner;
CREATE ROLE problem_service LOGIN INHERIT PASSWORD :'pw' IN ROLE problem_runtime;
CREATE ROLE astra_fencer NOLOGIN;
REVOKE ALL ON DATABASE problem_db FROM PUBLIC;
GRANT CONNECT ON DATABASE problem_db TO problem_runtime,problem_owner;
COMMENT ON DATABASE problem_db IS :'marker';
""", limit=5)
        self.docker('problem_managed_control', *sql, '-v', 'owner=problem_owner', '-v', 'runtime=problem_runtime',
                    input=(self.root/'infra/postgres/managed/owner.sql').read_text(), limit=10)
        owner_env = dict(self.env, PGPASSWORD=owner_password, PGOPTIONS='-c role=problem_owner')
        dsn = 'host=127.0.0.1 port='+port+' user=postgres dbname=problem_db sslmode=disable connect_timeout=2'
        goose = [str(self.state/'goose'), '-dir', 'services/problem/migrations', 'postgres', dsn]
        def migrate(label, *args):
            log = self.command(label, goose+list(args), env=owner_env, limit=30)
            (self.state/(label+'.log')).write_text(log)
        def query(label, statement):
            return self.docker(label, *sql, '-qAt', '-c', statement, limit=5).strip()
        def snapshot(label):
            log = self.docker(label, 'exec', self.name, 'pg_dump', '-U', 'postgres', '-d', database, '--no-owner', '--no-privileges', limit=10)
            return hashlib.sha256(log.encode()).hexdigest()

        migrate('problem_released_prefix', 'up-to', '2')
        history = "SELECT string_agg(version_id::text,',' ORDER BY id) FROM public.goose_db_version WHERE is_applied"
        if query('problem_v2_history', history) != '0,1,2':raise FixtureFailure('Released Problem history mismatch')
        self.docker('problem_v2_grants', *sql, '-c', 'SELECT astra_control.allow_runtime()', limit=5)
        test_binary = self.state/'tests'
        fixture_binary = '/tmp/astra-problem-prefix.test'
        expected_test_sha = hashlib.sha256(test_binary.read_bytes()).hexdigest()
        self.docker('problem_copy_test', 'cp', str(test_binary), self.name+':'+fixture_binary, limit=15)
        self.docker('problem_set_test_mode', 'exec', self.name, 'chmod', '0555', fixture_binary, limit=5)
        observed_test = self.docker('problem_verify_test', 'exec', '--user', 'postgres', self.name,
                                    'sha256sum', fixture_binary, limit=5).split()
        if observed_test != [expected_test_sha, fixture_binary]:
            raise FixtureFailure('Problem fixture test binary differs from compiled source')
        self.receipt['problem_test_binary_sha256'] = expected_test_sha

        # Goose uses the host-published port. The identity tests must use the
        # server's own loopback, inside the already enrolled container.
        test_env = dict(identity_env, PROBLEM_PREFIX_FIXTURE_ALLOW='1',
                        PROBLEM_PREFIX_TEST_PORT='5432', PROBLEM_PREFIX_TEST_SOURCE=source)
        test_keys = ('PROBLEM_PREFIX_FIXTURE_ALLOW', 'PROBLEM_PREFIX_TEST_OWNER_PASSWORD',
                     'PROBLEM_PREFIX_TEST_PORT', 'PROBLEM_PREFIX_TEST_PASSWORD',
                     'PROBLEM_PREFIX_TEST_SOURCE', 'ASTRACODE_COMMUNITY_RUNTIME_SCHEMA_STAGE')
        exec_env = [arg for key in test_keys for arg in ('-e', key)]
        test_args = ['exec', '--user', 'postgres', *exec_env, self.name, fixture_binary,
                     '-test.run', '^TestCommunityRuntimeSchemaPostgres$', '-test.v', '-test.timeout=20s']
        def stage(name):
            text = self.docker('problem_prefix_'+name, *test_args,
                               env=dict(test_env, ASTRACODE_COMMUNITY_RUNTIME_SCHEMA_STAGE=name), limit=25)
            (self.state/('problem-prefix-'+name+'.log')).write_text(text)
            if '--- SKIP' in text or '--- PASS: TestCommunityRuntimeSchemaPostgres ' not in text:
                raise FixtureFailure('Problem prefix stage did not execute')
            return text
        seed_fingerprint = stage('seed-v2')
        migrate('problem_pre_backfill', 'up-to', '6')
        query('problem_ambiguous_seed', "UPDATE public.problems SET is_hidden=NULL WHERE id=900000071")
        before = snapshot('problem_ambiguous_before')
        try:
            migrate('problem_ambiguous_up', 'up-to', '7')
        except CommandFailure as err:
            if 'ambiguous canonical Problem identity, track or visibility; stop without normalization' not in err.out+err.err:
                raise FixtureFailure('Unexpected Problem backfill failure') from err
        else:raise FixtureFailure('Ambiguous Problem row was accepted')
        after = snapshot('problem_ambiguous_after')
        if before != after or query('problem_rollback_history', history) != '0,1,2,3,4,5,6':
            raise FixtureFailure('Failed Problem migration changed data, schema or ledger')
        self.receipt.update(problem_failed_migration_atomic=True, problem_failed_snapshot_sha256=before)
        rejected_fingerprint = stage('rolled-back-v6')
        query('problem_repair_synthetic_row', "UPDATE public.problems SET is_hidden=false WHERE id=900000071")
        migrate('problem_retained_upgrade', 'up-to', '8')
        before = snapshot('problem_v8_before_repeat')
        migrate('problem_repeat_upgrade', 'up-to', '8')
        if before != snapshot('problem_v8_after_repeat') or query('problem_v8_history', history) != '0,1,2,3,4,5,6,7,8':
            raise FixtureFailure('Problem repeat migration changed schema/data or ledger')
        self.receipt.update(problem_repeat_migration_atomic=True, problem_prefix_snapshot_sha256=before)
        self.docker('problem_v8_grants', *sql, '-c', 'SELECT astra_control.allow_runtime()', limit=5)
        verified = stage('verify-v8')
        def fingerprint(log, label):
            matches = re.findall(label+r' ([0-9a-f]{32})',log)
            if len(matches)!=1:raise FixtureFailure('Problem prefix fingerprint is missing or ambiguous')
            return matches[0]
        label = 'legacy source fingerprint'
        if len({fingerprint(log,label) for log in (seed_fingerprint,rejected_fingerprint,verified)})!=1:
            raise FixtureFailure('Problem migration changed retained canonical source')
        self.receipt.update(problem_legacy_source_fingerprint=fingerprint(verified,label),
                            problem_publication_fingerprint=fingerprint(verified,'retained publication fingerprint'))

    def run_moderation_combined(self):
        env=self.env
        auth=env.get('NOTIFICATION_RESOURCE_AUTH_REF')
        if env.get('NOTIFICATION_FIXTURE_ALLOW')!='1' or not auth:
            raise FixtureFailure('Existing disposable-resource authorization and reference required')
        if env.get('PROBLEM_MODERATION_COMBINED_ALLOW')!='1' or env.get('PROBLEM_MODERATION_COMBINED_RESOURCE_AUTH_REF')!=auth:
            raise FixtureFailure('Separate exact-source paired Problem/Notification resource authorization required')
        if env.get('PROBLEM_MODERATION_COMBINED_SOURCE_SHA') is None:
            raise FixtureFailure('Exact committed paired-fixture source SHA required')
        sealed_artifacts={
            'problem-postgres.test':'PROBLEM_MODERATION_COMBINED_PROBLEM_TEST_SHA256',
            'notification-postgres.test':'PROBLEM_MODERATION_COMBINED_NOTIFICATION_TEST_SHA256',
            'problem-service':'PROBLEM_MODERATION_COMBINED_PROBLEM_BINARY_SHA256',
        }
        if any(not isinstance(env.get(key),str) or not re.fullmatch(r'[0-9a-f]{64}',env[key])
               for key in sealed_artifacts.values()):
            raise FixtureFailure('Three externally sealed paired artifact SHA-256 values are required')
        if any(k in env for k in ('NOTIFICATION_FIXTURE_ENROLLED','NOTIFICATION_FIXTURE_STATE')):
            raise FixtureFailure('Inherited fixture enrollment/state is forbidden')
        if env.get('DOCKER_HOST') or env.get('DOCKER_TLS_VERIFY'):
            raise FixtureFailure('Only the local default Docker engine is allowed')
        if env.get('GOPROXY')!='off' or env.get('GOSUMDB')!='off':
            raise FixtureFailure('Paired fixture requires prefetched offline Go dependencies')
        resolve_plan(self.root,'moderation-combined')
        problem_migrations=sorted((self.root/'services/problem/migrations').glob('*.sql'))
        if [p.name[:5] for p in problem_migrations]!=[f'{i:05}' for i in range(1,10)]:
            raise FixtureFailure('Exact owning Problem migration prefix 1–9 is unavailable')
        notification_migrations=sorted((self.root/'services/notification/migrations').glob('*.sql'))
        if [p.name[:5] for p in notification_migrations]!=['00001','00002','00003','00004','00005'] or notification_migrations[-1].name!='00005_email_delivery.sql':
            raise FixtureFailure('Owning Notification migrations are unavailable')
        goose_source=env.get('PROBLEM_MODERATION_COMBINED_GOOSE')
        if not goose_source:
            raise FixtureFailure('Provide the already-prefetched official Goose v3.30.0 binary; downloads are disabled')
        goose_source=Path(goose_source)
        goose_digest=GOOSE_330_SHA256
        if not goose_source.is_absolute() or goose_source.is_symlink() or not goose_source.is_file() or hashlib.sha256(goose_source.read_bytes()).hexdigest()!=goose_digest:
            raise FixtureFailure('Prefetched Goose binary does not match the official v3.30.0 checksum')
        self.combined=True
        self.started=self.clock();self.deadline=self.started+TOTAL_SECONDS
        self.state=self.state or Path(tempfile.mkdtemp(prefix='astracode-notification-paired.'))
        self.state.mkdir(parents=True,exist_ok=True)
        self.kafka_work=self.state/'paired-kafka-work'
        if self.kafka_work.exists() or self.kafka_work.is_symlink():raise FixtureFailure('Paired Kafka work path already exists')
        self.kafka_work.mkdir(mode=0o700)
        artifact_dir=self.kafka_work/'artifacts';artifact_dir.mkdir(mode=0o750)
        input_dir=self.kafka_work/'input';input_dir.mkdir(mode=0o700)
        goose_copy=self.kafka_work/'goose';shutil.copyfile(goose_source,goose_copy);os.chmod(goose_copy,0o755)
        self.receipt.update(fixture_names={'postgres':self.name,'kafka':self.kafka_name},test_groups=[v[1] for v in COMBINED_TESTS.values()],slice='moderation-combined',selection='fixed-problem-producer-then-notification-consumer',
            started_at=utc(),resource_authorization=auth,authorized_seconds=TOTAL_SECONDS,
            cleanup_reserve_seconds=CLEANUP_SECONDS,requested_resources={
                'containers':2,'cpus_total':2,'memory_bytes_total':1073741824,'pids_per_container':128,'shm_bytes_per_container':67108864,'postgres_tmpfs_bytes':268435456,
                'kafka_tmpfs_bytes':201326592,'host_network':False,'host_writable_mounts':False},
            container_states={'postgres':{'requested':False,'created_confirmed':False},'kafka':{'requested':False,'created_confirmed':False}})
        files=[self.root/'scripts/notification/postgres_fixture.py',self.root/'infra/kubernetes/tests/test-kafka-auth-profile.sh',
            self.root/'infra/postgres/managed/owner.sql',self.root/'scripts/notification/fixture-roles.sql',
            self.root/'services/problem/go.mod',self.root/'services/problem/go.sum',
            self.root/'services/notification/go.mod',self.root/'services/notification/go.sum',
            self.root/'services/problem/cmd/server/main.go',self.root/'infra/kafka/kafka-init.sh',self.root/'go.work',self.root/'go.work.sum',self.root/'pkg/go.mod',self.root/'pkg/go.sum']
        files.extend(problem_migrations);files.extend(notification_migrations)
        files.extend([self.root/'services/problem/internal/adapter/outbound/persistence/postgres/review_broker_sql_test.go',
                      self.root/'services/notification/internal/adapter/outbound/persistence/postgres/moderation_committed_broker_live_test.go',
                      self.root/'scripts/notification/image_identity.py'])
        files.extend((self.root/'scripts/notification/testdata/postgres-15.6'/(n+'.json')) for n in ('index','manifest','config'))
        if not all(p.is_file() for p in files):raise FixtureFailure('Incomplete paired fixture artifact inventory')
        self.receipt.update(source_sha=None,artifact_sha256={str(p.relative_to(self.root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in files},
                            goose_sha256=goose_digest,artifact_binaries={},test_selectors={
                                'problem':'^TestReviewLifecycleSQLAuthenticatedBroker$','notification':'^TestCommittedModerationBrokerDurability$'})
        lock=None;result=1
        try:
            lock=open(self.lock_path,'w');fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
            source=self.command('source',['git','rev-parse','HEAD'],limit=5).strip()
            if not re.fullmatch(r'[0-9a-f]{40}',source) or source!=env['PROBLEM_MODERATION_COMBINED_SOURCE_SHA']:
                raise FixtureFailure('Paired fixture source SHA differs from the separately approved exact commit')
            dirty=self.command('source_clean',['git','status','--porcelain','--untracked-files=normal'],limit=5)
            if dirty.strip():raise FixtureFailure('Commit all paired fixture source artifacts before execution')
            self.receipt['source_sha']=source
            tree=self.command('source_tree',['git','rev-parse','HEAD^{tree}'],limit=5).strip()
            if not re.fullmatch(r'[0-9a-f]{40}',tree):raise FixtureFailure('Invalid paired source tree')
            self.receipt['source_tree']=tree
            assets=self.kafka_work/'events'
            inventory=self.command('event_inventory',['git','ls-tree','-r','-z',source,'--','docs/architecture/contracts/events'],limit=5)
            event_hashes=stage_event_assets(self.root,assets,inventory)
            self.receipt['artifact_sha256'].update(event_hashes)
            self.env.update(GOTOOLCHAIN='local',GOWORK=str(self.root/'go.work'),GOFLAGS='',GOENV='off',CGO_ENABLED='0',GOOS='linux',GOARCH='amd64',GOPROXY='off',GOSUMDB='off')
            toolchain=self.command('go_toolchain',['go','version'],limit=5).strip()
            if not re.search(r'go version go1\.25\.8(?:\s|$)',toolchain):raise FixtureFailure('Go 1.25.8 toolchain is required')
            endpoint=self.command('docker_context',['docker','context','inspect','default','--format','{{.Endpoints.docker.Host}}'],limit=5).strip()
            if endpoint!='unix:///var/run/docker.sock':raise FixtureFailure('Nonlocal Docker endpoint')
            active=self.docker('active_fixtures','ps','--format','{{.Labels}}',limit=5)
            if 'astracode.disposable' in active or 'astracode.notification.fixture' in active:raise FixtureFailure('Another active owning fixture; coordinate before a new authorized invocation')
            for image_ref in (KAFKA_IMAGE,'postgres:15.6-alpine'):
                inspected=json.loads(self.docker('image_'+('kafka' if image_ref==KAFKA_IMAGE else 'postgres'),'image','inspect',image_ref,limit=5))
                if len(inspected)!=1:raise FixtureFailure('Pinned fixture image observation count differs')
                if image_ref==KAFKA_IMAGE:self.receipt['kafka_image_id']=inspected[0]['Id']
                else:
                    import runpy
                    verifier=runpy.run_path(str(self.root/'scripts/notification/image_identity.py'))['verify_image']
                    refdir=self.root/'scripts/notification/testdata/postgres-15.6'
                    self.receipt['postgres_image_identity']=verifier(inspected[0],*[(refdir/(n+'.json')).read_bytes() for n in ('index','manifest','config')])
            artifacts={
                'problem-postgres.test':artifact_dir/'problem-postgres.test',
                'notification-postgres.test':artifact_dir/'notification-postgres.test',
                'problem-service':artifact_dir/'problem-service',
            }
            self.command('compile_problem_test',['go','-C','services/problem','test','-mod=readonly','-trimpath','-buildvcs=false','-c','-o',str(artifacts['problem-postgres.test']),'./internal/adapter/outbound/persistence/postgres'],limit=100)
            self.command('compile_notification_test',['go','-C','services/notification','test','-mod=readonly','-trimpath','-buildvcs=false','-c','-o',str(artifacts['notification-postgres.test']),'./internal/adapter/outbound/persistence/postgres'],limit=100)
            self.command('compile_problem_sender',['go','-C','services/problem','build','-trimpath','-buildvcs=false','-o',str(artifacts['problem-service']),'./cmd/server'],limit=100)
            for path in artifacts.values():
                if not path.is_file() or path.is_symlink():raise FixtureFailure('Paired fixture build artifact missing')
                os.chmod(path,0o750)
            os.chmod(artifact_dir,0o750)
            if self.command('source_clean_after_compile',['git','status','--porcelain','--untracked-files=normal'],limit=5).strip():raise FixtureFailure('Compilation changed sealed source metadata')
            self.receipt['compilation_scope']='source_bound_workspace_readonly'
            self.receipt['artifact_binaries']={name:hashlib.sha256(path.read_bytes()).hexdigest() for name,path in artifacts.items()}
            expected_hashes={name:env[key] for name,key in sealed_artifacts.items()}
            actual_hashes=self.receipt['artifact_binaries']
            self.receipt['artifact_hash_seal']={'expected':expected_hashes,'actual':actual_hashes}
            if expected_hashes!=actual_hashes:
                raise FixtureFailure('Compiled paired artifacts differ from the externally approved hashes')
            for owner in COMBINED_TESTS:
                selector=COMBINED_TESTS[owner][1]
                listed=self.command('list_'+owner,[str(artifacts[owner+'-postgres.test']),'-test.list','^'+selector+'$'],limit=5)
                if listed.strip()!=selector:raise FixtureFailure('Exact paired selector is missing from built binary')
            with (self.state/'intent.json').open('x') as stream:
                json.dump({'fixture_name':self.name,'kafka_name':self.kafka_name,'owner_token':self.token,'source_sha':source,'source_tree':tree,'resource_authorization':auth},stream)
                stream.flush();os.fsync(stream.fileno())
            pg_password=uuid.uuid4().hex+uuid.uuid4().hex
            self.env.update(PGPASSWORD=pg_password,POSTGRES_PASSWORD=pg_password)
            notification_password=uuid.uuid4().hex+uuid.uuid4().hex
            # The source tests require this fixed fixture-only Problem role password.
            self.email_redactions=[pg_password,notification_password,'problem_fixture']
            self.kafka_work_input=input_dir
            self.requested=True;self.receipt['container_states']['postgres']['requested']=True
            self.docker('postgres_create','create','--pull','never','--name',self.name,'--network','none','--cpus=1','--memory=512m','--memory-swap=512m','--pids-limit=128','--shm-size=64m',
                '--tmpfs','/var/lib/postgresql/data:rw,nosuid,nodev,size=268435456',
                '--mount',f'type=bind,source={goose_copy},target=/fixture/goose,readonly',
                '--mount',f'type=bind,source={self.root/"services/problem/migrations"},target=/fixture/problem-migrations,readonly',
                '--mount',f'type=bind,source={self.root/"services/notification/migrations"},target=/fixture/notification-migrations,readonly',
                '--label','astracode.notification.fixture='+source,'--label','astracode.notification.owner='+self.token,
                '-e','POSTGRES_PASSWORD',self.receipt['postgres_image_identity']['observed_id'],limit=20)
            self.created=True;self.receipt['container_states']['postgres']['created_confirmed']=True
            pg=self.inspect('postgres_created_identity')
            if pg is None:raise FixtureFailure('Problem/Notification PostgreSQL identity unavailable')
            host=pg['HostConfig'];labels=pg['Config'].get('Labels',{})
            observed={'Image':pg.get('Image'),'Mounts':pg.get('Mounts',[]),'NanoCpus':host.get('NanoCpus'),'Memory':host.get('Memory'),'MemorySwap':host.get('MemorySwap'),'Tmpfs':host.get('Tmpfs'),'NetworkMode':host.get('NetworkMode'),'Binds':host.get('Binds'),'PidsLimit':host.get('PidsLimit'),'ShmSize':host.get('ShmSize')}
            self.receipt['postgres_resource_observation']=observed
            expected_mounts={(str(goose_copy),'/fixture/goose'),(str(self.root/'services/problem/migrations'),'/fixture/problem-migrations'),(str(self.root/'services/notification/migrations'),'/fixture/notification-migrations')}
            bind_mounts={(m.get('Source'),m.get('Destination')) for m in pg.get('Mounts',[]) if m.get('Type')=='bind' and m.get('RW') is False}
            if pg.get('Image')!=self.receipt['postgres_image_identity']['observed_id'] or bind_mounts!=expected_mounts or host.get('PortBindings'):
                raise FixtureFailure('PostgreSQL image or exact read-only mount binding differs')
            if labels.get('astracode.notification.owner')!=self.token or labels.get('astracode.notification.fixture')!=source or host.get('NetworkMode')!='none' or host.get('NanoCpus')!=1000000000 or host.get('Memory')!=536870912 or host.get('MemorySwap')!=536870912 or host.get('PidsLimit')!=128 or host.get('ShmSize')!=67108864 or host.get('Binds') or host.get('Tmpfs',{}).get('/var/lib/postgresql/data')!='rw,nosuid,nodev,size=268435456' or any(m['Type'] in ('volume','bind') and not (m['Type']=='bind' and m['RW'] is False) for m in pg.get('Mounts',[])):
                raise FixtureFailure('Observed PostgreSQL fixture resources/identity differ from enrollment')
            self.docker('postgres_start','start',self.name,limit=10)
            self.docker('postgres_ready','exec',self.name,'sh','-ec','for n in $(seq 1 80); do pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1 && exit 0; sleep 0.25; done; exit 1',limit=25)
            sql=('exec','-i',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','postgres')
            self.docker('problem_fixture_identities',*sql,'-v','fixture_pw=problem_fixture',input="""
CREATE ROLE problem_owner NOLOGIN;
CREATE ROLE problem_runtime NOLOGIN;
CREATE ROLE problem_fixture LOGIN INHERIT PASSWORD :'fixture_pw' IN ROLE problem_runtime;
CREATE ROLE astra_fencer NOLOGIN;
CREATE DATABASE problem_db OWNER problem_owner;
REVOKE ALL ON DATABASE problem_db FROM PUBLIC;
GRANT CONNECT ON DATABASE problem_db TO problem_owner,problem_runtime;
COMMENT ON DATABASE problem_db IS 'AstraCode disposable Problem lifecycle migration fixture';
CREATE DATABASE notification_db;
""",limit=10)
            problem_sql=('exec','-i',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','problem_db')
            self.docker('problem_owner_schema',*problem_sql,'-v','owner=problem_owner','-v','runtime=problem_runtime',input=(self.root/'infra/postgres/managed/owner.sql').read_text(),limit=15)
            problem_dsn='host=127.0.0.1 port=5432 user=postgres dbname=problem_db sslmode=disable connect_timeout=2'
            self.docker('problem_goose_up','exec','-e','PGOPTIONS=-c role=problem_owner','-e','PGPASSWORD',self.name,'/fixture/goose','-dir','/fixture/problem-migrations','postgres',problem_dsn,'up',limit=70)
            self.docker('problem_runtime_grants',*problem_sql,'-c','SELECT astra_control.allow_runtime()',limit=10)
            self.docker('problem_rename_test_database',*sql,'-c','ALTER DATABASE problem_db RENAME TO review_lifecycle_test',limit=10)
            self.docker('problem_test_marker','exec',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','review_lifecycle_test','-c',"COMMENT ON DATABASE review_lifecycle_test IS 'AstraCode disposable review lifecycle fixture'",limit=10)
            notification_sql=('exec','-i',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','notification_db')
            notification_dsn='host=127.0.0.1 port=5432 user=postgres dbname=notification_db sslmode=disable connect_timeout=2'
            self.docker('notification_goose_up','exec','-e','PGPASSWORD',self.name,'/fixture/goose','-dir','/fixture/notification-migrations','postgres',notification_dsn,'up',limit=50)
            self.env.update(NOTIFICATION_TEST_PASSWORD=notification_password,NOTIFICATION_TEST_SOURCE=source)
            role_sql='\\getenv pw NOTIFICATION_TEST_PASSWORD\n'+(self.root/'scripts/notification/fixture-roles.sql').read_text()
            self.docker('notification_runtime_role','exec','-i','-e','NOTIFICATION_TEST_PASSWORD',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-v','marker=AstraCode disposable Notification fixture:'+source,'-U','postgres','-d','notification_db',input=role_sql,limit=10)
            history=self.docker('notification_history','exec',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','notification_db','-qAt','-c','SELECT string_agg(version_id::text,\',\' ORDER BY id) FROM goose_db_version WHERE is_applied',limit=5).strip()
            expected_history=','.join(str(i) for i in range(len(notification_migrations)+1))
            if history!=expected_history:raise FixtureFailure('Notification owning migration history differs')
            fixture_dir=input_dir/'tls';fixture_dir.mkdir(mode=0o700)
            # The TLS fixture script generates material in the provided private directory.
            env2=dict(env,ASTRACODE_REVIEW_KAFKA_COMBINED='1',ASTRACODE_REVIEW_KAFKA_CONTAINER=self.kafka_name,
                ASTRACODE_REVIEW_PG_CONTAINER=self.name,ASTRACODE_REVIEW_OWNER_TOKEN=self.token,
                ASTRACODE_REVIEW_SOURCE_SHA=source,ASTRACODE_REVIEW_KAFKA_DIR=str(fixture_dir),
                ASTRACODE_REVIEW_ARTIFACT_DIR=str(artifact_dir),ASTRACODE_REVIEW_EVENT_ASSETS=str(assets),ASTRACODE_REVIEW_NOTIFICATION_PASSWORD=notification_password)
            self.kafka_requested=True;self.receipt['container_states']['kafka']['requested']=True
            output=self.command('paired_authenticated_kafka',['bash','infra/kubernetes/tests/test-kafka-auth-profile.sh'],env=env2,limit=205)
            created=[line for line in output.splitlines() if line.startswith('KAFKA_FIXTURE_CREATED=')]
            if created!=['KAFKA_FIXTURE_CREATED='+self.kafka_name]:raise FixtureFailure('Kafka creation was not independently confirmed')
            self.kafka_created=True;self.receipt['container_states']['kafka']['created_confirmed']=True
            def observation(prefix):
                lines=[line[len(prefix):] for line in output.splitlines() if line.startswith(prefix)]
                if len(lines)!=1:raise FixtureFailure('Missing or ambiguous paired observation')
                return lines[0]
            kafka_observation=json.loads(observation('KAFKA_FIXTURE_RESOURCES='))
            targets=sorted(['/fixture-input','/fixture/clients','/fixture/committed-moderation.json','/fixture-artifacts','/go-judge-system/docs/architecture/contracts/events'])
            if not isinstance(kafka_observation,dict) or not re.fullmatch(r'[0-9a-f]{64}',kafka_observation.get('container_id','')) or any(kafka_observation.get(key)!=value for key,value in {
                'name':self.kafka_name,'image_id':self.receipt['kafka_image_id'],'network_mode':'container:'+pg['Id'],
                'nano_cpus':1000000000,'memory_bytes':536870912,'memory_swap_bytes':536870912,'pids_limit':128,'shm_size':67108864,
                'tmpfs':{'/bitnami/kafka':'rw,nosuid,nodev,size=192m,uid=1001,gid=1001'},
                'published_ports':0,'read_only_mounts':targets,'uid':1001}.items()):
                raise FixtureFailure('Kafka resource proof differs from the exact paired envelope')
            assets_observation=json.loads(observation('KAFKA_FIXTURE_ASSETS='))
            event_manifest=''.join(event_hashes[name]+'  ./'+name.removeprefix('docs/architecture/contracts/events/')+'\n' for name in sorted(event_hashes))
            binary_manifest=''.join(self.receipt['artifact_binaries'][name]+'  '+name+'\n' for name in artifacts)
            if assets_observation!={'uid':1001,'event_manifest_sha256':hashlib.sha256(event_manifest.encode()).hexdigest(),'binary_manifest_sha256':hashlib.sha256(binary_manifest.encode()).hexdigest()}:
                raise FixtureFailure('Mounted event or executable artifacts differ from the sealed hashes')
            witness_digest=observation('KAFKA_FIXTURE_WITNESS_SHA256=')
            if not re.fullmatch(r'[0-9a-f]{64}',witness_digest):raise FixtureFailure('Invalid immutable witness hash proof')
            if output.splitlines().count('PASS exact Problem producer witness and Notification durable replay selectors')!=1:
                raise FixtureFailure('Paired producer/consumer selectors did not both complete')
            self.receipt.update(kafka_resource_observation=kafka_observation,asset_observation=assets_observation,
                                committed_witness_sha256=witness_digest,
                                test_results={'problem':'passed_exact_selector','notification':'passed_exact_selector','witness':'one_canonical_json_line_validated'},fixture_result='passed')
            result=0
        except (FixtureTimeout,subprocess.TimeoutExpired):self.receipt['fixture_result']='timed_out'
        except (Exception,KeyboardInterrupt) as err:self.receipt.update(fixture_result='failed',failure_category=type(err).__name__)
        finally:
            self.cleanup()
            self.receipt.update(finished_at=utc(),elapsed_seconds=round(self.clock()-self.started,6),within_authorized_window=self.clock()-self.started<=TOTAL_SECONDS)
            if not self.receipt.get('cleanup_verified') or not self.receipt['within_authorized_window']:result=1
            if not self.receipt.get('kafka_temp_cleanup_verified'):result=1
            if self.receipt.get('process_cleanup_verified') is False:result=1
            self.receipt['result']='passed' if result==0 else 'failed'
            (self.state/'receipt.json').write_text(json.dumps(self.receipt,indent=2)+'\n')
            if lock:lock.close()
        return result

    def run(self):
        if self.env.get('NOTIFICATION_FIXTURE_ALLOW')!='1' or not self.env.get('NOTIFICATION_RESOURCE_AUTH_REF'):raise FixtureFailure('Separate resource opt-in and authorization reference required')
        if any(k in self.env for k in ('NOTIFICATION_FIXTURE_ENROLLED','NOTIFICATION_FIXTURE_STATE')):raise FixtureFailure('Inherited fixture enrollment/state is forbidden')
        selected=self.env.get('SLICE') or 'foundation'
        if selected=='moderation-combined':return self.run_moderation_combined()
        email=selected=='email-candidate'
        delivery=selected=='email-delivery'
        if delivery:
            source=self.env.get('NOTIFICATION_EMAIL_SOURCE_SHA','')
            if (not re.fullmatch('[0-9a-f]{40}',source)
                or self.env.get('NOTIFICATION_EMAIL_RESOURCE_AUTH_REF')!=self.env['NOTIFICATION_RESOURCE_AUTH_REF']):
                raise FixtureFailure('Separate exact-source Delivery SQL authorization required')
            prefix=sorted((self.root/'services/notification/migrations').glob('*.sql'))
            if [p.name[:5] for p in prefix]!=['00001','00002','00003','00004','00005']:
                raise FixtureFailure('Delivery requires exactly the official Notification prefix 00001–00005')
            if hashlib.sha256(prefix[3].read_bytes()).hexdigest()!='30e8d53b441064d26575db2d2e7256f5e9afd6ce5bf667ce02fcf129e93b5a8b':
                raise FixtureFailure('Coordination migration differs from the reviewed artifact')
        if email:
            if self.env.get('NOTIFICATION_EMAIL_CANDIDATE_ALLOW')!='1' or self.env.get('NOTIFICATION_EMAIL_RESOURCE_AUTH_REF')!=self.env['NOTIFICATION_RESOURCE_AUTH_REF']:raise FixtureFailure('Separate exact-source email candidate authorization required')
            if not all((self.root/EMAIL_CANDIDATE/name).is_file() for name in ['email-delivery.candidate.sql','email-fixture-grants.candidate.sql']):raise FixtureFailure('Missing exact Email candidate SQL/grants')
        auth=selected=='auth-directory-candidate'
        if auth:
            if self.env.get('AUTH_DIRECTORY_FIXTURE_ALLOW')!='1' or self.env.get('AUTH_DIRECTORY_RESOURCE_AUTH_REF')!=self.env['NOTIFICATION_RESOURCE_AUTH_REF']:raise FixtureFailure('Separate exact-source Auth directory candidate SQL authorization required')
            if not all((self.root/AUTH_DIRECTORY_CANDIDATE/name).is_file() for name in ['00002_moderator_snapshots.candidate.sql','fixture-grants.candidate.sql']):raise FixtureFailure('Missing exact Auth candidate SQL/grants')
        problem=selected=='problem-prefix'
        if problem:
            if self.env.get('PROBLEM_PREFIX_FIXTURE_ALLOW')!='1' or self.env.get('PROBLEM_PREFIX_RESOURCE_AUTH_REF')!=self.env['NOTIFICATION_RESOURCE_AUTH_REF']:
                raise FixtureFailure('Separate exact-source Problem prefix authorization required')
            paths=sorted((self.root/'services/problem/migrations').glob('*.sql'))
            if [p.name[:5] for p in paths]!=[f'{i:05}' for i in range(1,10)]:
                raise FixtureFailure('Exact owning Problem 1–9 prefix is unavailable')
            if "IF runtime='problem_runtime' AND" not in (self.root/'infra/postgres/managed/owner.sql').read_text():
                raise FixtureFailure('Managed owning Problem grants must be enrolled')
        broker=selected=='moderation-kafka'
        effect=selected in ('foundation-effect-baseline','foundation-effect-repair','foundation-effect-startup')
        repairing=selected in ('foundation-effect-repair','foundation-effect-startup')
        schema3=repairing or (not effect and (self.root/'services/notification/migrations/00003_effect_target_insert_guard.sql').is_file())
        schema4=schema3 and not effect and (self.root/'services/notification/migrations/00004_digest_coordination.sql').is_file()
        numbered=sorted((self.root/'services/notification/migrations').glob('*.sql'))
        delivery_present=(self.root/'services/notification/migrations/00005_email_delivery.sql').is_file()
        prefix=[p for p in numbered if not (delivery_present and not delivery and p.name=='00005_email_delivery.sql')]
        if selected=='coordination':
            if [p.name[:5] for p in prefix]!=['00001','00002','00003','00004'] or not schema4:
                raise FixtureFailure('Coordination requires exactly the official Notification prefix 00001–00004')
            if hashlib.sha256(prefix[-1].read_bytes()).hexdigest()!='30e8d53b441064d26575db2d2e7256f5e9afd6ce5bf667ce02fcf129e93b5a8b':
                raise FixtureFailure('Coordination migration differs from the reviewed artifact')
        if email and not schema3:raise FixtureFailure('Email candidate requires promoted Foundation schema3')
        self.performance=selected=='realtime-performance'
        if self.performance:self.receipt.update(cleanup_scope='container_only',c06_process_listener_cleanup_verified=None)
        package,flags,tests,files=resolve_plan(self.root,selected)
        ready=c06_enrollment(self.root,self.env) if self.performance else None
        if self.env.get('DOCKER_HOST') or self.env.get('DOCKER_TLS_VERIFY'):raise FixtureFailure('Only the local default Docker engine is allowed')
        self.env['GOTOOLCHAIN']='go1.25.8'
        self.started=self.clock();self.deadline=self.started+TOTAL_SECONDS
        self.state=self.state or Path(tempfile.mkdtemp(prefix='astracode-notification-pg.'));self.state.mkdir(parents=True,exist_ok=True)
        self.receipt.update(started_at=utc(),resource_authorization=self.env['NOTIFICATION_RESOURCE_AUTH_REF'],authorized_seconds=TOTAL_SECONDS,cleanup_reserve_seconds=CLEANUP_SECONDS,requested_resources={'containers':1,'cpus':1,'memory_bytes':536870912,'data':'tmpfs_only'})
        artifacts=files+[self.root/'scripts/notification/postgres_fixture.py']
        if effect:artifacts.append(self.root/EFFECT_TARGET_CANDIDATE)
        if self.performance:artifacts.extend([self.root/'docs/architecture/notification/ledger.json',self.root/'docs/architecture/notification/children/add-notification-realtime.json',self.root/'docs/architecture/contracts/notification/checks/validate-lifecycle.py'])
        if broker:artifacts.append(self.root/'scripts/test-notification-kafka.sh')
        elif problem:artifacts.extend([*paths,self.root/'infra/postgres/managed/owner.sql'])
        elif auth:artifacts.extend([self.root/'services/auth/migrations/00001_initial_schema.sql',*sorted((self.root/AUTH_DIRECTORY_CANDIDATE).glob('*.sql'))])
        else:artifacts.extend([self.root/'scripts/notification/fixture-roles.sql',*prefix])
        if delivery:
            artifacts.extend([self.root/'scripts/notification/email-delivery-fixture-grants.sql',
                self.root/'scripts/notification/image_identity.py',*[self.root/'scripts/notification/testdata/postgres-15.6'/(name+'.json') for name in ('index','manifest','config')]])
        if selected in ('managed','coordination','email-delivery'):artifacts.append(self.root/'infra/postgres/managed/owner.sql')
        self.receipt.update(slice=selected,test_groups=tests,artifact_sha256={str(p.relative_to(self.root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in artifacts})
        if email:
            artifacts.extend([self.root/EMAIL_CANDIDATE/name for name in ['email-delivery.candidate.sql','email-fixture-grants.candidate.sql']])
            artifacts.extend([self.root/'scripts/notification/image_identity.py',*[self.root/'scripts/notification/testdata/postgres-15.6'/(name+'.json') for name in ('index','manifest','config')]])
            self.receipt.update(candidate_only=True,artifact_sha256={str(p.relative_to(self.root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in artifacts})
        if auth:self.receipt.update(candidate_only=True,clock='test-controlled, not physical deadline evidence')
        lock=None;result=1
        try:
            lock=open(self.lock_path,'w');fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
            if self.performance:
                venv=Path(self.env.get('NOTIFICATION_CHECK_VENV',str(Path(tempfile.gettempdir())/'astracode-notification-checks')))
                self.command('c06_lifecycle',[str(venv/'bin/python'),'docs/architecture/contracts/notification/checks/validate-lifecycle.py'],limit=5)
                self.command('c06_ready_ancestor',['git','merge-base','--is-ancestor',ready,'HEAD'],limit=5)
                self.receipt.update(measurement_authorization=self.env['NOTIFICATION_C06_MEASUREMENT_AUTH_REF'],f_ready_ancestor=ready,c06_budget_seconds={'preparation':40,'test_envelope':225,'postchecks':5,'cleanup':30,'wrapper':210,'go_test':220,'round':15,'rounds':10,'member_lifecycle':35})
            if delivery:
                source=self.command('delivery_source',['git','rev-parse','HEAD'],limit=5).strip()
                dirty=self.command('delivery_source_clean',['git','status','--porcelain','--untracked-files=all'],limit=5).strip()
                if source!=self.env['NOTIFICATION_EMAIL_SOURCE_SHA'] or dirty:
                    raise FixtureFailure('Delivery fixture requires the clean authorized source')
            endpoint=self.command('docker_context',['docker','context','inspect','default','--format','{{.Endpoints.docker.Host}}'],limit=5).strip()
            if endpoint!='unix:///var/run/docker.sock':raise FixtureFailure('Nonlocal Docker endpoint')
            active=self.docker('active_fixtures','ps','--format','{{.Labels}}',limit=5)
            if 'astracode.disposable' in active or 'astracode.notification.fixture' in active:raise FixtureFailure('Another active owning fixture; coordinate before a new authorized invocation')
            source=self.command('source',['git','rev-parse','HEAD'],limit=5).strip();self.receipt['source_sha']=source
            if problem:
                if source!=self.env.get('PROBLEM_PREFIX_SOURCE_SHA') or self.env.get('GOPROXY')!='off' or self.env.get('GOSUMDB')!='off':
                    raise FixtureFailure('Problem prefix source or offline dependency binding mismatch')
                if not (self.state/'goose').is_file():
                    raise FixtureFailure('Prefetch pinned Goose before the authorized invocation')
            if email:
                if source!=self.env.get('NOTIFICATION_EMAIL_SOURCE_SHA'):raise FixtureFailure('Email candidate source differs from authorized SHA')
                if self.command('candidate_source_clean',['git','status','--porcelain','--',*[str(p.relative_to(self.root)) for p in artifacts]],limit=5).strip():raise FixtureFailure('Commit email candidate fixture inputs before execution')
                if not (self.state/'goose').is_file():raise FixtureFailure('Hosted prefetch must supply cached pinned Goose before the bounded invocation')
                if self.env.get('GOPROXY')!='off' or self.env.get('GOSUMDB')!='off':raise FixtureFailure('Email invocation requires prefetched offline Go dependencies')
            source_paths=[] if self.performance or auth or problem else ['--','services/notification','scripts/test-notification-postgres.sh','scripts/test-notification-kafka.sh','scripts/test-postgres-integration.sh','scripts/notification','infra/postgres/managed']
            dirty=self.command('source_clean',['git','status','--porcelain',*source_paths],limit=5)
            if dirty.strip():raise FixtureFailure('Commit fixture sources before execution')
            if broker:
                image=json.loads(self.docker('image','image','inspect',KAFKA_IMAGE,limit=5))[0];image_id=image['Id'];self.receipt['image_id']=image_id
            else:
                images=json.loads(self.docker('image','image','inspect','postgres:15.6-alpine',limit=5))
                if not isinstance(images,list) or len(images)!=1:raise FixtureFailure('Pinned image observation count differs')
                image=images[0]
                # Verify immutable content while retaining the daemon's real Id.
                import runpy
                verifier=runpy.run_path(str(self.root/'scripts/notification/image_identity.py'))['verify_image']
                references=self.root/'scripts/notification/testdata/postgres-15.6'
                self.receipt['image_identity']=verifier(image,*[(references/(name+'.json')).read_bytes() for name in ('index','manifest','config')])
                image_id=self.receipt['image_identity']['observed_id'];self.receipt['image_id']=image_id
            if self.performance and image_id!=C06_POSTGRES_IMAGE_ID:raise FixtureFailure('C06 local PostgreSQL15.6 image differs from reviewed measurement pin; no pull/build fallback')
            if not broker:self.command('goose_tool',[sys.executable,'scripts/notification/prepare-goose.py',str(self.state/'goose')],limit=60)
            compile_args=['go','test',*flags,'-race','-c','-o',str(self.state/'tests'),package]
            if email:
                self.env['GOWORK']='off'
                compile_args=['go','-C','services/notification','test','-mod=readonly','-race','-c','-o',str(self.state/'tests'),'./internal/adapter/outbound/persistence/postgres']
                self.receipt['compilation_scope']='owning_notification_module_readonly'
            if problem:
                # Alpine does not provide the glibc loader required by host -race
                # binaries. Compile this fixture as static linux/amd64 only.
                self.receipt['compilation_scope']='problem_prefix_container_static'
                self.command('compile',['go','test',*flags,'-trimpath','-buildvcs=false','-c','-o',
                                         str(self.state/'tests'),package],
                             env=dict(self.env,CGO_ENABLED='0',GOOS='linux',GOARCH='amd64'),limit=120)
            else:
                self.command('compile',compile_args,limit=120)
            # No inherited libpq target/options can redirect this fixture or its tests.
            self.env={k:v for k,v in self.env.items() if not k.startswith(('PG','NOTIFICATION_TEST_','AUTH_DIRECTORY_TEST_','PROBLEM_PREFIX_TEST_'))}
            self.env.update(GOTOOLCHAIN='go1.25.8',NOTIFICATION_TEST_SOURCE=source)
            # The separate C05 selector runs the owning PostgreSQL tests without repeating C04.
            # Their existing enrollment contract calls this the realtime family.
            if selected=='realtime-revision':self.env['SLICE']='realtime'
            owner_password=uuid.uuid4().hex+uuid.uuid4().hex;runtime_password=uuid.uuid4().hex
            if problem:runtime_password+=uuid.uuid4().hex
            if email or delivery:self.email_redactions=[owner_password,runtime_password]
            self.env['POSTGRES_PASSWORD']=owner_password
            intent=self.state/'intent.json'
            with intent.open('w') as stream:
                json.dump({'fixture_name':self.name,'owner_token':self.token,'source_sha':source,'image_id':image_id,'resource_authorization':self.env['NOTIFICATION_RESOURCE_AUTH_REF']},stream,indent=2);stream.flush();os.fsync(stream.fileno())
            data_path='/bitnami/kafka' if broker else '/var/lib/postgresql/data'
            mount='rw,nosuid,nodev,size=268435456'+(',uid=1001,gid=0' if broker else '')
            port=local_broker_port() if broker else None
            cluster=base64.urlsafe_b64encode(uuid.uuid4().bytes).decode().rstrip('=') if broker else None
            self.receipt.update(fixture_kind='kafka' if broker else 'postgres')
            self.requested=True  # Known name+owner exist before an uncertain create response.
            if broker:
                settings={
                 'KAFKA_KRAFT_CLUSTER_ID':cluster,'KAFKA_CFG_NODE_ID':'1',
                 'KAFKA_CFG_PROCESS_ROLES':'controller,broker','KAFKA_CFG_CONTROLLER_QUORUM_VOTERS':'1@127.0.0.1:9093',
                 'KAFKA_CFG_LISTENERS':'INTERNAL://:9092,EXTERNAL://:9094,CONTROLLER://:9093',
                 'KAFKA_CFG_ADVERTISED_LISTENERS':'INTERNAL://127.0.0.1:9092,EXTERNAL://127.0.0.1:'+port,
                 'KAFKA_CFG_LISTENER_SECURITY_PROTOCOL_MAP':'CONTROLLER:PLAINTEXT,INTERNAL:PLAINTEXT,EXTERNAL:PLAINTEXT',
                 'KAFKA_CFG_CONTROLLER_LISTENER_NAMES':'CONTROLLER','KAFKA_CFG_INTER_BROKER_LISTENER_NAME':'INTERNAL',
                 'KAFKA_CFG_AUTO_CREATE_TOPICS_ENABLE':'false','KAFKA_CFG_NUM_PARTITIONS':'1',
                 'KAFKA_CFG_OFFSETS_TOPIC_REPLICATION_FACTOR':'1','KAFKA_CFG_OFFSETS_TOPIC_NUM_PARTITIONS':'1',
                 'KAFKA_CFG_TRANSACTION_STATE_LOG_REPLICATION_FACTOR':'1','KAFKA_CFG_TRANSACTION_STATE_LOG_MIN_ISR':'1',
                 'KAFKA_CFG_GROUP_INITIAL_REBALANCE_DELAY_MS':'0','KAFKA_HEAP_OPTS':'-Xms128m -Xmx256m',
                 'JAVA_TOOL_OPTIONS':'-XX:ActiveProcessorCount=1'}
                options=[item for key,value in settings.items() for item in ('-e',key+'='+value)]
                self.docker('create','create','--name',self.name,'--cpus=1','--memory=512m','--memory-swap=512m','--pids-limit=128','--shm-size=64m','--user','1001:0','--publish','127.0.0.1:'+port+':9094','--tmpfs',data_path+':'+mount,'--label','astracode.notification.fixture='+source,'--label','astracode.notification.owner='+self.token,*options,image_id,limit=20)
            else:
                self.docker('create','create','--name',self.name,'--cpus=1','--memory=512m','--memory-swap=512m','--pids-limit=128','--shm-size=64m','--publish','127.0.0.1::5432','--tmpfs','/var/lib/postgresql/data:rw,nosuid,nodev,size=268435456','--label','astracode.notification.fixture='+source,'--label','astracode.notification.owner='+self.token,'-e','POSTGRES_PASSWORD',image_id,limit=20)
            self.created=True
            found=self.inspect('created_identity');h=found['HostConfig'];labels=found['Config']['Labels']
            observed={k:h.get(k) for k in ['NanoCpus','Memory','MemorySwap','Tmpfs','Binds','PidsLimit','ShmSize']};observed['mount_types']=[m['Type'] for m in found.get('Mounts',[])];self.receipt['resource_observation']=observed
            if labels.get('astracode.notification.owner')!=self.token or h.get('NanoCpus')!=1000000000 or h.get('Memory')!=536870912 or h.get('MemorySwap')!=536870912 or h.get('PidsLimit')!=128 or h.get('ShmSize')!=67108864 or h.get('Binds') or any(m['Type'] in ('bind','volume') for m in found.get('Mounts',[])) or h.get('Tmpfs',{}).get(data_path)!=mount:raise FixtureFailure('Observed container resources/identity differ from authorization')
            self.docker('start','start',self.name,limit=10)
            if broker:
                self.receipt.update(cluster_id=cluster,topic='astracode.problem.events')
                # One bounded readiness phase, no fixture restart/retry. CLI JVM is separately small.
                self.docker('readiness','exec',self.name,'bash','-ec','for ((n=0;n<120;n++)); do (echo >/dev/tcp/127.0.0.1/9092) >/dev/null 2>&1 && exit 0; sleep .25; done; exit 1',limit=35)
                self.docker('topic','exec','-e','KAFKA_HEAP_OPTS=-Xms32m -Xmx64m',self.name,'/opt/bitnami/kafka/bin/kafka-topics.sh','--bootstrap-server','127.0.0.1:9092','--create','--topic','astracode.problem.events','--partitions','1','--replication-factor','1',limit=35)
                address=self.docker('port','port',self.name,'9094/tcp',limit=5).strip()
                if address!='127.0.0.1:'+port:raise FixtureFailure('Kafka fixture port differs from enrolled listener')
                test_env=dict(self.env,NOTIFICATION_TEST_KAFKA_PORT=port,NOTIFICATION_TEST_KAFKA_CLUSTER_ID=cluster)
            elif problem:
                # One bounded readiness command; no fixture restart or automatic retry.
                self.docker('readiness','exec',self.name,'sh','-ec','for n in $(seq 1 60); do pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1 && exit 0; sleep 0.25; done; exit 1',limit=20)
                address=self.docker('port','port',self.name,'5432/tcp',limit=5).strip()
                if not address.startswith('127.0.0.1:') or not address.split(':')[-1].isdigit():raise FixtureFailure('Nonloopback fixture port')
                port=address.split(':')[-1]
                self.problem_prefix(port,source,owner_password,runtime_password)
            else:
                # One bounded readiness command; no fixture restart or automatic retry.
                self.docker('readiness','exec',self.name,'sh','-ec','for n in $(seq 1 60); do pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1 && exit 0; sleep 0.25; done; exit 1',limit=20)
                address=self.docker('port','port',self.name,'5432/tcp',limit=5).strip()
                if not address.startswith('127.0.0.1:') or not address.split(':')[-1].isdigit():raise FixtureFailure('Nonloopback fixture port')
                port=address.split(':')[-1]
                database='auth_db' if auth else 'notification_db'
                self.docker('database','exec',self.name,'createdb','-U','postgres',database,limit=5)
                owner_env=dict(self.env,PGPASSWORD=owner_password)
                dsn='host=127.0.0.1 port='+port+' user=postgres dbname='+database+' sslmode=disable connect_timeout=2'
                migration_dir='services/notification/migrations'
                if auth:
                    folder=self.state/'auth-candidate-migrations';folder.mkdir()
                    shutil.copyfile(self.root/'services/auth/migrations/00001_initial_schema.sql',folder/'00001_initial_schema.sql')
                    shutil.copyfile(self.root/AUTH_DIRECTORY_CANDIDATE/'00002_moderator_snapshots.candidate.sql',folder/'00002_moderator_snapshots.sql')
                    migration_dir=str(folder)
                migrate=[str(self.state/'goose'),'-dir',migration_dir,'postgres',dsn]
                up=['up-to','2'] if effect else ['up-to','4'] if schema4 and delivery_present and not delivery and not auth else ['up']
                log=self.command('migrate_up',migrate+up,env=owner_env,limit=30);(self.state/'migration.log').write_text(log)
                if effect:
                    candidate=self.root/EFFECT_TARGET_CANDIDATE
                    if hashlib.sha256(candidate.read_bytes()).hexdigest()!='13cdd52ee4df55e3a561dfd5c5a3f33d29303bef9b230f43f3f0f4cfc018dabd':raise FixtureFailure('Accepted effect-target candidate differs')
                    directory=self.state/'repair-migrations';directory.mkdir()
                    for path in sorted((self.root/'services/notification/migrations').glob('0000[12]_*.sql')):shutil.copyfile(path,directory/path.name)
                    shutil.copyfile(candidate,directory/'00003_effect_target_insert_guard.sql')
                    repair=[str(self.state/'goose'),'-dir',str(directory),'postgres',dsn]
                    if repairing:
                        self.command('repair_up',repair+['up'],env=owner_env,limit=20)
                roles=(self.root/AUTH_DIRECTORY_CANDIDATE/'fixture-grants.candidate.sql' if auth else self.root/'scripts/notification/fixture-roles.sql').read_text()
                marker=('AstraCode disposable Auth directory candidate:' if auth else 'AstraCode disposable Notification fixture:')+source
                self.docker('runtime_roles','exec','-i',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d',database,'-v','pw='+runtime_password,'-v','marker='+marker,input=roles,limit=10)
                if delivery:
                    grants=(self.root/'scripts/notification/email-delivery-fixture-grants.sql').read_text()
                    self.docker('delivery_fixture_grants','exec','-i',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d',database,input=grants,limit=5)
                if email:
                    candidate=(self.root/EMAIL_CANDIDATE/'email-delivery.candidate.sql').read_text()
                    self.docker('email_candidate_sql','exec','-i',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d',database,input=candidate,limit=10)
                    grants=(self.root/EMAIL_CANDIDATE/'email-fixture-grants.candidate.sql').read_text()
                    self.docker('email_candidate_grants','exec','-i',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d',database,input=grants,limit=5)
                if repairing:
                    self.docker('guard_private','exec',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','notification_db','-c','REVOKE ALL ON public.notification_effect_target_guards FROM notification_app',limit=5)
                test_env=dict(self.env,NOTIFICATION_TEST_PORT=port,NOTIFICATION_TEST_PASSWORD=runtime_password,NOTIFICATION_TEST_OWNER_PASSWORD=owner_password)
                if auth:test_env.update(AUTH_DIRECTORY_TEST_PORT=port,AUTH_DIRECTORY_TEST_PASSWORD=runtime_password,AUTH_DIRECTORY_TEST_OWNER_PASSWORD=owner_password,AUTH_DIRECTORY_TEST_SOURCE=source)
                if effect:
                    test_env['NOTIFICATION_EFFECT_TARGET_BASELINE_ALLOW' if selected=='foundation-effect-baseline' else 'NOTIFICATION_EFFECT_TARGET_CANDIDATE_ALLOW']='1'
            if self.performance:
                if self.deadline-CLEANUP_SECONDS-self.clock()<C06_TEST_SECONDS+C06_POST_SECONDS:raise FixtureTimeout('C06 preparation left insufficient full measurement/postcheck budget')
                self.phase='measurement'
                self.receipt['c06_measurement_evidence']={'status':'incomplete','reason':'measurement_not_validated'}
            self.receipt['fixture_result']='running'
            for name in ([] if problem else tests):
                if name in ('TestManagedRuntimeRoleSQL','TestManagedDeliveryRoleSQL'):
                    roles="CREATE ROLE notification_owner NOLOGIN; CREATE ROLE notification_runtime NOLOGIN; CREATE ROLE notification_service LOGIN INHERIT; CREATE ROLE astra_fencer NOLOGIN; GRANT notification_runtime TO notification_service; GRANT CONNECT ON DATABASE notification_db TO notification_runtime,notification_owner;"
                    self.docker('managed_identities','exec',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','notification_db','-c',roles,limit=5)
                    definition=(self.root/'infra/postgres/managed/owner.sql').read_text()
                    self.docker('managed_control','exec','-i',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','notification_db','-v','owner=notification_owner','-v','runtime=notification_runtime',input=definition,limit=10)
                    # Model the migrator before allow_runtime validates guard ownership.
                    # Keep bootstrap objects in astra_control under the control role.
                    ownership="""DO $$ DECLARE item record; BEGIN
 FOR item IN SELECT oid::regclass AS name FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind='r' LOOP EXECUTE format('ALTER TABLE %s OWNER TO notification_owner',item.name); END LOOP;
 FOR item IN SELECT oid::regprocedure AS name FROM pg_proc WHERE pronamespace='public'::regnamespace LOOP EXECUTE format('ALTER FUNCTION %s OWNER TO notification_owner',item.name); END LOOP;
 END $$;
-- The ordinary loopback role is no longer used during managed verification.
REVOKE EXECUTE ON FUNCTION public.notification_lock_position(text,integer,bigint) FROM notification_app;"""
                    self.docker('managed_ownership','exec',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','notification_db','-c',ownership,limit=5)
                    self.docker('managed_grants','exec',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','notification_db','-c','SELECT astra_control.allow_runtime()',limit=5)
                text=self.command(name,[str(self.state/'tests'),'-test.run','^'+name+'$','-test.v','-test.timeout='+('220s' if self.performance else '90s')],env=test_env,limit=C06_TEST_SECONDS if self.performance else 95)
                (self.state/(name+'.log')).write_text(text)
                if '--- SKIP' in text or '--- PASS: '+name+' ' not in text:raise FixtureFailure('Owning integration test skipped or did not pass')
                if self.performance:
                    self.receipt['c06_observations']=c06_observations(text)
                    self.receipt['c06_measurement_evidence']={'status':'complete','reason':'all_samples_and_assertions_passed'}
            if self.performance:self.phase='post';self.post_deadline=self.clock()+C06_POST_SECONDS
            if self.performance:
                observed=self.receipt['c06_observations']
                # Independent supervisor check after the test process was joined; not its own log assertion.
                probe="import os,socket,sys\npid=int(sys.argv[1])\ntry: os.kill(pid,0)\nexcept ProcessLookupError: pass\nelse: raise SystemExit('C06 test process still exists')\nfor port in map(int,sys.argv[2:]):\n s=socket.socket();s.settimeout(.1)\n try:\n  if s.connect_ex(('127.0.0.1',port))==0: raise SystemExit('C06 listener still accepts connections')\n finally: s.close()\n"
                self.command('c06_process_listener_cleanup',[sys.executable,'-c',probe,str(observed['process_pid']),*[str(p) for p in observed['listener_ports'].values()]],limit=1)
                self.receipt['c06_process_listener_cleanup_verified']=True
            expected_version=4 if schema4 else 3 if schema3 else 2
            for version in ((expected_version+1,expected_version) if selected=='foundation' else ()):
                self.docker('version_'+str(version),'exec',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','notification_db','-c','UPDATE goose_db_version SET version_id='+str(version)+' WHERE id=(SELECT max(id) FROM goose_db_version)',limit=5)
                if version==expected_version+1:
                    text=self.command('version_rejection',[str(self.state/'tests'),'-test.run','^TestFoundationVersionMismatch$','-test.v','-test.timeout=10s'],env=dict(test_env,NOTIFICATION_TEST_VERSION_REJECT='1'),limit=15)
                    (self.state/'version-test.log').write_text(text)
                    if '--- SKIP' in text or '--- PASS: TestFoundationVersionMismatch ' not in text:raise FixtureFailure('Version rejection skipped')
            if effect:
                # Existing owning supervisor, same container/deadline/cleanup. No new runner.
                def snapshot(label):
                    return self.docker(label,'exec',self.name,'pg_dump','-U','postgres','-d','notification_db','--no-owner','--no-privileges',limit=5)
                before=snapshot('before_rejection')
                try:
                    self.command('reject_dirty_up' if selected=='foundation-effect-baseline' else 'reject_down',repair+(['up'] if selected=='foundation-effect-baseline' else ['down']),env=owner_env,limit=20)
                except CommandFailure as err:
                    expected='23514' if selected=='foundation-effect-baseline' else 'effect target guard requires reviewed forward recovery'
                    if expected not in err.out+err.err:raise FixtureFailure('Unexpected owning migration rejection')
                else:raise FixtureFailure('Owning migration unexpectedly accepted')
                after=snapshot('after_rejection')
                if before!=after:raise FixtureFailure('Rejected migration changed owning schema/data/ledger')
                self.receipt['migration_rejection_atomic']=True
                if repairing:self.command('repair_up_noop',repair+['up'],env=owner_env,limit=10)
            if selected=='foundation' and not schema3:
                self.command('migrate_down',migrate+['down'],env=owner_env,limit=20)
                self.command('migrate_reapply',migrate+['up'],env=owner_env,limit=20)
            if not broker and not problem:
                expected_tables = 2 if auth else (20 if schema4 else 12 if schema3 else 11)
                if email or delivery:expected_tables += 1
                self.docker('catalog','exec',self.name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d',database,'-c',"SELECT 1/((count(*)="+str(expected_tables)+")::int) FROM pg_tables WHERE schemaname='public' AND tablename<>'goose_db_version'",limit=5)
            self.receipt['fixture_result']='passed';result=0
        except (FixtureTimeout,subprocess.TimeoutExpired):self.receipt['fixture_result']='timed_out'
        except (Exception,KeyboardInterrupt) as err:self.receipt.update(fixture_result='failed',failure_category=type(err).__name__)
        finally:
            if broker and self.created and result!=0:
                # Diagnostic collection shares the existing bounded cleanup budget.
                with contextlib.suppress(BaseException):
                    log=self.docker('broker_diagnostics','logs','--tail','100',self.name,cleanup=True,limit=5)
                    (self.state/'broker.log').write_text(log[-16384:])
            self.cleanup()
            if self.performance:
                self.receipt['c06_process_listener_cleanup_status']='verified' if self.receipt['c06_process_listener_cleanup_verified'] is True else 'unconfirmed_no_retry_until_independently_verified'
            self.receipt.update(finished_at=utc(),elapsed_seconds=round(self.clock()-self.started,6),within_authorized_window=self.clock()-self.started<=TOTAL_SECONDS)
            if not self.receipt['cleanup_verified'] or not self.receipt['within_authorized_window']:result=1
            if email and self.receipt.get('process_cleanup_verified') is False:result=1
            self.receipt['result']='passed' if result==0 else 'failed'
            (self.state/'receipt.json').write_text(json.dumps(self.receipt,indent=2)+'\n')
            if lock:lock.close()
        return result

def main():
    def stop(signum,frame):raise KeyboardInterrupt()
    signal.signal(signal.SIGTERM,stop);signal.signal(signal.SIGINT,stop)
    supervisor=Supervisor(os.environ)
    try:result=supervisor.run()
    except FixtureFailure as err:print(str(err),file=sys.stderr);return 2
    print('Notification fixture evidence:',supervisor.state)
    return result
if __name__=='__main__':raise SystemExit(main())
