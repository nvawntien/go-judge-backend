"""Synthetic in-memory receipts only. Never writes task ticks, reviews or publication to the repository."""
import json,tempfile,unittest
from pathlib import Path
from lifecycle import validate_program,validate_contract_lifecycle,PHASE
from repository import location,rest_path,validate_immutable_sources,digest

T='2099-01-01T00:00:00Z'
class Fixture:
    def __init__(self):
        self.m=json.loads((Path(__file__).parent/'fixtures/lifecycle-proposal.json').read_text());self.n=0
    def child(self,key):return next(c for c in self.m['ledger']['children'] if c['key']==key)
    def ev(self,kind,key=None,sha='1'*40,**extra):
        self.n+=1;ref='synthetic-'+str(self.n)
        e={'kind':kind,'subject_sha':sha,'reference':'https://example.invalid/synthetic/'+ref,'verified_by':'synthetic-accountable-owner','verified_at':T,'verification_method':'owner_verified_hosted','result':'approved' if kind.endswith('review') or kind.endswith('authorization') else 'passed','scope':'implementation','synthetic':True,'reviewer':'synthetic-independent-reviewer','author':'synthetic-change-author'}
        if key:e['change_id']=self.child(key)['change_id']
        if kind=='hosted_ci':e.update(conclusion='success',required_checks_passed=True)
        e.update(extra);self.m['ledger']['evidence'][ref]=e;return ref
    def step(self,key,to,ref):
        c=self.child(key);c['history'].append({'from':c['status'],'to':to,'evidence':ref,'at':T});c['status']=to
    def review_rest(self):
        c=self.m['rest']['contracts']['notification-rest'];r=c['revisions'][-1]
        r['review_evidence']=self.ev('contract_review',artifact_sha256=r['sha256'],operation_ids=r['operation_ids'],contributors=r['affected_contributors']);c['state']='reviewed'
    def approve(self,key):
        c=self.child(key);c['gate1']='approved';c['gate1_sha']='1'*40
        c['receipts']['gate1']=self.ev('gate1_review',key);self.step(key,'Gate1Approved',c['receipts']['gate1'])
    def start(self,key):
        c=self.child(key);c['head_sha']='2'*40;c['receipts']['apply_authorization']=self.ev('apply_authorization',key)
        self.step(key,'Implementing',c['receipts']['apply_authorization'])
        if key in ('inbox','realtime'):
            r=self.m['rest']['contracts']['notification-rest'];c['contract_refs']={'notification-rest':{'revision':r['revision'],'sha256':r['sha256']}}
    def task(self,key,index):
        c=self.child(key);t=c['tasks'][index];t['status']='complete';t['evidence']=self.ev('task_acceptance',key,'2'*40,task_id=t['id'],commands=['synthetic owned test — not actually executed'])
        self.m['task_states'][key][t['id']]=True
    def complete(self,key):
        for n in range(len(self.child(key)['tasks'])):self.task(key,n)
        self.step(key,'Implemented',self.child(key)['tasks'][-1]['evidence'])
    def merge(self,key):
        c=self.child(key);c['gate2']='approved';c['receipts']['gate2']=self.ev('gate2_review',key,'2'*40);c['receipts']['ci']=self.ev('hosted_ci',key,'2'*40)
        self.step(key,'Gate2Approved',c['receipts']['gate2']);c['merge_commit']='3'*40
        c['receipts']['merge']=self.ev('merge',key,'3'*40,head_sha=c['head_sha'],merge_sha=c['merge_commit']);self.step(key,'Merged',c['receipts']['merge'])
    def stage(self,key):
        c=self.child(key);c['receipts']['staging']=self.ev('staging',key,'4'*40,covered_merge_sha=c['merge_commit'],release_sha='4'*40,authorization_ref='https://example.invalid/approved-window',scenario_refs=c['requirement_ids'] or ['synthetic-foundation-health'])
        self.step(key,'Staged',c['receipts']['staging'])
    def prepare_archive(self,key):
        c=self.child(key);c['receipts']['archive_authorization']=self.ev('archive_authorization',key,'4'*40)
        self.step(key,'ArchivePrepared',c['receipts']['archive_authorization']);self.m['locations'][key]='archived'
    def archive(self,key):
        c=self.child(key);c['archive_commit']='5'*40;c['receipts']['archive']=self.ev('archive',key,'5'*40,archive_sha=c['archive_commit']);self.step(key,'Archived',c['receipts']['archive'])
    def foundation(self,publish=True):
        self.review_rest();self.approve('foundation');self.start('foundation');self.complete('foundation');self.merge('foundation');self.stage('foundation');self.prepare_archive('foundation');self.archive('foundation')
        if publish:
            c=self.child('foundation');f=self.m['ledger']['foundation'];r=self.m['rest']['contracts']['notification-rest']
            f.update(published=True,ready_commit='6'*40,merge_commit=c['merge_commit'],archive_commit=c['archive_commit'],ci_evidence=self.ev('hosted_ci',sha='6'*40),staging_evidence=c['receipts']['staging'],contract_refs={'notification-rest':{'revision':r['revision'],'sha256':r['sha256']}})
            f['publication_evidence']=self.ev('foundation_publication',sha='6'*40,merge_sha=c['merge_commit'],archive_sha=c['archive_commit'],commands=['synthetic A/B/C probes'],sql_evidence_ref=self.ev('owning_sql_acceptance',sha='2'*40,scope='owning_db',resource_authorization_ref='https://example.invalid/synthetic-resource-approval',cleanup_verified=True,commands=['synthetic SQL proof']),checks={k:'passed' for k in ['notification_quick_full','inbox_probe','moderation_probe','realtime_probe','disabled_composition','contract_lifecycle','reviewed_codegen']},ancestry_verified=True)
    def adr(self):
        d=self.m['ledger']['adrs']['ADR-0015'];self.m['adr_status']='Accepted';self.m['adr_hash']='a'*64
        d.update(status='Accepted',accepted_sha256=self.m['adr_hash'],architecture_review=self.ev('architecture_review',artifact_sha256=self.m['adr_hash']),auth_owner_review=self.ev('auth_owner_review',artifact_sha256=self.m['adr_hash']),acceptance_evidence=self.ev('adr_acceptance',artifact_sha256=self.m['adr_hash']))
    def natives(self):
        self.adr()
        for s in self.m['native']['sets']:
            s['state']='approved';s['approved_hashes']=self.m['native_hashes'][s['id']]
            s['review_evidence']=self.ev('native_review',artifact_hashes=s['approved_hashes'])
            if s['id']!='notification-core':s['generation_evidence']=self.ev('native_generation',source_hashes=s['approved_hashes'])
    def publication(self):
        self.foundation();self.natives()
        self.approve('smtp');self.start('smtp');self.complete('smtp');self.merge('smtp');self.stage('smtp');self.prepare_archive('smtp');self.archive('smtp')
        for key in ['inbox','moderation','realtime','email','reminder','integration']:
            self.approve(key);self.start(key);self.complete(key);self.merge(key)
        self.stage('integration')
        c=self.m['rest']['contracts']['notification-rest'];c['state']='published';c['publication_evidence']=self.ev('contract_publication',artifact_sha256=c['sha256'],integrated_behavior_verified=True)
        self.m['contract_paths']['notification-rest']=c['canonical_path'];self.m['notification_authorities']=[c['canonical_path']]
    def check(self):validate_program(self.m)

class ProductDelivery(unittest.TestCase):
    def test_assembly_uses_reviewed_contracts_without_child_phase_advancement(self):
        f=Fixture();f.foundation();f.natives()
        f.m['task_states']['integration']['I01']=True
        f.check()
        for key in f.child('integration')['prerequisites']:
            self.assertEqual(f.child(key)['status'],'Proposed')
            self.assertIsNone(f.child(key)['receipts']['merge'])
        with tempfile.TemporaryDirectory() as folder:
            f.m['root']=Path(folder)
            from lifecycle import validate_assembly
            with self.assertRaisesRegex(ValueError,'missing assembly source'):validate_assembly(f.m)
            del f.m['root']
        next(s for s in f.m['native']['sets'] if s['id']=='auth-email')['generation_evidence']=None
        with self.assertRaisesRegex(ValueError,'approved native generation'):f.check()

    def test_assembly_accepts_rest_only_core_and_rejects_wrong_pin(self):
        f=Fixture();f.foundation();f.natives()
        core=next(s for s in f.m['native']['sets'] if s['id']=='notification-core')
        self.assertIsNone(core.get('generation_evidence'))
        f.m['task_states']['integration']['I01']=True
        f.check()
        core['approved_hashes']={'@notification-rest':'0'*64}
        with self.assertRaisesRegex(ValueError,'approved REST core'):f.check()

    def test_c05_operational_record_without_gate_history(self):
        f=Fixture();f.foundation();f.task('realtime',4);f.check()
        f.m['task_states']['realtime']['C06']=True
        with self.assertRaisesRegex(ValueError,'C01-C05'):f.check()

    def test_archive_needs_staging_but_grants_no_activation(self):
        f=Fixture();f.foundation();c=f.child('inbox')
        for task in f.m['task_states']['inbox']:f.m['task_states']['inbox'][task]=True
        f.m['locations']['inbox']='archived'
        with self.assertRaisesRegex(ValueError,'authorized staging'):f.check()
        c['receipts']['staging']=f.ev('staging','inbox',covered_merge_sha='3'*40,release_sha='4'*40,
                                     authorization_ref='synthetic-window',scenario_refs=['inbox'])
        f.check()
        self.assertIsNone(c['receipts']['archive_authorization'])
        self.assertIsNone(c['receipts']['merge'])
        c['activation']='enabled'
        with self.assertRaisesRegex(ValueError,'real readiness'):f.check()
        c['readiness_evidence']=[f.ev('runtime_acceptance','inbox',scope='managed_runtime',release_sha='4'*40)]
        with self.assertRaisesRegex(ValueError,'authorized runtime'):f.check()

    def test_integration_staging_requires_controlled_smtp(self):
        f=Fixture();f.foundation();f.natives()
        f.child('integration')['receipts']['staging']=f.ev('staging','integration',covered_merge_sha='3'*40,
            release_sha='4'*40,authorization_ref='synthetic-window',scenario_refs=['integration'])
        with self.assertRaisesRegex(ValueError,'SMTP lifecycle'):f.check()

class Positive(unittest.TestCase):
    def test_original_0_of_52(self):Fixture().check()
    def test_foundation_gate1_before_apply(self):
        f=Fixture();f.approve('foundation');f.check()
    def test_first_task_with_evidence(self):
        f=Fixture();f.approve('foundation');f.start('foundation');f.task('foundation',0);f.check()
    def test_partial_foundation(self):
        f=Fixture();f.approve('foundation');f.start('foundation');[f.task('foundation',i) for i in range(3)];f.check()
    def test_all_foundation_tasks(self):
        f=Fixture();f.review_rest();f.approve('foundation');f.start('foundation');f.complete('foundation');f.check()
    def test_gate2_approved(self):
        f=Fixture();f.review_rest();f.approve('foundation');f.start('foundation');f.complete('foundation');f.merge('foundation');c=f.child('foundation');c['history'].pop();c['status']='Gate2Approved';c['receipts']['merge']=None;c['merge_commit']=None;f.check()
    def test_merged_not_staged(self):
        f=Fixture();f.foundation(False);c=f.child('foundation');c['history']=c['history'][:5];c['status']='Merged';c['archive_commit']=None;c['receipts']['archive']=None;c['receipts']['archive_authorization']=None;c['receipts']['staging']=None;f.m['locations']['foundation']='active';f.check()
    def test_staged(self):
        f=Fixture();f.foundation(False);c=f.child('foundation');c['history']=c['history'][:6];c['status']='Staged';c['archive_commit']=None;c['receipts']['archive']=None;c['receipts']['archive_authorization']=None;f.m['locations']['foundation']='active';f.check()
    def test_archive_prepared_before_merge_receipt(self):
        f=Fixture();f.foundation(False);c=f.child('foundation');c['history'].pop();c['status']='ArchivePrepared';c['archive_commit']=None;c['receipts']['archive']=None;f.check()
    def test_foundation_archived(self):
        f=Fixture();f.foundation(False);f.check()
    def test_published_foundation_receipts(self):
        f=Fixture();f.foundation();f.check()
    def test_member_independent_progress(self):
        f=Fixture();f.foundation();f.approve('inbox');f.start('inbox');f.task('inbox',0);f.check();self.assertEqual(f.child('moderation')['status'],'Proposed')
    def test_reviewed_feature_deferred_archive_under_gov01(self):
        f=Fixture();f.foundation();f.approve('inbox');f.start('inbox');f.complete('inbox');f.merge('inbox');f.step('inbox','ArchiveDeferred','policy-GOV-01');f.check()
    def test_accepted_adr0015_with_reviews(self):
        f=Fixture();f.adr();f.check()
    def test_finalized_openapi_canonical_reference(self):
        f=Fixture();f.publication();f.check()
    def test_native_generation_after_review(self):
        f=Fixture();f.natives();f.check()

class Negative(unittest.TestCase):
    def reject(self,f):
        with self.assertRaises(ValueError):f.check()
    def test_completed_without_evidence(self):
        f=Fixture();f.approve('foundation');f.start('foundation');f.task('foundation',0);f.child('foundation')['tasks'][0]['evidence']=None;self.reject(f)
    def test_invalid_task_id(self):
        f=Fixture();f.child('foundation')['tasks'][0]['id']='F99';self.reject(f)
    def test_consistently_renamed_invalid_task_id(self):
        f=Fixture();f.child('foundation')['tasks'][0]['id']='F99';f.m['task_states']['foundation']['F99']=f.m['task_states']['foundation'].pop('F01');self.reject(f)
    def test_duplicate_accounting(self):
        f=Fixture();f.child('foundation')['tasks'][1]['id']='F01';self.reject(f)
    def test_status_string_without_review(self):
        f=Fixture();f.child('foundation')['status']='Gate1Approved';self.reject(f)
    def test_openspec_alone_cannot_satisfy_measurement_or_native_gates(self):
        for key,task in [('realtime','C05'),('moderation','B04'),('email','D01'),('reminder','E01')]:
            with self.subTest(task=task):
                f=Fixture()
                f.m['task_states'][key][task]=True
                self.reject(f)

    def test_checked_task_before_apply_authorization(self):
        f=Fixture();f.approve('foundation');f.task('foundation',0);self.reject(f)
    def test_invalid_transition(self):
        f=Fixture();f.approve('foundation');f.child('foundation')['history'][0]['to']='Merged';self.reject(f)
    def test_f_ready_missing_receipts(self):
        f=Fixture();f.m['ledger']['foundation']['published']=True;self.reject(f)
    def test_f_ready_missing_sql_proof(self):
        f=Fixture();f.foundation();e=f.m['ledger']['evidence'][f.m['ledger']['foundation']['publication_evidence']];e.pop('sql_evidence_ref');self.reject(f)
    def test_duplicate_requirement(self):
        f=Fixture();f.child('realtime')['requirement_ids'].append('NC-02');self.reject(f)
    def test_cycle(self):
        f=Fixture();f.child('foundation')['prerequisites']=['inbox'];self.reject(f)
    def test_invalid_dependency(self):
        f=Fixture();f.child('inbox')['prerequisites']=['unknown'];self.reject(f)
    def test_bad_frozen_contract_revision(self):
        f=Fixture();f.foundation();f.m['ledger']['foundation']['contract_refs']['notification-rest']['revision']='missing';self.reject(f)
    def test_duplicate_openapi_authorities(self):
        f=Fixture();f.m['notification_authorities'].append('duplicate/notification.openapi.yaml');self.reject(f)
    def test_silent_openapi_edit(self):
        f=Fixture();f.m['contract_hashes']['notification-rest']='0'*64;self.reject(f)
    def test_unapproved_native_generation(self):
        f=Fixture();f.m['generated_sets']['auth-email']=True;self.reject(f)
    def test_adr_acceptance_without_owner_review(self):
        f=Fixture();f.adr();f.m['ledger']['adrs']['ADR-0015']['auth_owner_review']=None;self.reject(f)
    def test_adr_review_does_not_cover_accepted_artifact(self):
        f=Fixture();f.adr();ref=f.m['ledger']['adrs']['ADR-0015']['auth_owner_review'];f.m['ledger']['evidence'][ref]['artifact_sha256']='b'*64;self.reject(f)
    def test_silent_accepted_adr_edit(self):
        f=Fixture();f.adr();f.m['adr_hash']='b'*64;self.reject(f)
    def test_fixture_cannot_claim_remote_readiness(self):
        f=Fixture();f.foundation();f.approve('inbox');f.start('inbox');f.complete('inbox');f.merge('inbox');f.stage('inbox');c=f.child('inbox');c['activation']='enabled';c['readiness_evidence']=[f.ev('runtime_acceptance','inbox',scope='proposal_fixture',from_proposal_fixture=True)];self.reject(f)
    def test_invalid_staging_exemption(self):
        f=Fixture();f.m['ledger']['governance']['general_staging_exemption']=True;self.reject(f)
    def test_foundation_gov01_archive_shortcut(self):
        f=Fixture();f.foundation(False);c=f.child('foundation');c['history']=c['history'][:5];c['status']='Merged';c['archive_commit']=None;c['receipts']['archive']=None;f.m['locations']['foundation']='active';f.step('foundation','ArchiveDeferred','policy-GOV-01');self.reject(f)
    def test_gate2_stale_head(self):
        f=Fixture();f.foundation(False);f.child('foundation')['head_sha']='9'*40;self.reject(f)
    def test_required_ci_not_passed(self):
        f=Fixture();f.foundation(False);ref=f.child('foundation')['receipts']['ci'];f.m['ledger']['evidence'][ref]['required_checks_passed']=False;self.reject(f)
    def test_synthetic_receipt_in_real_ledger(self):
        f=Fixture();f.approve('foundation');f.m.pop('synthetic_fixture');self.reject(f)
    def test_published_openapi_before_integration(self):
        f=Fixture();f.review_rest();c=f.m['rest']['contracts']['notification-rest'];c['state']='published';c['publication_evidence']=f.ev('contract_publication',artifact_sha256=c['sha256'],integrated_behavior_verified=True);f.m['contract_paths']['notification-rest']=c['canonical_path'];f.m['notification_authorities']=[c['canonical_path']];self.reject(f)

class Resolution(unittest.TestCase):
    def test_active_then_archived(self):
        with tempfile.TemporaryDirectory() as t:
            p=Path(t);(p/'probe').mkdir();self.assertEqual(location(p,'probe'),p/'probe');(p/'archive').mkdir();(p/'probe').rename(p/'archive/2099-01-01-probe');self.assertEqual(location(p,'probe'),p/'archive/2099-01-01-probe')
    def test_duplicate_active_archived(self):
        with tempfile.TemporaryDirectory() as t:
            p=Path(t);(p/'probe').mkdir();(p/'archive/2099-01-01-probe').mkdir(parents=True)
            with self.assertRaises(ValueError):location(p,'probe')
    def test_missing_or_ambiguous_archive(self):
        with tempfile.TemporaryDirectory() as t:
            p=Path(t)
            with self.assertRaises(ValueError):location(p,'probe')
            for d in ['2099-01-01-probe','2099-01-02-probe']:(p/'archive'/d).mkdir(parents=True)
            with self.assertRaises(ValueError):location(p,'probe')
    def test_foundation_archive_keeps_shared_draft_and_publication_moves_once(self):
        with tempfile.TemporaryDirectory() as t:
            p=Path(t);change=p/'openspec/changes';(change/'add-notifications-core').mkdir(parents=True);draft=change/'integrate-notifications-core/contracts/notification.openapi.yaml';draft.parent.mkdir(parents=True);draft.write_text('synthetic API')
            entry={'state':'draft','owner_change':'integrate-notifications-core','draft_relative_path':'contracts/notification.openapi.yaml','canonical_path':'docs/architecture/contracts/openapi/notification.yaml'}
            (change/'archive').mkdir();(change/'add-notifications-core').rename(change/'archive/2099-01-01-add-notifications-core')
            self.assertEqual(rest_path(p,entry),draft);canonical=p/entry['canonical_path'];canonical.parent.mkdir(parents=True);draft.rename(canonical);entry['state']='published';self.assertEqual(rest_path(p,entry),canonical);self.assertFalse(draft.exists())

class FocusedCorrections(unittest.TestCase):
    def reopened(self,kind='correction_authorization',verdict='REQUEST_CHANGES'):
        f=Fixture();f.review_rest();f.approve('foundation');f.start('foundation');f.complete('foundation')
        ref=f.ev(kind,'foundation','2'*40,review_verdict=verdict)
        f.step('foundation','Implementing',ref);f.child('foundation')['history'][-1]['reviewed_sha']='2'*40
        c=f.child('foundation');c['tasks'][1].update(status='pending',evidence=None)
        f.m['task_states']['foundation']['F02']=False
        return f
    def test_reviewed_implementation_can_reopen_with_focused_authority(self):self.reopened().check()
    def test_reopened_tasks_can_complete_with_new_evidence(self):
        f=self.reopened();f.task('foundation',1)
        f.step('foundation','Implemented',f.child('foundation')['tasks'][1]['evidence']);f.check()
    def test_reopen_requires_explicit_correction_kind(self):
        with self.assertRaisesRegex(ValueError,'focused correction'):self.reopened('apply_authorization').check()
    def test_reopen_requires_request_changes(self):
        with self.assertRaisesRegex(ValueError,'focused correction'):self.reopened(verdict='PASS').check()

class ImmutableBoundaries(unittest.TestCase):
    def check_corruption(self,target):
        with tempfile.TemporaryDirectory() as t:
            p=Path(t);(p/'event.json').write_text('synthetic accepted event');(p/'adr.md').write_text('synthetic Accepted ADR')
            baseline={'event_files':{'event.json':digest((p/'event.json').read_bytes())},'accepted_adrs':{'adr.md':digest((p/'adr.md').read_bytes())},'canonical_requirements':{}}
            validate_immutable_sources(p,baseline)
            (p/target).write_text('unreviewed silent modification')
            with self.assertRaises(ValueError):validate_immutable_sources(p,baseline)
    def test_accepted_event_change_rejected(self):self.check_corruption('event.json')
    def test_accepted_adr_change_rejected(self):self.check_corruption('adr.md')

if __name__=='__main__':unittest.main()
