# progress.md — add-notification-inbox

## Verified state
- PR99 feature/add-notification-inbox, original head 19a5ad509cb2eeff71c113fbdd5051f58ff36e31 reconciled with develop 182d4a4a47d09362b68ce717d34e76686c90843e. Original handoffs remain in the first parent and PR discussion.
- A01–A03 retain their original child receipts. TestInboxSnapshotConsistency and TestReadRetryAfterMutation passed 16 subtests on the historical source recorded under evidence/postgres-d4c5c012. The previous REST conformance witness covered 41 examples. These receipts do not establish current live delivery.
- Earlier browser evidence in Issue94 comment 7659121132 covers authenticated empty Inbox, bell, ticket and SSE only.

## Last session
- Preserved develop's current Gin handlers, session and stream behavior, shared controller, retry focus, workflow and fixture supervisor. Restored PR99's own SQL suites and optional detail adapter with its tests. Its scoped request helper is exported again. No detail activation.
- Initial persistence compile found two duplicate seed declarations. Verified both standalone definitions were identical to those in inbox_live_test.go and retained the original definitions there.
- Go 1.25.8 make test-notification-unit SLICE=inbox and persistence package go test -race passed. Website notifications suite passed 102 tests across seven files. Lifecycle validation passed for eight children and 52 tasks.
- Go 1.25.8 / Node 22.24.0 make test passed, including 958 frontend tests, production build and strict OpenSpec 40/40. First invocation used umask 077 which masked deliberately permissive benchmark fixtures. Both tests passed under normal 022. Font fetch timeout was isolated to address selection. Full run used NODE_OPTIONS=--dns-result-order=ipv4first --no-network-family-autoselection.

## Broken or unverified
- A04–A06 remain open for live credential changes, authorized historical detail and populated Inbox delivery. The scoped adapter now rejects mismatched pagination and the UI explains unavailable details. The 190 notification tests include the new malformed-page and fallback cases.
- Foundation merged via PR95. F-READY remains unpublished. The current PR99 head still requires CI and independent review.

## Next action
- Run bounded SQL verification on the committed integration. Verify actual populated pagination, committed SSE, reconnect, read persistence and idempotence, cross-account isolation and logout with genuine moderation. Record NC-02 evidence before Gate 2.

## Notes for the reviewer
- The ledger delta restores only the recorded Inbox Gate 1 and Apply evidence. No release, migration, gateway or canonical contract changes.
