#!/usr/bin/env python3
"""Print a verified develop base CONTAINING the publication record; never branch from pre-publication source."""
import argparse,hashlib,json,subprocess
p=argparse.ArgumentParser();p.add_argument('--ref',default='origin/develop');p.add_argument('--dev-ready',action='store_true');a=p.parse_args()
def git(*args):return subprocess.check_output(['git',*args],text=True).strip()
if a.dev_ready:
    from pathlib import Path
    root=Path(__file__).resolve().parents[2]
    dev=json.loads((root/'docs/architecture/notification/dev-ready.json').read_text())
    ledger=json.loads((root/'docs/architecture/notification/ledger.json').read_text())
    approval=ledger['evidence'].get(dev.get('approval'),{})
    assert approval.get('kind')=='orchestrator_policy' and approval.get('result')=='approved' and approval.get('verification_method')=='orchestrator_instruction' and approval.get('subject_sha')==dev['candidate_sha'] and 'DEV-READY' in approval.get('scope',''),'DEV-READY not explicitly approved'
    receipts=git('log','--reverse','--format=%H','--diff-filter=A',dev['candidate_sha']+'..HEAD','--','docs/architecture/notification/dev-ready-approval.json').splitlines()
    assert len(receipts)==1,'DEV-READY approval publication missing/ambiguous'
    base=receipts[0]
    subprocess.run(['git','merge-base','--is-ancestor',dev['candidate_sha'],base],check=True,capture_output=True)
    receipt=json.loads(git('show',base+':docs/architecture/notification/dev-ready-approval.json'))
    assert receipt['candidate_sha']==dev['candidate_sha'] and receipt['decision']=='Approve limited DEV-READY policy','DEV-READY publication differs'
    for path,pin in dev['sha256'].items():
        assert hashlib.sha256(subprocess.check_output(['git','show',base+':'+path])).hexdigest()==pin,'DEV-READY immutable pin mismatch'
    from baseline_checks import verify_check_runs
    pages=json.loads(subprocess.check_output(['gh','api','--paginate','--slurp','repos/nvawntien/astracode/commits/'+base+'/check-runs?per_page=100'],text=True))
    verify_check_runs(base,[row for page in pages for row in page['check_runs']])
    print('Limited DEV-READY only; own child Gate1/Apply still required; no merge/staging/archive/activation',file=__import__('sys').stderr)
    print(base);raise SystemExit(0)
base=git('rev-parse',a.ref+'^{commit}')
def document(path):return json.loads(git('show',base+':'+path))
m=document('docs/architecture/notification/ledger.json');f=m['foundation']
assert f['published'] and all(f.get(k) for k in ['ready_commit','merge_commit','archive_commit','ci_evidence','staging_evidence','publication_evidence','contract_refs']),'F-READY publication incomplete'
subprocess.run(['git','merge-base','--is-ancestor',f['ready_commit'],base],check=True,capture_output=True)
child=next(c for c in m['children'] if c['key']=='foundation');assert child['status']=='Archived' and child['archive_commit']==f['archive_commit'] and child['merge_commit']==f['merge_commit'] and child['receipts']['staging']==f['staging_evidence'],'Foundation lifecycle incomplete'
e=m['evidence'][f['publication_evidence']];assert e['kind']=='foundation_publication' and e['subject_sha']==f['ready_commit'] and e['result']=='passed' and not e.get('synthetic'),'publication not actual verified source evidence'
ci=m['evidence'][f['ci_evidence']];assert ci['subject_sha']==f['ready_commit'] and ci['conclusion']=='success' and ci['required_checks_passed'] is True,'ready source CI missing'
for ancestor in [f['merge_commit'],f['archive_commit']]:subprocess.run(['git','merge-base','--is-ancestor',ancestor,base],check=True,capture_output=True)
manifest=document('services/notification/contracts.json');pin=f['contract_refs']['notification-rest']
assert manifest['rest_revision']==pin['revision'] and manifest['rest_sha256']==pin['sha256'],'baseline contract pin differs'
rest=document('docs/architecture/contracts/notification/rest-contracts.json')['contracts']['notification-rest']
assert any(r['id']==pin['revision'] and r['sha256']==pin['sha256'] and r['review_evidence'] for r in rest['revisions']),'reviewed baseline missing'
for path,digest in manifest['interfaces'].items():
 data=subprocess.check_output(['git','show',base+':'+path]);assert hashlib.sha256(data).hexdigest()==digest,'shared interface baseline mismatch'
# The publication commit cannot contain its own CI receipt. Verify its actual hosted checks read-only.
from baseline_checks import verify_check_runs
pages=json.loads(subprocess.check_output(['gh','api','--paginate','--slurp','repos/nvawntien/astracode/commits/'+base+'/check-runs?per_page=100'],text=True))
verify_check_runs(base,[row for page in pages for row in page['check_runs']])
print(base)
