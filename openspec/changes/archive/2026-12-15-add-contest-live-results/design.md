## Context and ownership

Use merged develop1b3e6793 and existing ContestResults/contestApi plus the existing Submissions4second pending-state polling pattern. Codex3 changes only the results view, related tests/docs and this change. No general polling hook/framework or replacement for paused Codex1/7/9 responsibilities. Existing app/service boundaries in docs/codebase/ARCHITECTURE.md remain unchanged.

## Decisions

NON-BREAKING consumption of existing public GET standings. Start when visible; one request and one pending refresh timer; schedule after a successful pending snapshot. Hidden tabs abort/cancel work, visible return obtains current state, route/unmount cleanup rejects old results. An initial unavailable service does not loop requests; failures retain known data with a safe warning and stop automatic work until manual refresh or visible return. Server finalized stops periodic refresh; no elapsed-time or judged-count inference.

Final results remain the immutable server snapshot. Manual refresh failure or contradiction cannot silently replace a known final result. Preserve decimal-string IDs/revisions. Codex5 explicitly confirmed the actual rules in issue1297626585070 against backendc3f3bd5f99f54494c4a83dfb3a8dafbf5705dd94: compare schedule first, reject older schedules and lower persisted standings counters, never reset the counter across pre-start schedule changes, accept equal-counter nonfinal roster/visibility changes from the current request/account epoch, and require strictly greater finalization counters even with identical rows. Published final snapshot/version remains immutable. Private ReconcileBatch does not establish browser finality. Current-user highlighting uses existing Auth identity only, never invented names or private lookups; account changes cancel the old request epoch and reload the public snapshot.

## Verification and docs

Use existing Vitest fake timers and response doubles to cover foreground updates, serialized requests, hidden/visible recovery, error retention, final stop/immutability and route cleanup. Keep existing55Contest regressions. Run root quick/full, frontend typecheck/lint/format/build, gateway client, strict OpenSpec and whitespace. Update website/README.md/progress and hand off through issue129; source review stays in the new PR. No live backend/browser/S3/deployment claim.
