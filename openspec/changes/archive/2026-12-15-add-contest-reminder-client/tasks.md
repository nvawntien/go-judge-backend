## 1. Scoped reminder implementation

- [x] 1.1 E01 Freeze and generate reviewed Contest native response/state contract first. Verify: M2-01/Notification native review; Authorize/Resolve/report all complete binding/decision/grant/outcome recovery, no first generation deferred to integration. Owned files and parent cards: [permanent ledger](../../../../docs/architecture/notification/program.md#task-accounting).

- [x] 1.2 E02 Implement same-attempt authorize/resolve/report recovery. Verify: All accepted R01 cases; seal-vs-authorize, no replacement under uncertainty, immutable grant and independent outcome revisions; conflicting replies fail closed. Owned files and parent cards: [permanent ledger](../../../../docs/architecture/notification/program.md#task-accounting).

- [x] 1.3 E03 Implement logical aliases and independent channel coordinator. Verify: Normal/catch-up same tuple; per-channel uniqueness; contiguous shared partition frontier and replay effects; no Contest server. Owned files and parent cards: [permanent ledger](../../../../docs/architecture/notification/program.md#task-accounting).

- [x] 1.4 E04 Implement local in-app transaction recovery/deadline barrier. Verify: Final serialized admission cutoff, immutable grant/time, delayed visibility, lock/cancel/WAL/restart/failover and absolute start display, rollback/fenced-primary proof vs RECOVERING; no SMTP indeterminate state for local effect; gate execution if bound unproven. Owned files and parent cards: [permanent ledger](../../../../docs/architecture/notification/program.md#task-accounting).

- [x] 1.5 E05 Verify typed outcomes and durable native recovery. Verify: R01/R02 matrix plus lost report/Resolve-stored-outcome, full-binding mismatch, out-of-order revision/conflicting evidence; real remote serialization not claimed. Owned files and parent cards: [permanent ledger](../../../../docs/architecture/notification/program.md#task-accounting).

- [x] 1.6 E06 Publish client-ready and M2-01 joint acceptance handoff. Verify: Mock client conformance enables M2-01 server development; real schedule/grant/deadline/security proof and activation remain joint owner gates. Owned files and parent cards: [permanent ledger](../../../../docs/architecture/notification/program.md#task-accounting).

## Verification and activation

See [progress](progress.md) for the reviewed r2 contract, tested channel aliases and remaining durable
recovery work. Follow the [developer workflow](../../../../docs/process/workflow.md) and the scoped tests in
[design](design.md). Intake records obligations only. Keep physical execution disabled pending the
[ADR-0014 guarantees](../../../../docs/architecture/adr/0014-contest-reminder-authorization.md) and separate
operational authorization.

- [x] 1.7 Verify real local Contest and Auth mTLS calls, Kafka intake, serialized InApp admission, loopback Email and durable outcome reporting. Preserve independent managed activation.
- [x] 1.8 CONTEST-R01 Recover claimed InApp attempts through the runtime using the existing fence, decision CAS, serialized primary reader and positive rollback proof. Exercise restart, lost authorization, deferral, expiry and uncertain commit without duplicate effects.
- [x] 1.9 CONTEST-R01-A Recover expiry closure after interruption between reservation and RPC. Verify authoritative closure on the original fence without delivery.
