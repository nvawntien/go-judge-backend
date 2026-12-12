# progress.md — integrate-notifications-core

## Verified state
- Baseline d0bd9de1 passed Go 1.25.8 `make test-quick` with 40 strict OpenSpec items.
- Project-wide integration tasks I01–I07 remain open. Existing Foundation, Inbox/Realtime and process/health fixes are on develop through #95, #112 and #206.

## Last session
- I03 reuses the retained [Codex3 HTTP correction](https://github.com/nvawntien/astracode/issues/94#issuecomment-7651562053) and Codex12 adapter handoff c154190d. The service composes one Gin business router for the five reviewed endpoints and retains its separate mTLS health handler.
- Go 1.25.8 `go -C services/notification test -race -count=1 ./...` and `go -C services/notification vet ./...` passed. Coverage includes route and method parity, verified mTLS ticket/stream/reconnect, safe error and log output, and the existing deadline, cancellation and capacity controls.
- Integrated the shared HTTP and SSE registry from Codex12 ac0e2cc1. The configured runtime injects one process registry. The adapter records route templates and counts an SSE connection only after its first successful native flush. The module race suite and vet passed after integration.
- `TestRuntimeHealthMethodDoesNotFallThroughToBusinessRouter` reproduced the unsupported-method 404 with the recovered wiring. The fixed mount returns 405 with GET/HEAD allowed and does not ping the database for unsupported methods.

## Broken or unverified
- Canonical service identity from #209, private scrape wiring, current designated review/CI and authenticated staging browser acceptance remain open. Local module tests do not execute the protected SQL fixture.
- Moderation consumer #177 and the website publisher activation are independently coordinated. The existing producer and delivery dependencies remain with their assigned owners.

## Next action
- Consume the reviewed shared identity source, then obtain focused review and CI for the current combined I03 candidate. See [Issue111](https://github.com/nvawntien/astracode/issues/111#issuecomment-7654420703) for bounded PR placement.
