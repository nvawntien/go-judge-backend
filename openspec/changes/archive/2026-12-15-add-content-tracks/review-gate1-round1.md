---
change: add-content-tracks
gate: 1
round: 1
status: request-changes
reviewed_commit: 9e3dd435c8dd81e61b1b6ebc5bd29eafa6f8c6db
reviewed_base: 2c557509c460717bf43b08d9a63942b4fd3c906b
---

# Gate 1 Round 1 — author correction disposition

The independent verdict remains **REQUEST_CHANGES**. This is the author's response and evidence record, not an independent review, Gate 1 approval or implementation acceptance. Request independent **Gate 1 Round 2** at the corrected PR head.

Latest fetched/merged base: `a395294d89933c96354ab38512609b1d08178a39`. PR #86 is now merged; Accepted ADR-0007 at `6a59b7329cc0ac7e539a339025ac58c3315c5c94` is in that baseline. M0-14 remains draft at committed `4f1cef3edc245fea5453b6092407de61e260e8af` (5/8 tasks, native/resource acceptance incomplete). M1-06 remains unmerged at `2347b5df77e96be1207c9b94f1a2bed9f59774df`. Other worktrees were not edited.

## Finding-by-finding response

| Finding | Proposed correction and artifact evidence | Executed evidence vs future acceptance |
|---|---|---|
| M1-03-G1-01 P1 | Withdraw staff premium judging. GetProblem admission and defensive Submission response validation deny premium for every role. Staff inspection uses existing independent HTTP paths only. Design A16/A17 require zero Judge calls and zero Submission/Attempt/Outbox/event effects; A18–A21/A24 cover history/detail, tickets/events, rejudge, aggregates and workers. No runtime premium creates; DSA-only storage CHECK plus immutable track preserves zero premium secondary data. Inventory violation blocks release; no history redesign. | Read CreateSubmission/Run/history/detail/rejudge/ticket/profile sources; reconciled proposal/design/deltas/contracts/tasks. Feature effect assertions are **future tests**, not executed successes. |
| M1-03-G1-02 P1 | Replace procedural all-fleet fence with explicit temporary DSA-only database CHECK alongside enum constraint, plus all-role premium creation rejection. No runtime premium draft rollout; test fixtures isolate constraint exceptions. Specify migration/drain/stop old Problem→new Problem health/track→strict consumers, five-row compatibility matrix, unsupported old-server/new-consumer 503, DSA smoke and guarded reverse-order rollback/forward-fix. No infrastructure/config framework. | Static artifact checks verify matrix/contract consistency; database/cutover and DSA feature acceptance remain future task 1.2/4.1 evidence. Revised P3/storage fence require Round 2 review. |
| M1-03-G1-03 P2 | Preserve “Contributor reads another author's problem” heading; qualify its Forbidden outcome to DSA. Add premium owner/non-owner × Hidden/mistakenly Published uniform NotFound scenario. Contracts require track denial before ownership-specific error. | Static check preserves canonical modified-scenario headings; actual HTTP matrix A04/A05 is future acceptance. |
| M1-03-G1-04 P2 | Use verified gateway role claims. Document eligible refresh retains token role, role assignment does not invalidate current sessions. Matrix A23 uses valid new User credentials, separately invalidated old credentials and still-valid staff token; all roles denied premium admission. No Auth/JWT/refresh behavior changed. | Read canonical identity-session role/refresh/session behavior. Source/doc reconciliation only; no role-change feature test claim. |
| M1-03-G1-05 P2 | OpenAPI covers all 15 affected operations: public/own/staff catalog/details, create/update/delete/publish/hide, testcase GET/POST/DELETE and Run/Submit. Includes cookie **or Bearer**, exact status/code contracts and affected fields/presence semantics. Additive fields are NON-BREAKING wire; newly interpreted input is conservatively BREAKING with website/server coordination. Runtime compatibility is separately documented. | Formal OpenAPI validator 0.7.2 passes; static checks: 15 operation IDs, 125 resolved refs, 28 schema/example assertions, path parameters/auth alternatives. Tests exercise document schemas only, not runtime policy. |

## M0-12 §4/4.1 and M1-04 handoff

The dedicated design section confirms M1-03's owner response: shared `pkg/` identifiers, no supported System Design, no teasers, all-role premium admission denial, independent staff inspection checks and unchanged DSA acceptance criteria. A01–A24 record caller/track/visibility/outcome/containment/planned tests for every requested path. Secondary paths rely on an explicit supported-data invariant with stop-on-violation, not fictional historical track enforcement.

M1-04 must inventory and replace Problem application/migration/GetProblem/cache guards, Submission defensive guard and UI controls only after working TrackAccess is verified on every affected primary/secondary/derived path. Keep temporary DSA-only CHECK and action guards until the compatible readers/consumers and access matrix are verified; remove only in a reviewed M1-04 migration/release with no permissive gap. Preserve authentication, ownership, moderation/publication/visibility and unsupported-track checks. No approval from M1-04 owner/Orchestrator is implied. Delivery-plan rule 6 sequencing blockers must be escalated, not waived.

## Verification

- `GOTOOLCHAIN=go1.25.8 make test-quick`: PASS on refreshed baseline and final revision; Go modules, website typecheck, Compose and OpenSpec. This is existing regression evidence, not execution of planned track scenarios.
- `openspec validate add-content-tracks --strict`: PASS.
- `openspec validate --all --strict --no-interactive`: PASS, 12 items.
- Formal: `/tmp/m103-openapi-venv/bin/openapi-spec-validator openspec/changes/add-content-tracks/contracts/problem.openapi.yaml`: OK; isolated environment uses openapi-spec-validator==0.7.2, no repository dependency added.
- Static checker below: PASS; preserves all scenario headings in 15 modified requirements, checks local links/anchors, A01–A24, ten unchecked tasks and change-only scope.
- `git diff --check`: PASS.
- Prior reviewed head CI/OpenSpec CI passed, as confirmed by GitHub. New corrected-head hosted checks must be reported separately; prior green checks do not approve this revision.
- Full `make test` was not repeated for this planning-only correction; the prior planning head has full local and hosted evidence. No migration/runtime fixture, deployment, premium feature test, implementation or generated code was run/changed.

## Remaining review gates

Independent Round 2 must review revised reject-all P3, temporary database CHECK, supported-data inventory/cutover/rollback and conservative BREAKING input classification. P1/P2/identifiers/backfill/cache/filtering decisions were individually accepted in Round 1, not Gate 1 overall. M1-04 owner/Orchestrator must review handoff/sequence; protobuf toolchain must be established before apply. No new content path may claim rule-6 readiness without M1-04. All ten implementation tasks remain unchecked.

## Reproducible static checker

Run the code below with the validator environment's Python from repository root. It checks planning artifacts and synthetic **schema** examples only.

```python
from pathlib import Path
import re,subprocess,yaml
from jsonschema import Draft202012Validator
from openapi_spec_validator import validate
r=Path('openspec/changes/add-content-tracks');d=yaml.safe_load((r/'contracts/problem.openapi.yaml').read_text());validate(d)
refs=[]
def resolve(x):
 if isinstance(x,dict):
  if '$ref' in x:
   refs.append(x['$ref']);q=d
   for k in x['$ref'].removeprefix('#/').split('/'):q=q[k]
   return resolve(q)
  return {k:resolve(v) for k,v in x.items()}
 if isinstance(x,list):return [resolve(v) for v in x]
 return x
resolved=resolve(d);schemas=resolved['components']['schemas'];cases=0
def check(name,value,valid):
 global cases
 assert Draft202012Validator(schemas[name]).is_valid(value)==valid,(name,value);cases+=1
for t in ['dsa','beyond-leetcode']:check('Track',t,True)
for t in ['',None,'DSA',' dsa ','system-design','unknown',1,[],{}]:check('Track',t,False)
create={'title':'Fixture','description':'Synthetic fixture','input_format':'Text','output_format':'Text','difficulty':'easy','examples':[{'input':'1','expected_output':'1'}]}
check('CreateProblem',create,True);check('CreateProblem',{**create,'track':'dsa'},True);check('CreateProblem',{**create,'track':'beyond-leetcode'},True)
for t in [None,'',[],{},False,'system-design']:check('CreateProblem',{**create,'track':t},False)
check('CreateProblem',{'track':'dsa'},False)
for v,ok in [({},True),({'track':'dsa'},True),({'track':'beyond-leetcode'},True),({'track':None},False),({'track':'system-design'},False)]:check('UpdateProblem',v,ok)
check('Error404',{'status':'error','code':40400,'msg':'Problem not found'},True)
check('Error404',{'status':'error','code':40400,'msg':'Problem not found','data':{}},False)
ops=[]
for path,methods in d['paths'].items():
 for method,op in methods.items():
  ops.append(op['operationId'])
  assert op['responses']
  for k in re.findall(r'{([^}]+)}',path):assert any(p['name']==k and p['in']=='path' and p['required'] for p in op['parameters'])
  if op['security']:assert op['security']==[{'gatewayCookie':[]},{'gatewayBearer':[]}]
assert len(ops)==len(set(ops))==15
base='/api/v1/admin/problems/{problem_id}'
for path,method in [(base,'delete'),(base+'/hidden','patch'),(base+'/testcases','get'),(base+'/testcases','post'),(base+'/testcases','delete')]:assert method in d['paths'][path]
mods=0
for p in r.glob('specs/*/spec.md'):
 canonical=(Path('openspec/specs')/p.parent.name/'spec.md').read_text()
 for b in p.read_text().split('## MODIFIED Requirements\n')[1].split('### Requirement: ')[1:]:
  name=b.splitlines()[0];old=next(x for x in canonical.split('### Requirement: ')[1:] if x.startswith(name+'\n'))
  assert set(re.findall(r'^#### Scenario: (.+)$',old,re.M))<=set(re.findall(r'^#### Scenario: (.+)$',b,re.M));mods+=1
links=0
for p in r.rglob('*.md'):
 for target in re.findall(r'\]\(([^)]+)\)',p.read_text()):
  if '://' in target:continue
  name,_,anchor=target.partition('#');q=p.parent/name if name else p;assert q.exists(),(p,target)
  if anchor:
   headings=re.findall(r'^#{1,6} (.+)$',q.read_text(),re.M)
   assert anchor in [re.sub(r'[^\w\- ]','',h.lower()).replace(' ','-') for h in headings],target
  links+=1
assert len(re.findall(r'^- \[ \] \d+\.\d+', (r/'tasks.md').read_text(),re.M))==10
assert not re.search(r'^- \[x\]',(r/'tasks.md').read_text(),re.M)
for i in range(1,25):assert f'| A{i:02}' in (r/'design.md').read_text()
changed=subprocess.check_output(['git','diff','--name-only','origin/develop'],text=True).splitlines()
assert all(x.startswith(str(r)+'/') for x in changed),changed
print(f'PASS formal OpenAPI; {len(ops)} operations; {len(refs)} resolved schema refs; {cases} schema/example assertions; {mods} preserved modified requirement scenario sets; {links} local links/anchors; A01–A24; 10 unchecked tasks; change-only scope')
```
