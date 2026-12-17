#!/usr/bin/env python3
"""PROPOSAL SNAPSHOT ONLY. Never wire this command into implementation CI."""
import subprocess
from repository import ROOT,load_repository,validate_accounting
from lifecycle import need,validate_program
model,_=load_repository();validate_program(model);validate_accounting(model)
for c in model['ledger']['children']:
    need(c['status']=='Proposed' and c['gate1']=='pending' and c['gate2']=='pending','snapshot contains implementation/gate progress')
    need(not any(model['task_states'][c['key']].values()),'snapshot has completed tasks')
need(not model['ledger']['foundation']['published'],'snapshot claims F-READY')
need(model['adr_status']=='Proposed','snapshot must not fabricate ADR0015 acceptance')
for c in model['rest']['contracts'].values():need(c['state']=='draft' and c['publication_evidence'] is None,'snapshot claims contract acceptance/publication')
blocked=['services','workers','pkg','proto','envoy','infra','.github','docs/product','openspec/specs','docs/architecture/contracts/openapi']
changed=subprocess.check_output(['git','diff','5d60b1f851f82958e49eba6fa1215951950cf720','--name-only','--',*blocked],cwd=ROOT,text=True)
new=subprocess.check_output(['git','ls-files','--others','--exclude-standard','--',*blocked],cwd=ROOT,text=True)
need(not changed and not new,'proposal snapshot includes unauthorized runtime/canonical/CI scope')
print('PASS proposal-only snapshot: 0/52, all child gates pending, no runtime scope, ADR0015 Proposed, REST drafts unpublished, F-READY unpublished')
