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

## Broken or unverified

- Digest requires Coordination 00004 promotion, owning runtime grants, bridge PostgreSQL acceptance and scheduler composition. The current schema chain ends at 00003.
- Auth's directory source is dormant. Problem/Quiz Counts still requires an owning authoritative runtime with complete queue writer coverage. The tested mTLS clients use local fixture servers.
- Genuine moderation delivery requires the existing Problem writer, owning schema, relay and staging Kafka connectivity. The consumer alone does not establish this path.

## Next action

- Codex11 can selectively adopt this branch and coordinate 00004 plus owning fixture enrollment. Bind the existing scheduler only after the native owners verify both private sources. Keep the P0 producer and consumer activation independent of Digest.
