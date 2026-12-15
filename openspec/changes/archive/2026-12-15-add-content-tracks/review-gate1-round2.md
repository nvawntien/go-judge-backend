---
change: add-content-tracks
gate: 1
round: 2
status: request-changes
reviewed_commit: 997f784f6461dcc41734282ff789fa7101e4bb1f
reviewed_base: a395294d89933c96354ab38512609b1d08178a39
---

# Gate 1 Round 2 — independent findings and author disposition

Independent review found all five Round 1 findings resolved at the planning level, with no remaining P1. It accepted the technical decisions: P1/P2/revised P3, all-role premium admission denial, both database CHECKs, disposable fixtures, DSA-only secondary-data invariant/inventory blocker, Redis v2/strict metadata, server-first cutover/unsupported mixed states/rollback, BREAKING input versus additive wire compatibility, A01–A24 and ADR-0007 §4.1/M1-04 no-gap handoff. **Gate 1 overall remains REQUEST_CHANGES** for the two targeted findings below. Hosted CI/OpenSpec passed at the reviewed SHA.

This file records the independent feedback supplied by the reviewer and the author's corrections; it is not a new independent review or approval. Request independent **Gate 1 Round 3** on the corrected head. All ten implementation tasks remain unchecked, and accepted scope/decisions are preserved.

## Finding-by-finding author disposition

| Finding | Focused planning correction | Evidence / future acceptance |
|---|---|---|
| M1-03-G1-06 P2 | Design explicitly orders authenticate/syntax→locked target→stored classification and existing authorization/ownership/visibility→premium denial→otherwise-authorized DSA comparison→atomic mutation. Contract README/OpenAPI/delta/A09–A10 agree: invalid supplied track 400 independently of target; unauthorized DSA retains existing 403 for omitted/same/conflicting valid track; eligible DSA conflicts alone yield atomic 409. Premium owner/non-owner/staff × Hidden/Published × omitted/same/conflicting valid input is uniformly 403, without equality/conflict disclosure. | Read existing update_problem.go ownership check under row lock. Added planned PremiumUpdateNoConflictOracle, UpdateAuthorizationBeforeTrackConflict and three delta scenarios; tasks 2.1/3.2 cover HTTP/code and UI cases. Static consistency/schema checks pass; **runtime negative tests are future acceptance**, not executed successes. |
| M1-03-G1-07 P2 | CM-12 grants editing/deletion/publication/hiding only to eligible DSA rows. Both Hidden and mistakenly Published supported premium fixtures permit independent staff inspection only: no edit/delete/publish/hide/testcase mutation/Run/Submit on list/detail/package views. Preserved existing scenario headings and authoritative backend denial. | Updated CM-12 scenario, design A06, contract UI note and task 3.2 verification. Planned PremiumRowActionsHiddenAndPublished plus direct-request backend tests; no runtime/UI implementation or acceptance test executed. |

## Rollout and parallel-change clarification

The temporary CHECK protects **stored classification, not author intent**. An old binary can ignore an explicitly supplied premium track and persist a DSA-classified record. The CHECK cannot establish behavioral compatibility: closed ingress, drain/stop old Problem, server-first upgrade and strict-consumer ordering remain mandatory. Task 4.1 must verify this limitation as well as classification enforcement; no infrastructure implementation is added.

Latest fetched develop remains `a395294d89933c96354ab38512609b1d08178a39`, with PR #86 merged and Accepted ADR-0007. PR #84 remains OPEN/draft at `4f1cef3edc245fea5453b6092407de61e260e8af`, 5/8 tasks. M1-06 advanced to committed `692b939829afabf0bf9dc53f8c6893378d4b3e6c`; its envelope now requires canonical UUID correlation and includes executable contract checks. It remains an unapproved Gate 1 proposal, and its design still calls ADR-0007 Proposed and combines Contest standings/rating completion. Coordination references are refreshed, without importing contracts or modifying other branches/worktrees. No new cross-branch planning blocker found.

## Executed verification

- `GOTOOLCHAIN=go1.25.8 make test-quick`: PASS on the refreshed unchanged baseline; 12 OpenSpec items, existing module tests/typecheck/Compose checks. No red baseline.
- `openspec validate add-content-tracks --strict`: PASS.
- `openspec validate --all --strict --no-interactive`: PASS, 12/12.
- `/tmp/m103-openapi-venv/bin/openapi-spec-validator openspec/changes/add-content-tracks/contracts/problem.openapi.yaml`: OK, validator 0.7.2 in the existing isolated environment.
- Reproducible broad checker in review-gate1-round1.md: PASS, 15 operations, 125 resolved refs, 28 schema/example assertions, 15 preserved modified requirement scenario sets, 11 links/anchors, A01–A24, ten unchecked tasks and change-only scope.
- Focused document checker below: PASS for authorization order/scenarios/contracts, CM-12 actions/task matrix, classification/intent distinction and refreshed M1-06 snapshot.
- `git diff --check`: PASS. Prior-head hosted green results do not approve the correction; corrected-head hosted results are reported separately in PR #87/final summary.

All new behavior assertions remain future acceptance criteria. No full suite rerun is claimed for this focused planning correction; no runtime code, generation, migration fixture or production operation. Remaining gates are independent Round 3, existing M1-04/Orchestrator sequencing coordination and established protobuf tooling before apply. No apply, merge, archive, deployment or self-approval.

## Reproducible focused document checker

Run with the same isolated validator environment's Python, from repository root. This checks document consistency, not runtime authorization.

```python
from pathlib import Path
import yaml
r=Path('openspec/changes/add-content-tracks')
d=(r/'design.md').read_text();c=(r/'contracts/README.md').read_text();p=(r/'specs/problem-catalog/spec.md').read_text();m=(r/'specs/content-moderation/spec.md').read_text();t=(r/'tasks.md').read_text()
api=yaml.safe_load((r/'contracts/problem.openapi.yaml').read_text())
u=api['paths']['/api/v1/admin/problems/{problem_id}']['put']['description']
for text in [d,c,p,u]:
 assert 'authorization' in text and 'visibility' in text
 assert 'otherwise authorized DSA' in text
 assert 'premium' in text.lower()
assert d.index('(1) authenticate') < d.index('(2) load') < d.index('(3) validate stored') < d.index('(4) apply transitional') < d.index('(5) only for an otherwise authorized DSA') < d.index('(6) perform')
assert 'only then compare track' in c and 'before comparing supplied and stored tracks' in p
assert 'then apply premium mutation denial. Only otherwise authorized DSA updates compare track' in u
for title in ['Track update preserves classification','Premium updates never disclose track equality','DSA ownership denial precedes track conflict','Invalid update track is independent of target state']:
 assert '#### Scenario: '+title in p
cm=m.split('### Requirement: CM-12 Admin Console row actions')[1].split('### Requirement: CM-13')[0]
for term in ['eligible DSA','Hidden','mistakenly Published','inspection','edit','delete','publish','hide','Testcase mutation','Run','Submit','Backend authorization']:
 assert term in cm,term
assert 'PremiumRowActionsHiddenAndPublished' in d
assert 'PremiumUpdateNoConflictOracle' in d
assert 'UpdateAuthorizationBeforeTrackConflict' in d
assert 'Hidden and mistakenly Published premium fixture' in t
assert 'old ignored premium input becoming DSA' in t
assert 'does not enforce author intent' in d and 'does not prove old-binary behavioral compatibility' in d
assert '692b939829afabf0bf9dc53f8c6893378d4b3e6c' in d
print('PASS focused planning checks: G1-06 ordering/scenarios/contracts; G1-07 CM-12/actions/task matrix; classification-vs-intent rollout clarification; M1-06 snapshot')
```
