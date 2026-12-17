"""Repository-shaped synthetic lifecycle checks; no actual archive, tasks or receipts are modified."""
import copy,json,re,shutil,subprocess,sys,tempfile,unittest
from pathlib import Path
from repository import ROOT,load_repository,location,rest_path,validate_sources_and_docs,validate_accounting,verify_source_checkpoint
from lifecycle import validate_program
from test_lifecycle import Fixture
from archive_links import repair_moved_links

class RepositoryShape(unittest.TestCase):
    def snapshot(self,target):
        # Copy only tracked/nonignored source files, never secrets, .git, node_modules or generated caches.
        names=subprocess.check_output(['git','ls-files','--cached','--others','--exclude-standard'],cwd=ROOT,text=True).splitlines()
        for name in set(names):
            source=ROOT/name
            if not source.is_file():continue
            dest=target/name;dest.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(source,dest)

    def test_actual_tree_loads_with_child_owned_records(self):
        with tempfile.TemporaryDirectory(prefix='m110-repository-') as folder:
            root=Path(folder);self.snapshot(root);model,_=load_repository(root)
            validate_program(model);validate_accounting(model);validate_sources_and_docs(model)
            for c in model['ledger']['children']:
                record=json.loads((root/c['task_evidence_path']).read_text())
                self.assertEqual(set(record['tasks']),{t['id'] for t in c['tasks']})

    def test_approved_digest_recovery_scenarios_cannot_be_silently_dropped(self):
        with tempfile.TemporaryDirectory(prefix='m110-repository-') as folder:
            root=Path(folder);self.snapshot(root)
            path=location(root/'openspec/changes','add-moderation-notifications')/'specs/notification/spec.md'
            text=path.read_text();self.assertIn('#### Scenario: Commit races with cutoff cancellation',text)
            path.write_text(text.split('#### Scenario: Commit races with cutoff cancellation')[0])
            model,_=load_repository(root)
            with self.assertRaisesRegex(ValueError,'behavioral accounting'):validate_accounting(model)

    def test_official_archive_in_isolated_repository_preserves_validators_and_links(self):
        with tempfile.TemporaryDirectory(prefix='m110-repository-') as folder:
            root=Path(folder);self.snapshot(root);model,_=load_repository(root)
            ledger_path=root/'docs/architecture/notification/ledger.json';ledger=json.loads(ledger_path.read_text())
            child=next(c for c in ledger['children'] if c['key']=='foundation')
            old=root/'openspec/changes/add-notifications-core'
            current=location(root/'openspec/changes',child['change_id'])
            if current!=old:
                current.rename(old);repair_moved_links(current,old)
            # Deliberately synthetic immutable receipts, never written into the real repository.
            synthetic=Fixture();synthetic.foundation(publish=ledger['foundation']['published'] or any(c['key']!='foundation' and c['status'] not in ('Proposed','Gate1Approved') for c in ledger['children']));f=synthetic.child('foundation')
            for key in ['status','gate1','gate1_sha','gate2','head_sha','history','receipts','merge_commit','archive_commit']:
                child[key]=copy.deepcopy(f[key])
            child['status']='ArchivePrepared';child['history']=child['history'][:-1];child['archive_commit']=None;child['receipts']['archive']=None
            ledger['evidence'].update(synthetic.m['ledger']['evidence'])
            ledger['foundation']=copy.deepcopy(synthetic.m['ledger']['foundation'])
            # Publication cannot precede archive; this fixture performs only the archive-preparation step.
            ledger['foundation'].update(published=False,ready_commit=None,merge_commit=None,archive_commit=None,ci_evidence=None,staging_evidence=None,publication_evidence=None,contract_refs={})
            ledger_path.write_text(json.dumps(ledger))
            records=json.loads((root/child['task_evidence_path']).read_text())
            for task in f['tasks']:records['tasks'][task['id']]={k:task[k] for k in ['status','evidence']}
            (root/child['task_evidence_path']).write_text(json.dumps(records))
            taskfile=old/'tasks.md';taskfile.write_text(re.sub(r'^- \[[ xX]\]', '- [x]',taskfile.read_text(),flags=re.M))
            result=subprocess.run(['openspec','archive','add-notifications-core','--skip-specs','--yes'],cwd=root,text=True,capture_output=True)
            self.assertEqual(result.returncode,0,result.stdout+result.stderr)
            archived=location(root/'openspec/changes',child['change_id']);self.assertNotEqual(archived,old)
            repair_moved_links(old,archived)
            # After the isolated official move, model a synthetic completed archive receipt.
            for key in ['status','history','receipts','archive_commit']:child[key]=copy.deepcopy(f[key])
            ledger['foundation']=copy.deepcopy(synthetic.m['ledger']['foundation'])
            if ledger['foundation']['published']:
                rest=json.loads((root/'docs/architecture/contracts/notification/rest-contracts.json').read_text())['contracts']['notification-rest']
                ledger['foundation']['contract_refs']={'notification-rest':{'revision':rest['revision'],'sha256':rest['sha256']}}
            ledger_path.write_text(json.dumps(ledger))
            shaped,paths=load_repository(root);shaped['synthetic_fixture']=True
            validate_program(shaped)
            validate_accounting(shaped);validate_sources_and_docs(shaped)
            self.assertTrue(paths['notification-rest'].is_file());self.assertFalse(old.exists())
            checked=subprocess.run([sys.executable,str(root/'docs/architecture/contracts/notification/checks/validate-contracts.py')],cwd=root,text=True,capture_output=True)
            self.assertEqual(checked.returncode,0,checked.stdout+checked.stderr)
            # Real CLI must not accept synthetic archive receipts as actual approval.
            checked=subprocess.run([sys.executable,str(root/'docs/architecture/contracts/notification/checks/validate-lifecycle.py')],cwd=root,text=True,capture_output=True)
            self.assertNotEqual(checked.returncode,0)

    def test_unapproved_native_generation_fails_in_repository_shape(self):
        with tempfile.TemporaryDirectory(prefix='m110-repository-') as folder:
            root=Path(folder);self.snapshot(root)
            path=root/'docs/architecture/contracts/notification/contract-sets.json';sets=json.loads(path.read_text())
            selected=next(x for x in sets['sets'] if x['id']=='auth-email');selected.update(state='draft',review_evidence=None,generation_evidence=None,approved_hashes={});path.write_text(json.dumps(sets))
            before={str(p.relative_to(root)):p.read_bytes() for p in (root/'pkg/pb').rglob('*.go')}
            result=subprocess.run([sys.executable,str(root/'scripts/notification/generate-contracts.py'),'--set','auth-email'],cwd=root,text=True,capture_output=True)
            self.assertNotEqual(result.returncode,0)
            self.assertEqual(before,{str(p.relative_to(root)):p.read_bytes() for p in (root/'pkg/pb').rglob('*.go')})

    def test_onboarding_checks_the_publication_base_not_only_its_ancestor(self):
        import importlib.util
        spec=importlib.util.spec_from_file_location('baseline_checks',ROOT/'scripts/notification/baseline_checks.py');module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
        source='1'*40;rows=[dict(id=n,name=name,head_sha=source,status='completed',conclusion='success') for n,name in enumerate(module.REQUIRED)]
        module.verify_check_runs(source,rows)
        rows[-1]['head_sha']='2'*40
        with self.assertRaises(AssertionError):module.verify_check_runs(source,rows)
        rows[-1]['head_sha']=source;rows[-1]['conclusion']='failure'
        with self.assertRaises(AssertionError):module.verify_check_runs(source,rows)

    def test_half_task_update_or_foreign_record_is_rejected(self):
        with tempfile.TemporaryDirectory(prefix='m110-repository-') as folder:
            root=Path(folder);self.snapshot(root);model,_=load_repository(root)
            c=next(c for c in model['ledger']['children'] if c['key']=='inbox')
            record=root/c['task_evidence_path'];data=json.loads(record.read_text());data['change_id']='unrelated';record.write_text(json.dumps(data))
            with self.assertRaises(ValueError):load_repository(root)

    def test_openspec_progress_needs_no_duplicate_receipt_or_session_log(self):
        with tempfile.TemporaryDirectory(prefix='m110-repository-') as folder:
            root=Path(folder)
            self.snapshot(root)
            # Isolate this case from future Inbox progress and archive placement.
            changes=root/'openspec/changes'
            change=location(changes,'add-notification-inbox')
            if change.parent.name=='archive':
                change=change.rename(changes/'add-notification-inbox')
            (change/'progress.md').unlink(missing_ok=True)
            ledger=root/'docs/architecture/notification/ledger.json'
            data=json.loads(ledger.read_text())
            child=next(c for c in data['children'] if c['key']=='inbox')
            proposal=Fixture().child('inbox')
            for key in ('status','gate1','gate1_sha','gate2','head_sha','history','receipts','merge_commit','archive_commit','activation','readiness_evidence'):
                child[key]=proposal[key]
            ledger.write_text(json.dumps(data))
            record=root/child['task_evidence_path']
            data=json.loads(record.read_text())
            for task in data['tasks'].values():
                task.update(status='pending',evidence=None)
            record.write_text(json.dumps(data))
            tasks=change/'tasks.md'
            original=tasks.read_text().replace('- [x]','- [ ]')
            tasks.write_text(original.replace('- [ ] 1.4 A04','- [x] 1.4 A04'))
            model,_=load_repository(root)
            self.assertTrue(model['task_states']['inbox']['A04'])
            validate_program(model)
            validate_accounting(model)
            inbox=next(c for c in model['ledger']['children'] if c['key']=='inbox')
            self.assertIsNone(inbox['tasks'][3]['evidence'])
            self.assertNotEqual(inbox['activation'],'enabled')
            archive=root/'openspec/changes/archive/2099-01-01-add-notification-inbox'
            change.rename(archive)
            with self.assertRaisesRegex(ValueError,'open tasks'):
                load_repository(root)
            tasks=archive/'tasks.md'
            tasks.write_text(tasks.read_text().replace('- [ ]','- [x]'))
            model,_=load_repository(root)
            with self.assertRaisesRegex(ValueError,'authorized staging'):
                validate_program(model)
            self.assertEqual(model['locations']['inbox'],'archived')

    def test_foundation_checkbox_cannot_invalidate_accepted_record(self):
        with tempfile.TemporaryDirectory(prefix='m110-repository-') as folder:
            root=Path(folder);self.snapshot(root);model,_=load_repository(root)
            file=location(root/'openspec/changes','add-notifications-core')/'tasks.md'
            text=file.read_text()
            text=re.sub(r'(?m)^- \[([ xX])\]( \d+\.\d+ F01\b)',lambda m:'- ['+(' ' if m[1].lower()=='x' else 'x')+']'+m[2],text)
            file.write_text(text)
            with self.assertRaises(ValueError):validate_program(load_repository(root)[0])

    def test_receipt_commit_may_follow_covered_source_but_code_change_may_not(self):
        with tempfile.TemporaryDirectory(prefix='m110-receipt-git-') as folder:
            root=Path(folder)
            def git(*args):return subprocess.check_output(['git',*args],cwd=root,text=True,stderr=subprocess.DEVNULL).strip()
            git('init');git('config','user.name','Synthetic receipt fixture');git('config','user.email','synthetic@example.invalid')
            (root/'runtime.go').write_text('synthetic implementation');git('add','.');git('commit','-m','synthetic implementation');source=git('rev-parse','HEAD')
            (root/'receipt.json').write_text(json.dumps({'verified_source':source}));git('add','.');git('commit','-m','synthetic later receipt')
            verify_source_checkpoint(root,source,['runtime.go','receipt.json'],['receipt.json'])
            self.assertNotEqual(source,git('rev-parse','HEAD'))
            (root/'runtime.go').write_text('unreviewed changed implementation')
            with self.assertRaises(ValueError):verify_source_checkpoint(root,source,['runtime.go','receipt.json'],['receipt.json'])

if __name__=='__main__':unittest.main()
