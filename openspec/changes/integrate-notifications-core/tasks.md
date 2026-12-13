## 1. Scoped integration implementation

I03 includes the NON-BREAKING historical decision GET in the [Problem contract](../../../docs/architecture/contracts/openapi/problem.yaml).
Use the Community profile, current owning visibility and entitlement, and a session-bound Inbox disclosure.
Keep the route off by default. Reject identity overrides, revoked sessions and hidden content.

- [ ] 1.1 I01 Assemble reviewed features without deferring Foundation tooling. Verify: Module CI/migration/harness and necessary generated clients already exist in Foundation/approved child tasks; only assembly/shared compatibility reconciliation here. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.2 I02 Implement reviewed Auth private servers under Auth ownership review. Verify: Separate secure method-scoped listener, original public RPC unchanged, complete snapshot/eligibility/privacy/isolated-capacity tests; generated schema already approved. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.3 I03 Register public routes and shared frontend shell centrally. Verify: Trusted exp provenance/route parity; unified Actor for all surfaces, no direct-header bypass; private methods never gateway exposed. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.4 I04 Run owned-stack and replica/session integration acceptance. Verify: SQL/Kafka/SMTP/Auth/Frontend concurrency/recovery cases; no source server readiness inferred; managed single-replica ADR constraint retained. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.5 I05 Coordinate joint remote and managed-readiness evidence. Verify: M1-07/08, M1-13, M2-01 and platform evidence scoped by capability; unproven channels remain off, no circular demand for full M2-01 before client work. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.6 I06 Prepare runbooks, contract publication and per-child evidence mapping. Verify: Actual integrated-source/API/examples/error/authorization checks, reviewed single draft revision/hash, runbooks/index update plan and complete scenario/evidence mapping; retain accepted event/ADR bytes. Canonical REST publication remains after actual Staged acceptance and before archive, not a pre-merge task claim. Bounded accounting interpretation below is explicitly Orchestrator-approved; no canonical plan edit. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.7 I07 Complete pre-merge integration evidence and Gate 2 packet. Verify: I01–I06 actual acceptance, independent technical implementation PASS, source-pinned required tests/CI and complete review/staging/rollback/publication/archive plan. Formal human Gate2, protected merge, actual staging/publication/archive/postmerge receipts remain separate mandatory lifecycle obligations; no task receipt may claim them early. Bounded accounting interpretation below is explicitly Orchestrator-approved. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

## Evidence and execution boundary

Task IDs/checkboxes above are unchanged. Each task uses the existing central owner, file scope and
prerequisite/test table in design.md and permanent ledger. Complete a task only after its real tests and
source evidence pass, using the existing namespaced record-task helper and one checkbox/receipt changeset.
Do not edit another child's record. No implementation task is completed during Propose.

Current proposal verification: `openspec validate integrate-notifications-core --strict --no-interactive`, permanent
`validate-contracts.py` and `validate-lifecycle.py`, documentation links/anchors and `git diff --check`.
Go/runtime/SQL/SMTP/browser and remote acceptance commands in design are future Apply obligations;
source must exist, actual selectors must be registered and resource authority must apply before execution.

## Approved bounded I06/I07 accounting

Independent ChatGPT Gate1 review ofe9459e9313311f80b8821688e66f72264d32406d returned REQUEST CHANGES
(INT-R01/INT-R02). The Orchestrator explicitly approved this bounded interpretation atc9923797d259ff1ee820a8287dcd81b207bae0dd
([actual decision](https://github.com/nvawntien/astracode/pull/112#issuecomment-7524707845)). It changes task/evidence timing only; it does not inherit the SMTP-specific S05 decision. Focused technical re-review and full Gate1/Apply remain pending.

- I06 may complete only when actual integrated pre-merge behavior is reconciled with the sole reviewed REST
  draft, its immutable revision/hash and examples/errors/authorization tests, and the publication/runbook/index
  change is prepared and reviewed. Do not move the draft or set published state merely to complete I06.
- I07 may complete only after I01–I06 real acceptance, genuine independent technical implementation PASS,
  exact-source verification/current-head CI and the complete pre-merge Gate2 review packet. It does not
  require future formal Gate2 approval/merge/staging/archive receipts to exist before requesting Gate2.
- The existing lifecycle continues unchanged: all seven task receipts before Implemented; actual formal human
  Gate2+CI before Gate2Approved; protected merge before Merged; authorized mapped staging evidence before
  Staged; controlled canonical REST move/publication evidence after Staged and before archive; separately
  authorized official archive and postmerge verification before closure. Pending receipts remain null.
- No acceptance criterion for I01–I05, owner/security/remote evidence, GOV-01 staging, publication ordering,
  feature activation or lifecycle validation is waived. All seven tasks remain unchecked during this proposal.
