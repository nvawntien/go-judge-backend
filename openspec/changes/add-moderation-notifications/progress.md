# progress.md — add-moderation-notifications

## Verified state

- Codex13 adopted the existing Digest source selectively onto develop d0bd9de1 under the ownership decision in Issue #94 comment 7654378948.
- Scheduler and fanout are the nine unchanged feature files retained by PR #126 from PR #100. Digest gRPC adapters and tests come from PR #100 at 63143596 and use the existing Notification gRPC package. They share the retained sanitized RPC error mapping.
- Digest coordination helper and store come from PR #104 and PR #126 at 0affa17a. The nil-preserving digest error mapping moves with its caller. Conflict quarantine and the shared fact transaction are outside this Digest increment.
- Go 1.25.8 baseline `make test-quick` passed on d0bd9de1. Digest, gRPC and PostgreSQL package race tests passed, including TestDigestClientsUseVerifiedMTLSAndScopedMethods and the retained bridge/precision cases. Notification module vet and full `make test` passed, including frontend checks/build, Compose and strict OpenSpec 40/40.

## Last session

- The current-compatible PR #177 consumer tree 73c9482b retains the exact develop Outbox fixture and the accepted 11451d31 moderation bytes. Notification module race and vet passed in the exported tree. Existing PostgreSQL/Kafka receipts remain tied to their historical source. See PR #177 comment 7654518116 and Issue #111 comment 7654409117.
- No numbered schema, frozen evidence, shared contract, runtime configuration or task receipt changed. B01–B07 remain open on this integrated branch.

## Broken or unverified

- Digest requires Coordination 00004 promotion, owning runtime grants, bridge PostgreSQL acceptance and scheduler composition. The current schema chain ends at 00003.
- Auth's directory source is dormant. Problem/Quiz Counts still requires an owning authoritative runtime with complete queue writer coverage. The tested mTLS clients use local fixture servers.
- Genuine moderation delivery requires the existing Problem writer, owning schema, relay and staging Kafka connectivity. The consumer alone does not establish this path.

## Next action

- Codex11 can selectively adopt this branch and coordinate 00004 plus owning fixture enrollment. Bind the existing scheduler only after the native owners verify both private sources. Keep the P0 producer and consumer activation independent of Digest.
