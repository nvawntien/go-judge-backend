# Gate 1 refinement evidence

Reviewed input: draft PR #95 `edc70e54f0e6c4cb2a7bacbae87f5c7de6bc331a`, independent CI/OpenSpec PASS
(19 successes, three intentional skips). The supported Notification direction and Accepted M1-06/M1-11
contracts are retained. This records proposal dispositions, not independent self-approval or runtime evidence.

| Finding | Disposition / permanent evidence | Actual future acceptance owner |
|---|---|---|
| M110-R01 | Addressed in planning: F01/F05/F07/F08 own module/CI/generation/migration harness, F06 publishes executable A/B/C probes; necessary native generation precedes adapters in F05/B04/D01/E01 | Central Foundation + relevant native owner |
| M110-R02 | Addressed: authorization.md defines one Actor/predicate, original iat/exp ticket binding, same revocation semantics and unchanged Auth refresh-role policy; claims schema and fixture cases added | Foundation policy; A/C consume it |
| M110-R03 | Addressed as Proposed policy: complete frozen daily evidence, zero/no notice, advisory lock + uniqueness, cutoff/in-flight primary recovery; Proposed ADR-0015 scopes new directory | Orchestrator + Auth/Problem; B digest |
| M110-R04 | Addressed: list/read current coherent unread_count/version, first read_at immutable, UI scope/watermark; OpenAPI and cases reconciled | A and common snapshot adapter |
| M110-R05 | Addressed: shared per-partition contiguous durable frontier/generation; native Resolve/report recover complete immutable outcome evidence; no event/ADR changes | Foundation; central authorization / M2-01 |
| M110-R06 | Addressed: permanent ledger plus eight concrete single-owner proposals, 52 unchecked leaf tasks, exclusive delta ownership and explicit lifecycle/GOV-01 | Each child owner; central ledger owner |

## Historical R01–R06 validation record

Baseline Go1.25.8 quick checks passed before edits. Final locked planning/API audit, descriptor-only native
syntax, strict child/all OpenSpec, permanent 206-test suite, Go1.25.8 quick/full, documentation/scope/whitespace
results and exact pushed-head CI are recorded in PR #95 after actual execution. Pending/unexecuted checks
must not be described as passed; this source record is completed before push with actual local totals.

All runtime SQL/Kafka/SMTP/replica/remote fixtures remain unexecuted in Propose. No migration, generated Go,
handler, runtime dependency, CI configuration, deployment, resource or managed activation change occurs.
ADR-0015 remains Proposed. F-READY merge/archive/ready hashes remain null; no named assignment or owner approval.

## Historical local results at 5d60b1f

- `GOTOOLCHAIN=go1.25.8 make test-quick` and `make test`: PASS, including 627 website tests/build and Go tests/vet/race.
- Locked `npm ci --ignore-scripts` then permanent event `npm test`: 206/206 PASS; `test:archive`: 1/1 PASS.
- `openspec validate --all --strict --no-interactive`: 21/21 PASS, including all eight child changes.
- Fresh isolated venv installed from permanent `checks/requirements.lock`; planning audit PASS: 40 API examples,
  14 API cases, eight children, 52 unchecked tasks, 14 stable cards, 12 exclusive requirements/46 scenarios,
  four native files/six methods, illustrative recovery/offset/version/claim fixtures, 52 Markdown files/217 links.
- `protoc` 36.1 descriptor-only check of all four draft files: PASS; no runtime code generated.
- Scope and whitespace checked before commit; only proposals/permanent planning/contracts/check tools, two doc
  indexes and new Proposed ADR0015. Accepted sources protected by hashes, runtime/canonical/CI untouched.
- No runtime/resource-sensitive fixture run. Existing warnings remain; local Node25 differs from configured hosted
  Node22. Initial index EOF whitespace findings were corrected, with no weakened validation.

Exact final proposal SHA and its hosted CI are posted in PR #95 after completion; the prior reviewed head is
not a substitute. Focused independent acceptance is still required. No actual child lifecycle receipt is supplied.


## Final Foundation-only refinement at R07

Reviewed input: `5d60b1f851f82958e49eba6fa1215951950cf720`, independently verified 19 hosted successes and
three intentional skips. R01–R06 are supported at design/planning level; their runtime/owner gates remain.
**R08 is withdrawn** by the explicit OpenAPI policy. This checkpoint requests Foundation-only Gate 1, not
approval of every child or permission to Apply.

**R07 addressed:** the [check command matrix](../contracts/notification/checks/README.md) separates the current
0/52 proposal snapshot guard, permanent contract checks and lifecycle/program consistency. F08 integrates only
the reusable commands and synthetic tests after authorization. Fixed, marked synthetic receipts are independent
of real ledger progress. No task, review, F-READY or external readiness is inferred from these fixtures.

The [decision record](decision-record.md) records approved decomposition/A–C role allocation, digest product
direction, polling/SSE, client-first sequence and bounded GOV-01. ADR-0015 stays Proposed pending independent
architecture/Auth owner review; authoritative eligibility/queue/native/security definitions remain selective gates.
Fetched committed remote ADR inventory contains 0015 only on this proposal branch; no competing ID found.

The unchanged REST drafts moved to Final Integration's `contracts/`. The
[registry/publication policy](../contracts/notification/contract-management.md) maintains one Notification draft,
reviewed revision/hash pins and eventual controlled move to canonical `openapi/notification.yaml` after actual
integrated acceptance. Foundation archive cannot remove the shared draft. Problem detail remains cross-owner.

Actual local validation of this refinement:

- Fresh isolated `/tmp/m110-r07-final-venv` from `checks/requirements.lock`: all dependencies pinned; PASS.
- `python -m unittest discover -s docs/architecture/contracts/notification/checks -p 'test_*.py' -v`: **48/48 PASS**.
  Includes 16 valid lifecycle states/cases, 26 rejection cases, four active/archive/shared-draft resolution
  cases and two immutable event/ADR corruption fixtures. No actual archive or lifecycle receipt is created.
- `validate-proposal.py`, `validate-contracts.py`, `validate-lifecycle.py`: PASS. Forty API examples, 14 API
  cases, 52 unchecked tasks, 12 exclusive requirements/46 scenarios and acyclic dependency accounting retained.
  Permanent checks include local Markdown links/heading anchors and immutable accepted source hashes.
- Four draft proto files/six methods: `protoc -I docs/architecture/contracts/notification/proto
  --descriptor_set_out=/tmp/m110-r07-private-contracts.pb --include_imports` with the four listed sources: PASS.
  Exact full command is in checks/README.md. Descriptor syntax only, no Go generation.
- Locked `npm --prefix docs/architecture/contracts/events/checks ci --ignore-scripts`, `test`: **206/206 PASS**;
  `run test:archive`: **1/1 PASS**, isolated fixture only, accepted artifacts unchanged.
- `openspec validate --all --strict --no-interactive`: **21/21 PASS**. Repository Go1.25.8 `make test-quick`
  and `make test`: PASS; full includes 627 website tests/build and existing Go tests/vet/race/config checks.
- Scope/whitespace and no runtime/canonical/CI/Accepted ADR/event modifications: checked before commit.
  Exact pushed SHA and actual hosted CI are recorded in PR #95, not guessed here.

Resource-sensitive owning SQL/Kafka/SMTP/two-replica/remote/managed fixtures remain unexecuted and unauthorized.
Ordinary fixture validation is not runtime proof. Existing non-failing scalar-rule/long-requirement/website lint
warnings and local Node25 vs hosted Node22 remain disclosed. All 52 tasks are unchecked; F-READY is unpublished.
