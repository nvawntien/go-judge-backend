# progress.md — add-moderation-notifications

## Verified state

- Codex13 adopted the existing Digest source selectively onto develop d0bd9de1 under the ownership decision in Issue #94 comment 7654378948.
- Scheduler and fanout are the nine unchanged feature files retained by PR #126 from PR #100. Digest gRPC adapters and tests come from PR #100 at 63143596 and use the existing Notification gRPC package. They share the retained sanitized RPC error mapping.
- Digest coordination helper and store come from PR #104 and PR #126 at 0affa17a. The nil-preserving digest error mapping moves with its caller. Conflict quarantine and the shared fact transaction are outside this Digest increment.
- Go 1.25.8 baseline `make test-quick` passed on d0bd9de1. Digest, gRPC and PostgreSQL package race tests passed, including TestDigestClientsUseVerifiedMTLSAndScopedMethods and the retained bridge/precision cases. Notification module vet and full `make test` passed, including frontend checks/build, Compose and strict OpenSpec 40/40.

## Last session

- The current-compatible PR #177 consumer tree 73c9482b retains the exact develop Outbox fixture and the accepted 11451d31 moderation bytes. Notification module race and vet passed in the exported tree. Existing PostgreSQL/Kafka receipts remain tied to their historical source. See PR #177 comment 7654518116 and Issue #111 comment 7654409117.
- No numbered schema, frozen evidence, shared contract, runtime configuration or task receipt changed. B01–B07 remain open on this integrated branch.

- Added `TestDigestNumberedPrefixFanoutSQL` for the installed Goose 00004 prefix. It uses the existing enrolled runtime role, scheduler and real batch store, with bounded authority doubles and the existing test timing seam. It covers authoritative zero, each unavailable authority, rollback after a real Inbox insert, immutable snapshots, and one recipient revision on replay.
- Focused Go 1.25.8 persistence race/vet passed for the compiled source and bridge tests. The numbered-prefix SQL group skipped before opening a connection because no accepted 00004 fixture was enrolled. No SQL result is claimed for this group.

- `Fanout.Run` now invokes the existing scheduler on startup and on each runtime wake, serially. Focused Digest race/vet passed, including outage deferral until the next wake and cancellation of an in-flight authority call before joining and releasing the lease.

- Applied the retained Digest composition patch at commit 9b391b36 after #177 merged. It matched SHA-256 `a29c5f34c0b285faba96a2826500c3aed980cd20f19cbbb6dab5bf087b551d86`. Digest now has an opt-in server entrypoint, independent cancellation/join, private client cleanup, and a dedicated fatal signal for unexpected exit.
- Promoted Coordination as 00004 from the retained Codex11 handover, SHA-256 `30e8d53b441064d26575db2d2e7256f5e9afd6ce5bf667ce02fcf129e93b5a8b`. Frozen migrations 00001–00003 and the accepted Kafka worker match develop. Managed and local runtime grants keep the guard table owner-private and allow only the reviewed lock-function execution and scoped evidence writes.
- Go 1.25.8 Notification module race and vet passed with the new runtime/version/grant source. Frozen contract check, strict child OpenSpec and whitespace checks passed. New SQL cases `TestDigestNumberedPrefixFanoutSQL` and `TestCoordinationRuntimePrivilegesSQL` require a new official-prefix fixture. Prior schema-3 moderation evidence remains historical for that prefix.

## Broken or unverified

- The official 00004 candidate and Digest composition are on the owning branch. Exact-source supervisor enrollment, schema-4 PostgreSQL acceptance, shared release-reader support and protected merge remain pending.
- Auth's directory source is dormant. Problem/Quiz Counts still requires an owning authoritative runtime with complete queue writer coverage. The tested mTLS clients use local fixture servers.
- Genuine moderation delivery requires the existing Problem writer, owning schema, relay and staging Kafka connectivity. The consumer alone does not establish this path.

## Next action

- Run the exact authorized official-prefix fixture when Codex7 registers it, including all three moderation SQL groups and the restricted managed role check. Keep Digest disabled until both native authorities are verified. P0 moderation activation stays independent of Digest completion.
