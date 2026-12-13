## 1. Scoped reminder implementation

- [ ] 1.1 E01 Freeze and generate reviewed Contest native response/state contract first. Verify: M2-01/Notification native review; Authorize/Resolve/report all complete binding/decision/grant/outcome recovery, no first generation deferred to integration. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.2 E02 Implement same-attempt authorize/resolve/report recovery. Verify: All accepted R01 cases; seal-vs-authorize, no replacement under uncertainty, immutable grant and independent outcome revisions; conflicting replies fail closed. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.3 E03 Implement logical aliases and independent channel coordinator. Verify: Normal/catch-up same tuple; per-channel uniqueness; contiguous shared partition frontier and replay effects; no Contest server. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.4 E04 Implement local in-app transaction recovery/deadline barrier. Verify: Strict commit cutoff, rollback/fenced-primary proof vs RECOVERING; no SMTP indeterminate state for local effect; gate execution if bound unproven. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.5 E05 Verify typed outcomes and durable native recovery. Verify: R01/R02 matrix plus lost report/Resolve-stored-outcome, full-binding mismatch, out-of-order revision/conflicting evidence; real remote serialization not claimed. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [ ] 1.6 E06 Publish client-ready and M2-01 joint acceptance handoff. Verify: Mock client conformance enables M2-01 server development; real schedule/grant/deadline/security proof and activation remain joint owner gates. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

## Evidence and execution boundary

Task IDs/checkboxes above are unchanged. Each task uses the existing central owner, file scope and
prerequisite/test table in design.md and permanent ledger. Complete a task only after its real tests and
source evidence pass, using the existing namespaced record-task helper and one checkbox/receipt changeset.
Do not edit another child's record. No implementation task is completed during Propose.

Current proposal verification: `openspec validate add-contest-reminder-client --strict --no-interactive`, permanent
`validate-contracts.py` and `validate-lifecycle.py`, documentation links/anchors and `git diff --check`.
Go/runtime/SQL/SMTP/browser and remote acceptance commands in design are future Apply obligations;
source must exist, actual selectors must be registered and resource authority must apply before execution.
