"""Small offline ledger validator. Receipt truth is verified/recorded by owners, not inferred here."""
import re
from datetime import datetime
from urllib.parse import urlparse

PHASE={'Proposed':0,'Gate1Approved':1,'Implementing':2,'Implemented':3,'Gate2Approved':4,'Merged':5,'ArchiveDeferred':5,'Staged':6,'ArchivePrepared':7,'Archived':8}
EDGES={('Proposed','Gate1Approved'),('Gate1Approved','Implementing'),('Implementing','Implemented'),('Implemented','Gate2Approved'),('Gate2Approved','Merged'),('Merged','ArchiveDeferred'),('Merged','Staged'),('ArchiveDeferred','Staged'),('Staged','ArchivePrepared'),('ArchivePrepared','Archived'),('Implemented','Implementing'),('Gate2Approved','Implementing')}
TASKS={'foundation':('F',9),'inbox':('A',6),'moderation':('B',7),'realtime':('C',6),'email':('D',6),'reminder':('E',6),'integration':('I',7),'smtp':('S',5)}
SHA=re.compile(r'[0-9a-f]{40}');HASH=re.compile(r'[0-9a-f]{64}')
REVIEWS={'gate1_review','gate2_review','architecture_review','auth_owner_review','contract_review','native_review'}

def need(value,message):
    if not value:raise ValueError(message)
def stamp(value):
    need(isinstance(value,str) and value.endswith('Z'),'UTC evidence timestamp required')
    return datetime.fromisoformat(value.replace('Z','+00:00'))

def validate_member_standing_authority(model):
    ref=model['ledger']['governance'].get('member_standing_authorization')
    if ref is None:return
    policy=evidence(model,ref,'orchestrator_policy',model['dev_ready']['candidate_sha'])
    expected={key:[prefix+str(n).zfill(2) for n in range(1,count+1)] for key,prefix,count in [('inbox','A',6),('moderation','B',7),('realtime','C',6)]}
    need(policy.get('allowed_tasks')==expected,'standing authority exceeds assigned member tasks')
    need(policy.get('machines')=='independent_contributor_machines' and policy.get('shared_host_authorized') is False,'standing fixtures cannot authorize the shared host')
    need(policy.get('fixture_limits')=={'containers':1,'cpus':1,'memory_bytes':536870912,'seconds_including_cleanup':300,'storage':'tmpfs_only','network':'local_loopback'},'standing fixture budget mismatch')
    need(policy.get('preserved_gates')==['independent_reviews','external_owners','schema_promotion','foundation_lifecycle','merge','staging_archive','deployment_activation'],'standing authority cannot waive acceptance gates')
    need(policy.get('automatic_retry') is False,'standing permission is not automatic fixture retry')
    need('DEV-READY' in policy['scope'],'standing scope must disclose provisional baseline exception')
    need(model['dev_ready'].get('standing_authorization')==ref,'standing baseline reference mismatch')
def evidence(model,ref,kind=None,subject=None,change=None):
    e=model['ledger'].get('evidence',{}).get(ref)
    need(isinstance(e,dict),'missing evidence: '+str(ref))
    need(not e.get('synthetic') or model.get('synthetic_fixture') is True,'synthetic receipt in real ledger')
    need(e.get('result') in ('passed','approved'),'nonpassing evidence')
    need(SHA.fullmatch(e.get('subject_sha','')),'invalid evidence SHA')
    need(e.get('verified_by') and e.get('verification_method') in ('owner_verified_hosted','owner_verified_artifact','orchestrator_instruction'),'unverified evidence')
    need(e.get('scope'),'evidence scope missing')
    stamp(e.get('verified_at'))
    target=e.get('reference','');need(bool(target),'missing evidence reference')
    if '://' in target:
        u=urlparse(target);need(u.scheme=='https' and bool(u.netloc),'invalid evidence URL')
        if not model.get('synthetic_fixture'):need(u.netloc=='github.com' and u.path.startswith('/nvawntien/astracode/'),'hosted evidence must identify repository')
    elif model.get('root') is not None:need((model['root']/target).is_file(),'missing local evidence artifact')
    if kind:need(e.get('kind')==kind,'wrong evidence kind: '+str(ref))
    if subject:need(e['subject_sha']==subject,'evidence head mismatch: '+str(ref))
    if change:need(e.get('change_id')==change,'evidence child mismatch')
    if e.get('kind') in REVIEWS:
        need(e.get('reviewer') and e.get('author') and e['reviewer']!=e['author'],'independent review identity required')
        need(e.get('result')=='approved','review not approved')
    if e.get('kind')=='hosted_ci':need(e.get('conclusion')=='success' and e.get('required_checks_passed') is True,'required CI not successful')
    return e

def contract_ref(model,key,ref):
    c=model['rest']['contracts'].get(key);need(c is not None,'unknown contract reference')
    rows=[r for r in c['revisions'] if r['id']==ref.get('revision') and r['sha256']==ref.get('sha256')]
    need(len(rows)==1,'invalid frozen contract revision/hash')
    r=rows[0];ev=evidence(model,r.get('review_evidence'),'contract_review')
    need(ev.get('artifact_sha256')==r['sha256'],'contract review hash mismatch')
    need(set(r['operation_ids'])<=set(ev.get('operation_ids',[])),'review misses operations')
    need(set(r['affected_contributors'])<=set(ev.get('contributors',[])),'review misses affected contributors')
    return r

def validate_contract_lifecycle(model):
    for key,c in model['rest']['contracts'].items():
        need(c['state'] in ('draft','reviewed','published'),'invalid contract state')
        need(HASH.fullmatch(c['sha256']) is not None,'invalid contract digest')
        need(model['contract_hashes'][key]==c['sha256'],'silent contract edit / digest mismatch')
        ids=[]
        for r in c['revisions']:
            need(r['id'] not in ids,'duplicate contract revision');ids.append(r['id'])
            need(HASH.fullmatch(r['sha256']) and r['reason'] and r['compatibility'].startswith(('NON-BREAKING','BREAKING')),'incomplete change record')
            need(r['operation_ids'] and r['affected_contributors'] and r['examples_and_cases'] and r['immutable_reference'],'missing contract change/review baseline')
            need(re.fullmatch(r'git:[0-9a-f]{40}:.+',r['immutable_reference']) or r['immutable_reference'].startswith('https://github.com/'),'invalid immutable contract reference')
            if model.get('root') is not None:need((model['root']/r['examples_and_cases']).is_file(),'missing revised contract examples')
        need(c['revision'] in ids,'missing active revision')
        active=next(r for r in c['revisions'] if r['id']==c['revision'])
        need(active['sha256']==c['sha256'],'active contract revision hash mismatch')
        need(set(active['operation_ids'])==set(c['operation_ids']) and len(set(c['operation_ids']))==len(c['operation_ids']),'active operation inventory mismatch')
        if c['state'] in ('reviewed','published'):contract_ref(model,key,{'revision':c['revision'],'sha256':c['sha256']})
        if c['state']=='published':
            e=evidence(model,c.get('publication_evidence'),'contract_publication')
            need(e.get('artifact_sha256')==c['sha256'] and e.get('integrated_behavior_verified') is True,'publication lacks integrated acceptance')
            need(model['contract_paths'][key]==c['canonical_path'],'published contract path incorrect')
        else:need(c.get('publication_evidence') is None,'draft claims publication')
    need(len(model['notification_authorities'])==1,'duplicate authoritative Notification OpenAPI')
    need(model['notification_authorities'][0]==model['contract_paths']['notification-rest'],'Notification authority path mismatch')
    for s in model['native']['sets']:
        state=s.get('state','draft');need(state in ('draft','approved'),'invalid native set state')
        if state=='approved':
            if s['id']=='digest-directory':need(model['ledger']['adrs']['ADR-0015']['status']=='Accepted','directory frozen before architecture acceptance')
            e=evidence(model,s.get('review_evidence'),'native_review')
            need(e.get('artifact_hashes')==s.get('approved_hashes') and s['approved_hashes'],'native review hashes missing')
            need(s['approved_hashes']==model['native_hashes'][s['id']],'native source changed after review')
        generated=s.get('generation_evidence')
        if generated or model.get('generated_sets',{}).get(s['id']):
            need(state=='approved','unapproved native generation')
            e=evidence(model,generated,'native_generation')
            need(e.get('source_hashes')==s['approved_hashes'],'generated native source mismatch')
    adr=model['ledger']['adrs']['ADR-0015']
    need(adr['status']==model['adr_status'] and adr['status'] in ('Proposed','Accepted'),'ADR status mismatch')
    if adr['status']=='Accepted':
        for field,kind in [('architecture_review','architecture_review'),('auth_owner_review','auth_owner_review')]:
            review=evidence(model,adr[field],kind)
            need(review.get('artifact_sha256')==model['adr_hash'],'ADR review artifact mismatch')
        e=evidence(model,adr['acceptance_evidence'],'adr_acceptance')
        need(adr['accepted_sha256']==model['adr_hash']==e.get('artifact_sha256'),'Accepted ADR0015 changed / acceptance hash absent')
    else:need(not adr.get('accepted_sha256') and not adr.get('acceptance_evidence'),'Proposed ADR claims acceptance')

def validate_history(model,c,phase,done):
    state=c['status'];cid=c['change_id']
    hist=c.get('history',[]);prev='Proposed';last=None
    for h in hist:
        need(h['from']==prev and (h['from'],h['to']) in EDGES,'invalid lifecycle transition')
        ev=evidence(model,h.get('evidence'))
        if h['to']=='Implementing' and h['from'] in ('Implemented','Gate2Approved'):
            need(ev.get('kind')=='correction_authorization' and ev.get('review_verdict')=='REQUEST_CHANGES' and ev.get('change_id')==cid and ev.get('subject_sha')==h.get('reviewed_sha'),'reopen requires explicit focused correction authority for the reviewed child/head')
        now=stamp(h['at']);need(last is None or now>=last,'out-of-order history')
        prev=h['to'];last=now
    need(prev==state,'status string has no transition history')
    receipts=c['receipts']
    if phase>=1:
        need(c['gate1']=='approved' and SHA.fullmatch(c.get('gate1_sha') or ''),'Gate 1 metadata missing')
        evidence(model,receipts.get('gate1'),'gate1_review',c['gate1_sha'],cid)
    else:need(c['gate1']=='pending' and receipts.get('gate1') is None,'unrecorded Gate 1 approval')
    if phase>=2:evidence(model,receipts.get('apply_authorization'),'apply_authorization',c['gate1_sha'],cid)
    if phase>=3:need(done==len(c['tasks']),'implementation complete with pending tasks')
    if phase>=4:
        need(c['gate2']=='approved' and SHA.fullmatch(c.get('head_sha') or ''),'Gate 2 metadata missing')
        evidence(model,receipts.get('gate2'),'gate2_review',c['head_sha'],cid)
        evidence(model,receipts.get('ci'),'hosted_ci',c['head_sha'],cid)
    else:need(c['gate2']=='pending' and receipts.get('gate2') is None,'unrecorded Gate 2 approval')
    if phase>=5:
        e=evidence(model,receipts.get('merge'),'merge',change=cid)
        need(e.get('head_sha')==c['head_sha'] and e.get('merge_sha')==c['merge_commit'] and SHA.fullmatch(c['merge_commit'] or ''),'merge receipt mismatch')
    else:need(c.get('merge_commit') is None and receipts.get('merge') is None,'premature merge claim')
    if phase>=7:evidence(model,receipts.get('archive_authorization'),'archive_authorization',change=cid)
    if phase>=8:
        e=evidence(model,receipts.get('archive'),'archive',change=cid)
        need(c['archive_commit']==e.get('archive_sha') and SHA.fullmatch(c['archive_commit'] or ''),'archive receipt mismatch')
    else:need(c.get('archive_commit') is None,'premature archive completion')


def validate_staging(model,c,phase):
    ref=c['receipts'].get('staging')
    if phase<6 and ref is None:return False
    e=evidence(model,ref,'staging',change=c['change_id'])
    need(SHA.fullmatch(e.get('covered_merge_sha') or '') and SHA.fullmatch(e.get('release_sha') or '')
         and e.get('authorization_ref') and e.get('scenario_refs'),'staging acceptance incomplete')
    if c.get('merge_commit'):need(e['covered_merge_sha']==c['merge_commit'],'staging merge mismatch')
    return True

def validate_assembly(model):
    # Review, CI and placement on develop are checked by GitHub. Offline, check
    # the candidate tree and pinned contracts, never infer ancestry from files.
    need(model['ledger']['foundation']['published'],'assembly requires F-READY')
    rest=model['rest']['contracts']['notification-rest']
    core=next((s for s in model['native']['sets'] if s['id']=='notification-core'),None)
    need(rest['state'] in ('reviewed','published') and core and core['state']=='approved'
         and core['approved_hashes']=={'@notification-rest':rest['sha256']},'assembly requires approved REST core')
    contract_ref(model,'notification-rest',{'revision':rest['revision'],'sha256':rest['sha256']})
    approved={s['id'] for s in model['native']['sets'] if s['state']=='approved' and s.get('generation_evidence')}
    need({'digest-directory','digest-counts','contest-reminder','auth-email'}<=approved,
         'assembly requires approved native generation')
    if 'root' in model:
        service=model['root']/'services/notification'
        for path in ('internal/application/usecase/inbox/list.go','internal/application/usecase/realtime/ticket.go',
                     'internal/adapter/inbound/kafka/moderation.go','internal/application/usecase/digest/fanout.go',
                     'internal/adapter/outbound/grpc/contest_reminder_authority.go','internal/application/usecase/email/controller.go',
                     'migrations/00005_email_delivery.sql'):
            need((service/path).is_file(),'missing assembly source: '+path)

def validate_program(model):
    ledger=model['ledger'];children=ledger['children'];by={c['key']:c for c in children}
    need(len(by)==len(children)==8 and by.keys()==TASKS.keys(),'invalid child accounting')
    need(len({c['change_id'] for c in children})==8,'duplicate child change')
    waiting={k:set(c['prerequisites']) for k,c in by.items()}
    need(all(v<=by.keys() for v in waiting.values()),'unknown dependency')
    while waiting:
        ready={k for k,v in waiting.items() if not v};need(ready,'cyclic dependencies')
        waiting={k:v-ready for k,v in waiting.items() if k not in ready}
    gov=ledger['governance'];need(not gov.get('general_staging_exemption'),'invalid staging exemption')
    validate_member_standing_authority(model)
    g=evidence(model,gov.get('gov01_evidence'),'orchestrator_policy')
    need('GOV-01' in g.get('scope','') and g.get('result')=='approved' and g.get('verification_method')=='orchestrator_instruction','GOV-01 approval scope absent')
    allids=set();reqs=set()
    for c in children:
        key=c['key'];cid=c['change_id'];state=c['status'];need(state in PHASE,'unknown lifecycle state');phase=PHASE[state]
        need(c['pr_base']=='develop' and c['owner_role'],'child ownership/topology missing')
        need(not c['lifecycle'].get('staging_exempt',False),'child staging exemption invalid')
        expected={t['id'] for t in c['tasks']};prefix,count=TASKS[key]
        need(expected=={prefix+f'{n:02}' for n in range(1,count+1)} and len(expected)==len(c['tasks']),'invalid stable task IDs/accounting')
        need(model['task_states'][key].keys()==expected,'checkbox / ledger accounting differs')
        done=0
        for t in c['tasks']:
            need(t['id'] not in allids,'duplicate task ID');allids.add(t['id'])
            need(t['status'] in ('pending','complete'),'invalid task status')
            # OpenSpec tracks delivery. A checkbox never creates a receipt or permission.
            completed=model['task_states'][key][t['id']]
            recorded=t['status']=='complete'
            if recorded:
                need(completed,'task checkbox/status mismatch')
                if key in ('foundation','smtp'):need(phase>=2,'completed task before authorized Apply')
                e=evidence(model,t.get('evidence'),'task_acceptance',change=cid)
                need(e.get('task_id')==t['id'] and e.get('commands') and e.get('scope')!='proposal_fixture','task lacks acceptance evidence')
            else:
                need(t.get('evidence') is None,'pending task claims completion')
            if completed:
                # F-READY and controlled SMTP acceptance retain their original records.
                # C05 is consumed by the one-shot performance supervisor.
                if key in ('foundation','smtp') or t['id']=='C05':
                    need(recorded,'missing operational task receipt')
                done+=1
                if t['id']=='C06':
                    need(ledger['foundation']['published'] and all(model['task_states'][key][i] for i in ('C01','C02','C03','C04','C05')),
                         'C06 requires F-READY and C01-C05')
                if t['id']=='F05':need(model['rest']['contracts']['notification-rest']['state'] in ('reviewed','published'),'F05 lacks reviewed core contract')
                required_sets={'B04':['digest-directory','digest-counts'],'D01':['auth-email'],'E01':['contest-reminder']}.get(t['id'],[])
                for required in required_sets:
                    item=next(x for x in model['native']['sets'] if x['id']==required)
                    need(item.get('state')=='approved' and item.get('generation_evidence'),'adapter task completed before approved native generation')
        for r in c['requirement_ids']:need(r not in reqs,'duplicate behavioral ownership');reqs.add(r)
        # Only audit existing historical claims. Current delivery never advances PHASE.
        validate_history(model,c,phase,done)
        staged=validate_staging(model,c,phase)
        archived=model['locations'][key]=='archived'
        if key in ('foundation','smtp') or phase>=7:
            need(archived==(phase>=7),'active/archive status inconsistent')
        if archived:
            need(done==len(expected) and staged,'archive requires completed tasks and authorized staging')
        if key=='integration' and (model['task_states'][key]['I01'] or staged or archived or phase>=2):
            validate_assembly(model)
        if state=='ArchiveDeferred':need(key not in ('foundation','smtp'),'GOV-01 cannot waive independent Foundation/SMTP lifecycle')
        if key!='foundation' and (archived or staged):
            need(ledger['foundation']['published'] or key=='smtp','staging requires F-READY')
            if key in ('email','integration'):need(by['smtp']['status']=='Archived','SMTP lifecycle incomplete')
            need(done==len(expected),'staging acceptance requires completed implementation')
        if phase>=2 and key!='integration':
            for dep in c['prerequisites']:
                if dep=='foundation' and not ledger['foundation']['published']:
                    dev=model.get('dev_ready',{});approval=evidence(model,dev.get('approval'),'orchestrator_policy',dev.get('candidate_sha'))
                    need('DEV-READY' in approval.get('scope','') and key in approval.get('allowed_children',[]) and key in ('inbox','moderation','realtime'),'member Apply before F-READY / approved DEV-READY')
                    need(phase<5,'DEV-READY cannot authorize feature merge/staging/archive')
                    need(c.get('implementation_base')==dev.get('candidate_sha') and SHA.fullmatch(dev.get('candidate_sha','')),'DEV-READY exact child baseline missing')
                    need(dev.get('contract_revision')==model['rest']['contracts']['notification-rest']['revision'] and dev.get('rest_sha256')==model['rest']['contracts']['notification-rest']['sha256'],'DEV-READY contract pin mismatch')
                elif dep=='smtp':need(by[dep]['status']=='Archived','SMTP lifecycle incomplete')
                else:need(by[dep]['status']=='Archived','dependency lifecycle incomplete')
        if phase>=2 and key in ('inbox','realtime'):need('notification-rest' in c.get('contract_refs',{}),'member reviewed contract baseline absent')
        for refkey,ref in c.get('contract_refs',{}).items():contract_ref(model,refkey,ref)
        need(c.get('activation') in ('disabled / separately gated','disabled','enabled'),'invalid activation status')
        if c.get('activation')=='enabled':
            need(staged and c.get('readiness_evidence'),'activation without real readiness')
        for ref in c.get('readiness_evidence',[]):
            e=evidence(model,ref,'runtime_acceptance',change=cid)
            if c['activation']=='enabled':
                need(e.get('authorization_ref') and e.get('release_sha')==ledger['evidence'][c['receipts']['staging']]['release_sha'],
                     'activation requires authorized runtime acceptance for staged release')
            need(e.get('scope') in ('remote_runtime','managed_runtime') and not e.get('from_proposal_fixture'),'external readiness claimed from proposal fixture')
    need(len(allids)==52 and len(reqs)==12,'program accounting changed without reviewed repartition')
    f=ledger['foundation']
    if f['published']:
        c=by['foundation'];need(c['status']=='Archived','F-READY before Foundation lifecycle')
        need(SHA.fullmatch(f.get('ready_commit') or '') and f['merge_commit']==c['merge_commit'] and f['archive_commit']==c['archive_commit'],'F-READY commits incomplete')
        evidence(model,f.get('ci_evidence'),'hosted_ci',f['ready_commit'])
        need(f['staging_evidence']==c['receipts']['staging'],'F-READY staging receipt mismatch')
        e=evidence(model,f.get('publication_evidence'),'foundation_publication',f['ready_commit'])
        need(e.get('merge_sha')==f['merge_commit'] and e.get('archive_sha')==f['archive_commit'] and e.get('commands') and e.get('sql_evidence_ref'),'F-READY proof incomplete')
        sql=evidence(model,e['sql_evidence_ref'],'owning_sql_acceptance')
        need(sql.get('scope')=='owning_db' and sql.get('resource_authorization_ref') and sql.get('cleanup_verified') is True and sql.get('commands'),'F-READY lacks authorized real SQL/cleanup proof')
        required={'notification_quick_full','inbox_probe','moderation_probe','realtime_probe','disabled_composition','contract_lifecycle','reviewed_codegen'}
        need(all(e.get('checks',{}).get(k)=='passed' for k in required) and e.get('ancestry_verified') is True,'F-READY checks/ancestry incomplete')
        need(f.get('contract_refs'),'F-READY contract baseline absent')
        for k,ref in f['contract_refs'].items():contract_ref(model,k,ref)
    else:need(all(f.get(x) is None for x in ('ready_commit','merge_commit','archive_commit','ci_evidence','staging_evidence','publication_evidence')) and not f.get('contract_refs'),'unpublished Foundation claims receipts')
    if model['locations']['integration']=='archived':need(model['rest']['contracts']['notification-rest']['state']=='published','Integration archive before canonical REST publication')
    if model['rest']['contracts']['notification-rest']['state']=='published':need(by['integration']['receipts'].get('staging'),'REST published before integrated staging acceptance')
    validate_contract_lifecycle(model)
    return len(allids)
