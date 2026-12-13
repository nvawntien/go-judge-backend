# progress.md — add-moderation-notifications

## Verified state
- PR100 feature/add-moderation-notifications, first parent 63143596ef40d3f7b275f32f7a51b22f8bcbfe89 contains original receipts, source references and the NC-03/NC-04 evidence matrix. Reconciled against develop 182d4a4a47d09362b68ce717d34e76686c90843e.
- B01 retains the original 436c733 mapping evidence and 44fd2d2 task receipt. B02–B07 remain unchecked pending current acceptance and dependencies.

## Last session
- PR104, PR126 and PR177 adopted the PostgreSQL coordination, Digest bridge and moderation consumer. Kept current gRPC directory and counts adapters, serial wake loop, broker binding, privacy coverage, runtime group test and central fixture selectors. No second adapter or scheduler.
- Recovered only this child's independent Gate 1, Apply and B01 receipts into the current ledger. The source and contracts remain identical to develop.
- Go 1.25.8 make test-notification-unit SLICE=moderation and uncached race tests passed for Digest use cases, gRPC adapters, Kafka intake, PostgreSQL adapters and container. The lifecycle audit passed for eight children and 52 tasks. Ordinary race tests exclude real enrolled resources.

## Broken or unverified
- PR162 still owns the combined executable and paired delivery review. No new business activation or populated browser acceptance.
- The retained Problem census integration d6f800cb depends on the owning executable. Community 6.5 requires both-kind writer and backfill evidence. Preserve unavailable counts until authoritative. Real Auth Directory, snapshot-fenced fanout, restart and cutoff acceptance remain open.
- No full child acceptance, canonical publication or archive.

## Next action
- Verify the registered schema 4 coordination and broker scenarios on this merge, then record results. Reconcile the retained census with the reviewed executable and prove private authority behavior before enabling Digest.

## Notes for the reviewer
- The historical member checkpoint at c56bba1f covered the earlier SQL prefix. Treat its evidence separately from current runtime and deployment.
