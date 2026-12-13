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

## Integrated Inbox and Auth coordination

The earlier asymmetric failure is now blocked before dispatch. All cooperating Auth writers must publish and read back a fresh changing marker while holding COOKIE_LOCK. The marker invalidates cached authority. Only /me and the committed Auth state can restore access. A failed logout leaves a visible error. Unsupported coordination blocks credential changes. External cookie replacement and managed browser acceptance remain outside this local result.

- Seven regression cases failed before the correction. All 988 website tests passed, including delayed responses, same-user replacement, account switching, stale stream retirement and writer-only storage failure. A two-tab Chromium check with synthetic HttpOnly cookies verified zero mutation requests on writer-only denial and retirement after coordinated replacement. The prior ordinary Quiz journey is retained separately.

- Verified A04 cases combine the credential replacement, owner, role, stale version, pagination and unavailable detail cases from notifications-state, notifications-api and notification-credential-source with the actual [local Quiz run](../../integrate-notifications-core/progress.md#local-quiz-journey). The browser verified populated delivery, private detail, persistence after reload and logout from a second tab. The role transition was exercised by component tests.
- Verified A05 cases reuse TestInboxSnapshotConsistency and TestReadRetryAfterMutation on PR99 at 6a41e7a6 (both passed, cleanup verified in 12.87 seconds), TestHandlersAuthVisibilityAndStrictParsing, TestInboxFrozenRESTConformance (41 examples) and make test-notification-unit SLICE=inbox. The local moderator could not mark the contributor's item read. The contributor saw the original read timestamp after reload and a 401 after logout.
- Foundation F-READY is published in PR223. See the A06 checks below. No staging acceptance or archive is claimed.
- Quick and full verification passed after updating the strict inventory for the two new NC-02 scenarios. The gateway client tests initially lacked browser coordination. The isolated adapter now supplies storage and a single-tab lock, keeping the original HTTP assertions. All four gateway tests passed, including zero logout requests on denied storage. The website guide covers rollout and rollback. At 8ea3f709 all 17 required hosted checks passed. A06 covers the documented local behavior and review request. The combined source tree after #235–237 also passed full verification, four gateway tests and strict OpenSpec. Require CI again for the final head.
