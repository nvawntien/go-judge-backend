# Learning

Learning owns persisted roadmaps, reading progress and trusted practice projections in `learning_db`. The existing Reading executable uses verified gateway mTLS, shared Auth revocation checks, bounded requests and loopback readiness. Actual staging/browser acceptance is separate from source and fixture verification.

## Implementation

- `internal/domain` owns roadmap/identifier validation, actor policy, prerequisites, completion transitions and immutable logical-node rules.
- `internal/application/dto` contains typed request/response and projection data.
- `internal/application/port/inbound` defines the consumed Learning and Practice use cases. `port/outbound` defines the owning repository and transaction ports.
- `internal/application/usecase/learning` contains the actual authoring, reading, follow, Continue and Practice implementations. No forwarding usecase layer is added.
- `internal/adapter/inbound/http/handler/user` and `handler/admin` map the existing operations through shared response helpers. The bounded strict JSON parser preserves R02 requirements that Gin's default binding does not provide.
- `internal/adapter/outbound/persistence/postgres` implements the owning repository. All callbacks retain the existing transaction-scoped advisory lock, consistent snapshot and rollback behavior. No runtime DDL is performed.
- `internal/container/providers.go` and its pinned Wire injector compose the checked repository, use case ports, named handlers and router after the unchanged schema/TLS startup checks.

The reference comparison and retained exceptions are in [reference-conformance.md](../../openspec/changes/add-learning-roadmaps/reference-conformance.md). It is inspection evidence, not an independent architecture verdict.

## Behavior and acceptance boundaries

Staff authoring retains explicit publication, ownership and immutable track checks. Guest and personal reads retain current TrackAccess, premium expiry, prerequisite enforcement and safe teaser projections. Continue recommends the first eligible incomplete node in author order. Unfollow remains possible after hiding or expiry. Progress is personal and persisted.

Official `migrations/00001_initial_schema.sql` and workspace/root/CI enrollment were accepted through PR202. Migration packaging, restricted grants, image and verified gateway deployment remain Codex2-owned. The accepted migration bytes are unchanged.

Schema1 supports the independent Reading runtime. Coordinated Practice cutover uses the standard-build `NewCreditStore` and atomic Consume path with source/event/digest receipts, immutable node identities, completion records and shared Outbox. Legacy ApplySolved rejects CreditTx. Do not activate this mode before the additive owning schema, producer authority, authenticated transport, history and registry cutover are ready. Original-event recovery and real producer-to-Learning acceptance remain separate from candidate fixture tests.

## Verification

```sh
GOTOOLCHAIN=go1.25.8 GOWORK=off go test -race -count=1 ./...
GOTOOLCHAIN=go1.25.8 GOWORK=off go vet ./...
python3 scripts/test-postgres.py --credit
GOTOOLCHAIN=go1.25.8 go run github.com/google/wire/cmd/wire@v0.7.0 diff ./internal/container
```

The PostgreSQL runner uses disposable candidate ledgers. Official numbered migration tests and staging/browser acceptance are recorded distinctly in the [existing progress record](../../openspec/changes/add-learning-roadmaps/progress.md). Runtime inputs and rollback behavior remain in [RUNTIME.md](RUNTIME.md).
