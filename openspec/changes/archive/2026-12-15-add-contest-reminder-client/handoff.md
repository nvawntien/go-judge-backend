# E06 client handoff to M2-01

The Notification client and doubles are ready for local Contest integration. Use
[16eac6ae](https://github.com/nvawntien/astracode/tree/16eac6ae6c5302bb1e62e03dd09450daaecdd2fe/services/notification/internal)
with the approved r2 wire contract below. The client and loopback server doubles
are in adapter/outbound/grpc/contest_reminder_authority{,_test}.go. The scripted
authority and typed recovery cases are in application/usecase/reminder/attempt_recovery_test.go.
From services/notification run `go test -race ./internal/adapter/outbound/grpc ./internal/application/usecase/reminder ./internal/adapter/outbound/persistence/postgres`.

See [local integration results](progress.md) for the exact lost-response, delayed
commit and recovery scope. The schema-six migration is unselected. Before rollout
the database owner must promote the migration, restrict EXECUTE on the exact
notification_admit_inapp signature to a separate writer with schema USAGE and
no table access, and grant the runtime read access to the immutable admissions
and monitoring view. Verify denial for every other runtime identity. Check trusted
clock freshness, failover fencing and commit timestamp coverage before activation.
Unknown timestamps are separate from on-time commits. Email remains independent.

## Ownership and RPCs

- **Notification / M1-10** owns event intake, logical aliases, independent in-app and email obligations, durable attempt binding and fence/CAS, the private client, inbox/evidence commits and same-attempt recovery. Notification owns its database and the effect. [Notification persistence](../../../../docs/architecture/notification/persistence.md)
- **Contest / M2-01** owns confirmed schedules, registration eligibility, reminder identity, scheduling and atomic publications, plus serialization of grants, seals and outcomes in its own database. Full M2-01 retains M1-03 and M1-10 as prerequisites. The bounded Contest source exception covers the transport-independent dependency. [Contest design at `fce236d5`](https://github.com/nvawntien/astracode/blob/fce236d58410331e8bb950add1aa9fac1f44b7b8/openspec/changes/add-contests/design.md)

| Private RPC | Required behavior |
| --- | --- |
| `AuthorizeReminderAttempt` (`Authorize`) | Use the same durably bound attempt. Contest serializes eligibility against the confirmed schedule, channel slot and predecessor evidence. A recovered grant retains its original identity and exclusive `not_after = min(authorized_at + 30s, binding.starts_at)`. |
| `ResolveReminderAttempt` (`Resolve`) | `OBSERVE` recovers stored state or returns uncertainty. `SEAL_NO_GRANT` serializes with Authorize and returns a winning grant or terminal no-grant evidence. After a lost seal reply, one bounded same-binding observation may return unresolved state. |
| `RecordReminderAttemptOutcome` (`RecordOutcome`) | Report the exact durable local outcome for the bound grant. Identical replay returns the same stored state and outcome revision. Recover a lost report with same-attempt Resolve. Conflicting evidence preserves the stored result. |

Every operation validates the full contest/revision/recipient/reminder/kind/delivery/attempt/channel/fence/predecessor binding and the immutable start, including native nanoseconds. Decision and outcome revisions are independent. Use the approved 2s per call, 5s operation and at most three-call bounds, shortened by applicable deadlines. Recovery after expiry is read-only or reports existing evidence. [Accepted ADR-0014](../../../../docs/architecture/adr/0014-contest-reminder-authorization.md) · [Review evidence](../../../../docs/architecture/adr/0014-review-evidence.md) · [Acceptance closeout](../../../../docs/architecture/adr/0014-acceptance-closeout.md)

## r2 candidate and existing evidence

| Artifact | SHA256 |
| --- | --- |
| [r2 candidate proto](contracts/reminder-authorization-r2.candidate.proto) | `08309cdfcc07e4959ccb30bda488a685155a23143a4a947029f096047c23a383` |
| [Conformance vectors](contracts/reminder-authorization-r2.conformance.json) | `ade651648f55c8865851b011e2ede6c4347f8de4b73337134f9beeaa5b461f34` |

The vectors cover 32 scenarios for each channel. r2 appends immutable `starts_at` at binding field 11 and categories 9–11 for eligibility uncertainty, trigger pending and retry blocked. Each category is valid only for nonterminal deferral. A positive retry hint is advisory and must satisfy `observed_at < retry_after < starts_at`. The historical candidate remains at SHA256 `5c1cf02c806223102bd6d774dd823e2dfb3f2e5e50f8e6aa4523f3c40e1dc453`. The [contract registry](../../../../docs/architecture/contracts/notification/contract-sets.json) records the approved protocol scope.

## Joint acceptance checklist

Record the Notification client SHA, Contest server SHA, promoted contract hash, generated toolchain, fixture selector and authority, environment, executed cases, outcomes, skips and cleanup in the existing evidence workflow.

1. **Native round trips — both owners.** Run the 64 r2 cases for both channels through the generated mapping and all three RPCs, including Resolve observe/seal. Check exact signed-int64 revisions and nanosecond binding, missing and changed fields, class/category/outcome matrices, terminal replay after expiry, strict retry hints and sanitized conflict responses.
2. **Contest serialization and producer — Contest with Notification.** Exercise both Authorize/Seal and reschedule/grant orders, unresolved predecessor then same-attempt reevaluation, late lock acquisition and rejection of new obsolete/expired attempts. Run normal/catch-up overlap and publication rollback against the reviewed shared outbox pin. Compare winning identities and the original immutable grant window.
3. **Durable attempt recovery — Notification with Contest.** Inject lost Authorize, Seal and RecordOutcome replies, conflicting reports, older decisions, stale-worker callbacks and lost local CAS. Verify known state survives, both revision namespaces remain exact and independent, and recovery uses the same attempt. Check accepted or indeterminate email evidence blocks automatic resend and the in-app channel remains independent.
4. **Alias and Kafka durability — Notification.** Exercise redelivery, incompatible aliases, a different fact ID for the same reminder, expiry, out-of-order completion and rebalance. Compare durable fact/effect/disposition and per-channel obligation counts. Verify revocation blocks stale writes and offsets only acknowledge the contiguous committed prefix.
5. **In-app deadline and rollback — Notification with Platform.** Verify concurrent workers yield one inbox row and its winning outcome. Exercise commit before cutoff, equality, locks crossing cutoff, writes staged before cutoff, lost COMMIT responses, rollback, cancellation and stale-owner fencing. Verify final locked admission plus skew strictly before cutoff. Measure late commits and acknowledgements separately. Late visibility never permits another effect. Use primary recovery to return committed evidence after expiry or retain RECOVERING until conclusive rollback and fenced absence.
6. **Private security and capacity — Platform/Security with both owners.** Verify certificate validation, the Notification workload identity and per-method authorization for the exact artifact. Test unauthorized identity, mismatched binding, bounded admission and deadlines, privacy-safe errors/telemetry and routing restricted to the private listener. Check channel readiness and the applicable SMTP/Auth isolation separately before managed email activation.
