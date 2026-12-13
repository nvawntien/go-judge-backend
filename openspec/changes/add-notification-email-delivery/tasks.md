## 1. Scoped email implementation

- [ ] 1.1 D01 Freeze and generate approved eligible-email native client first. Verify: Auth native/security review before generation; separate from Proposed moderator directory; immutable generation manifest/diff and current/ineligible/timeout doubles. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.2 D02 Implement durable claims/outcomes and independent channel history. Verify: Atomic claim/fence/intent, acceptance/indeterminate tombstones and crash recovery; no lease-only takeover. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.3 D03 Implement bounded single-launch SMTP controller. Verify: Accepted DATA/failed QUIT, lost final reply, cancellation/kill/reap/paused stale sender; no unmanaged credential-bearing bypass. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.4 D04 Implement only proven-safe retry and recipient refresh. Verify: Reliable transient non-acceptance only; new eligible address/claim/grant within budgets; no automatic resend after accepted/indeterminate. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.5 D05 Verify physical fencing/privacy/isolation under approved fixtures. Verify: Native doubles first; actual controlled transcripts and SQL/process proof with resource approval; no addresses/body/raw errors in telemetry. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.6 D06 Publish disabled-mode acceptance and readiness ledger. Verify: CI + Auth regression; security/quota/reserved Auth capacity/managed acceptance remain pending until real evidence, never inferred from mocks. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

## Evidence and execution boundary

Task IDs/checkboxes above are unchanged. Each task uses the existing central owner, file scope and
prerequisite/test table in design.md and permanent ledger. Complete a task only after its real tests and
source evidence pass, using the existing namespaced record-task helper and one checkbox/receipt changeset.
Do not edit another child's record. No implementation task is completed during Propose.

Current proposal verification: `openspec validate add-notification-email-delivery --strict --no-interactive`, permanent
`validate-contracts.py` and `validate-lifecycle.py`, documentation links/anchors and `git diff --check`.
Go/runtime/SQL/SMTP/browser and remote acceptance commands in design are future Apply obligations;
source must exist, actual selectors must be registered and resource authority must apply before execution.
