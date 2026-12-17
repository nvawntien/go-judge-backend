# Private content-track staging checkpoint draft — Round 1 correction

**BREAKING private/operator behavior:** track-aware activation requires a fresh
independent decision, continuously held database fence, effective Redis result
and current Problem process proof. Missing old-draft fields fail closed.
**NON-BREAKING public wire:** no REST/protobuf/gateway/event or entitlement change.
Existing signed permit format and protected identity/epoch/session rules remain.
All contracts describe future implementation, not installed interfaces.

## Independent approval input and issuer output

`inventory-receipt.schema.json` defines an issuer output and, under
`$defs.independent_approval`, the **external reviewer input**. These are distinct.
The public input has only format, explicit APPROVE and `tuple_sha256`. The full privately reviewed tuple contains: operation, fresh
256-bit challenge/creation time, environment, source/release/config, session,
both node epochs/boots, owner versions/DB/catalog bindings, fence instance/live
quiescence summary, both final snapshots, provenance hash and activation deadline.
The private issuer output repeats that binding; runtime code must compare every
field with the privately reviewed tuple and current authoritative state, then
recompute canonical SHA256 and match the independent public decision.
Even byte-identical snapshots/provenance need a new decision for a new challenge.

Trusted source: a new unedited approval comment on fixed repository
`nvawntien/astracode`, this change's PR #92, by a designated independent reviewer
under the protected reviewed reviewer policy. The operator uses **existing**
authenticated GitHub reads to check repository/comment ID, actual author ID,
allowlist/policy revision, raw body hash, created/update equality, current tuple,
creation after challenge and explicit decision. It obtains installer/requester
identities from their existing authenticated operation context, not user-supplied
claims. Reviewer must differ from both; no M0-13 exception or self-approval.
Edited/deleted/inaccessible/untrusted sources are denied, not silently cached.

The existing M1-03 provenance manifest remains content audit evidence; its bare
hash or an earlier review reference is not an operation approval. Independent
reviewers prepare original-source research before activation, then explicitly
approve the **final** current tuple after locked exports. Helpers never generate
that decision, comment or GitHub approval. A reviewer/operator source check does
not fabricate a canonical receipt or substitute for native deployment review.

Root operator installation creates protected regular files with raw reviewed
input and reduced source attestation (comment/body/time/actor/policy/checked
bindings). It has installation authority, not independent review authority. The
issuer trusts only this existing root/operator transport for source verification,
checks exact equality with its own live challenge and fence, and requires a fresh
source recheck before first admission inside the original deadline. No GitHub
credential is distributed to poller/issuer/workloads. This is the existing trusted
root boundary, not protection against a malicious root administrator. The issuer
produces PASS only after these checks; shape-valid input or a supplied boolean
cannot grant permission.

## Live fence and handoff

The planned held-gate API must retain existing coordinator owner sessions/locks
and defer `allow_runtime`, marker finish and cleanup for **all** successful
reconcile paths. A bounded operator keeper uses only existing verified bootstrap
authority to durably freeze existing service logins, verify old-session/Job exit,
hold fixed owning SHARE locks and suspend all approved operator write paths.
Inventories use separate read-only owning transactions. The issuer challenges the
keeper over a fixed peer-checked local operator interface; it must verify actual
live SQL-session/backend-start/transaction/lock identities and frozen-writer state.
Receipt fence booleans are resulting evidence, never trusted caller assertions.

The keeper cannot reacquire a lost lock/session and reuse its prior challenge.
Unknown writers, missing authority, connection loss, replay or expiry STOP. No
new grants, data access for fencer/poller, credential rotation or generic SQL
interface are permitted. Durable NOLOGIN remains after failure; generic cleanup
must not restore writes. Retained coordinator locks block migration/recovery;
root operator helpers must honor the same maintenance boundary. An arbitrary
manual superuser override is prohibited by the existing trusted-operator policy,
not claimed prevented by file hashing. Any inability to contain a permitted path
is a STOP/escalation prerequisite before unsafe implementation.

First serving permission is committed only while that fence remains held. The
fixed handoff verifies the **existing signed first process permit**, matching the
operation/session/release/process, before releasing table locks, restoring only
verified prior LOGIN states and finishing deferred coordinator work. There is no
pre-permit write-release gap. Normal authorized DSA writes after that boundary
are expected; the inventory receipt records the handoff, not immutable live data.

## Problem activation versus verified runtime

`problem-proof.schema.json` has two distinct variants:

- `activation`: original current operation/challenge and ten-minute deadline;
  bound to inventory, Pod UID, **container ID/start**, main PID/start ticks,
  PID namespace, image/config, node boot/epoch and fixture's exact DSA metadata.
- `verified-runtime`: linkage to accepted activation evidence and the current
  existing verified session, process and bounded permit-renewal period. A valid
  unchanged runtime may continue after the old activation deadline, but only
  while the existing journal/session/observation authority remains valid.

Issuer must derive process fields from trusted CRI/proc/runtime observations,
never the caller. A same-Pod restart, PID reuse or changed container/namespace
invalidates old proof. In verified phase replacement requires fresh process and
capability checks under current **session** authority; an expired activation
proof cannot authorize it, another release or an extended session. Session loss
revokes permissions even if a JSON timestamp is still future. Old observers
missing required process fields fail closed. This extends private observation
requirements, not the signed executor/launch-guard permit scope.

Use the pre-approved tester identity as non-owner User for GetProblem, exact
`dsa` field 6 and finite expected limits. GetProblem has no visibility/count
field; retain separate GetTestCase count/version/limit checks and never print
its signed URL. A missing retained fixture is STOP, not a reason to seed data.

## Effective Redis result

The receipt binds operator-verified active Redis process identity, reviewed ACL
hash, controlled Recreate on unchanged retained PVC/AOF and a behavioral-result
hash. Secret/renderer/mounted bytes alone cannot establish loaded rules. Apply
through existing loader/operator authority before activation when possible;
verify actual process allow/deny, existing credentials and retained sentinels,
then bind/recheck its identity before first admission and completion. No ACL admin
for runtime, flush, key migration or real-session read is introduced. Failed
application, wrong credentials, old active rules or process replacement denies
acceptance; a network/authentication error is not proof of NOPERM. See D4.

## Fixed action boundaries

| Draft action | Allowed inputs | Result / hard denial |
|---|---|---|
| operator freeze/export | current operation; protected fixed targets/roles/queries only | live keeper and final snapshots, or STOP; no arbitrary SQL/paths/grants |
| verify/install independent decision | current challenge plus approved comment ID; body from authenticated fixed GitHub source | protected source attestation; cannot author APPROVE or PASS |
| inventory (poller→issuer) | existing operation ticket only | issuer checks live fence/source/current binding; no submitted hashes/SQL/receipt authority |
| first-permit handoff (issuer/operator keeper) | matching existing signed process permit and current challenge | release write fence only after first admission; mismatch/loss retains recovery |
| verify-problem / runtime recheck | existing operation/session ticket in its actual journal phase | trusted process-specific metadata result or RecoveryRequired |
| effective-cache check (operator) | fixed reviewed ACL and current operation/process | fixed credential-scoped sentinel checks; no runtime administration |
| existing admit/refresh/revoke | existing narrowed workload/operation inputs | preserve all old checks and new phase-specific barriers |

Unknown peers/fields/actions fail; existing Unix peer checks remain. No action
creates a fallback allowlist, reviewer identity or approval window. Candidate C
and forward anchor C need exact independent `reviewed_forward_rollback` approval;
S3 also needs existing experiment binding. A real two-release drill requires a
verified compatible A/B pair and identical S3 migration-package mapping. No v1
fallback and no extension of the 600-second activation operation.

## Formal validation and negative examples

`examples.json` contains reusable synthetic fixtures and a small JSON-Patch
subset (`add`, `replace`, `remove`) for **33 shape assertions**. Seven vectors
explicitly describe planned contextual authority outcomes; they intentionally
remain schema-valid. Schema cannot prove dynamic tuple equality, independent
source identity, live locks, current process, journal phase or real ACL behavior.
Those checks remain planned runtime/disposable/live tests in acceptance.md.

Run from repository root with the established jsonschema environment:

```python
import copy, json
from pathlib import Path
from jsonschema import Draft202012Validator, FormatChecker
p = Path('openspec/changes/guard-content-track-staging/contracts')
i = json.loads((p / 'inventory-receipt.schema.json').read_text())
r = json.loads((p / 'problem-proof.schema.json').read_text())
for schema in (i, r): Draft202012Validator.check_schema(schema)
a = {'$ref': '#/$defs/independent_approval', '$defs': i['$defs']}
validators = {k: Draft202012Validator(v, format_checker=FormatChecker())
              for k, v in {'inventory': i, 'approval': a, 'problem': r}.items()}
e = json.loads((p / 'examples.json').read_text())
for case in e['cases']:
    fixture = e['fixtures'][case['fixture']]
    value = copy.deepcopy(fixture['value'])
    for patch in case['patches']:
        keys = patch['path'].strip('/').split('/')
        target = value
        for key in keys[:-1]: target = target[key]
        if patch['op'] == 'remove': del target[keys[-1]]
        else: target[keys[-1]] = patch['value']
    assert validators[fixture['schema']].is_valid(value) == case['schema_valid'], case['name']
print('PASS formal schemas and 33 shape assertions; contextual authorization NOT EXECUTED')
```

## Approved public-approval privacy safeguard (Gate 1 Round 2)

This repository is public. The Orchestrator approved Gate 1 at
`b6ff087e62ec6b259e2d0eca2315df980a46f804` with this transport safeguard:
**the public independent decision contains only format, APPROVE and the SHA256 of
the independently reviewed canonical tuple**. Do not post the full tuple, real
inventories, challenge, operations, database/node/process identities, snapshot or
provenance manifests, private infrastructure identifiers or credentials to GitHub.
All earlier full-tuple approval references describe what is reviewed **privately**,
not the public comment payload. The updated independent_approval schema is the
public body; the issuer receipt's full binding and source attestation are private.

Canonical digest bytes are UTF-8 JSON with sorted keys, compact comma/colon
separators, ASCII escaping (the existing canonical convention), and no non-finite
numbers. Strictly validate the private tuple before canonicalization; reject duplicate JSON members, unknown fields and non-finite values. Compare canonical bytes as well as typed fields so alternate representations cannot silently substitute a different reviewed tuple. Independent
reviewer receives/reviews the exact full tuple and source provenance through the
protected operator path, then publishes only its canonical tuple digest in a new,
unedited designated-reviewer comment. No helper manufactures that approval.

The issuer must first compare the privately retained reviewed tuple **field for
field** with its expected current operation/fence/snapshot tuple, then recompute
SHA256 and compare it with the authenticated public decision. Digest equality
alone does not establish live state, reviewer independence or final approval.
Fresh challenge, source author/creation/body/allowlist, installer/requester
separation, source recheck, deadline and all anti-replay checks remain unchanged.
Identical manifest bytes in a new operation yield a different tuple/digest because
the fresh challenge and current operation bindings change. The public digest is
not a bearer credential and cannot authorize an unreviewed private tuple.
