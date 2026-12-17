# Contracts

Machine-readable interfaces between AstraCode components. The rules are defined in
[ADR-0005](../adr/0005-api-and-event-conventions.md); this page indexes the files and summarises the rules. ADR-0005 is **Accepted** following Orchestrator approval and independent technical review. These are contract
obligations, not a claim that the runtime or all listed schemas already implement them.

## Index

| Interface | Location | Contents |
|---|---|---|
| Domain events | `events/` (created by M1-06) | One JSON Schema of `data` per event type and version (`<type>.json`). The first event types come with M1-06. |
| REST APIs | [`openapi/problem.yaml`](openapi/problem.yaml) | Problem catalog/authoring/package and affected Submission admission operations; incremental OpenAPI 3.1. |
| Contest REST | [`openapi/contest.json`](openapi/contest.json) | Management, registration, standings, rating results and profile history. [Participation](../../../openspec/changes/archive/2026-12-15-add-contests/contracts/participation.md) links the Problem and Submission operations. |
| gRPC | [`proto/`](../../../proto/) | Source of truth; generated Go in `pkg/pb/`. |
| Judge command messages (legacy) | [`pkg/judge/`](../../../pkg/judge/) | `JobMessage`, `ResultMessage`. They keep their format and accept only NON-BREAKING changes. |

## Domain event contract index

The M1-06 permanent event index is complete; Gate 1 was explicitly approved at `81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d` and all 14 contract-only tasks are reverified complete:

| Artifact | Contents |
|---|---|
| [Catalog](events/catalog.md) · [registry](events/registry.json) | All 14 full versioned types; producer/source/topic/key, aggregate kind and six ordering cohorts; registry links every payload schema |
| [Envelope](events/envelope.schema.json) · [examples](events/examples.json) | CloudEvents shape and positive examples for every type, normal reminders and catch-up |
| [Semantics](events/semantics.md) · [approvals](events/approvals.md) | Transactions, revisions, compatibility, approved D01–D06 and separate protocol/artifact review gates |
| [Owner handoffs](events/handoffs.md) · [KPI audit](events/analytics.md) | Runtime prerequisites/acceptance, Auth follow-up proposal and M3-04 completeness responsibilities |
| [Contract checks](events/README.md#run-the-contract-checks) | Locked isolated schema/routing/raw-byte/int64/compatibility tests and synthetic archive-independence verification |

Gate 1 approval and contract-only completion do not imply ADR-0014 acceptance or downstream runtime readiness. These
permanent links and the suite do not depend on an active OpenSpec change folder.

## Rules in brief

- **HTTP JSON body** uses `{status, code, msg, data}`. Validation errors may add `errors: [{field, code, msg}]`.
  Errors omit `data`; successes may omit it and `msg` may be empty. Non-JSON streams follow their own contracts. New business codes in `pkg/response/codes.go` use their first three
  digits as the HTTP status, with explicit mapping and response tests. Preserve legacy `50001 → 400`; the
  range fallback is not a prefix decoder. Changing an existing status requires a BREAKING rollout. Clients rely on the HTTP status first and handle empty gateway errors.
- **REST JSON and event data:** snake_case fields, RFC 3339 UTC timestamps, `lower_snake_case` enums, UUID strings for new entities,
  `page`/`limit`/`total`/`total_pages` pagination (cursor allowed for unbounded lists).
- **Protobuf:** native types/enums and explicit presence when absent differs from default; declare units and
  unknown-enum behavior. ProtoJSON follows its own encoding rules. See ADR-0005 §2.
- **Events** use CloudEvents 1.0 structured JSON and versioned types `astracode.<domain>.<event-name>.v<N>`.
  The producer `astracode/<service>-service` writes to `astracode.<service>.events`. The Kafka key is the UTF-8
  `subject` string. CloudEvents identity is `source` + `id`; AstraCode requires globally unique event UUIDs.
  Distinct facts never intentionally reuse an ID. Replays keep `id`, and consumers deduplicate effects, skip unsupported types and accept unknown
  optional fields. `data` refers to people only by `user_id` and excludes email addresses, names, secrets, source
  code, testcase data and premium content. The encoded Kafka value is limited to 64 KiB (65,536 bytes).
- **Correlation** uses exactly one canonical lowercase UUID in managed-ingress `X-Request-ID` and gRPC
  `x-request-id`; missing/malformed/duplicate transport metadata creates a safe operation ID. It is diagnostic,
  not authorization or proof of originating HTTP identity. Events carry known request correlation as
  `correlationid`; scheduled events without a request omit it. M0-14 implements optional legacy `correlation_id` and
  deterministic `legacy_attempt` fallback in its change; the full canonical S2 acceptance remains Task 6.2.
  See the [baseline guide](../reliability-observability.md) for exact implemented/evidence boundaries.
  AttemptID fallback never proves HTTP origin and must not populate domain-event request correlation.
- **Identities:** request correlation links operations; event identity identifies a fact; durable outbox publication
  identity tracks one representation/destination with independent status; Judge AttemptID fences official results.
  None replaces another. Legacy judge keys, business validation and AttemptID fencing remain unchanged.
- **gRPC errors** use canonical codes. Callers translate the code and keep the callee's message internal. Retry
  `Unavailable` or `DeadlineExceeded` within the deadline for read-only operations or operations whose contracts make retry safe.

When registering an event, record its trigger, producer, consumers, topic and subject/key rule. Link its versioned
`data` schema and synthetic examples. Check the envelope, key and byte limit separately from the payload schema.

## BREAKING or NON-BREAKING

Every contract change is labelled in its change and PR.

| Interface | NON-BREAKING | BREAKING ships as |
|---|---|---|
| REST `/api/v1` | New endpoint, response field, optional input or business code | Same PR and release as the website update; `/api/v2` only for clients outside this repository |
| Events | New optional field or new event type | Publish `.vN+1` alongside `.vN` for at least one release and until consumers migrate. Both representations keep the same `id` for the same fact. |
| gRPC | New field, RPC or enum value callers can treat as unknown | New `v2` package; removed fields declared `reserved` |
| Judge messages | New optional field | Migration to the event envelope, with its own rollout plan |

See ADR-0005 §4 for the full definitions.

## Dual publication

ADR-0005 §4 is authoritative. Both versions keep the same `source`, event `id`, `subject`, `time` and known
`correlationid`; they have separate durable publication identities for their destination/full versioned type.
All required publications commit atomically with the state change. Each has independent status and retry state;
v1 success cannot hide v2 failure. Retry/restart retains stored bytes and publication identity. Replay preserves
fact identity and original publication evidence. Consumers select one version per effect, retain deduplication
history across switching, account for unprocessed backlog, and skip unsupported versions before recording an effect.
Deduplication is by event ID (or source + ID) within the consumer effect namespace, never by type/publication ID.
Resolve representation lanes through the reviewed aggregate-kind/cohort mapping; related full types share the appropriate lane. Preserve ordered publication per aggregate and representation; a failed earlier publication cannot be bypassed by a later
fact in that stream. Consumers still tolerate duplicates and out-of-order delivery. M1-13 owns implementation.

## Contract authoring and verification

Use ADR-0005 §7's full checklist and §8's acceptance scenarios. Every change records BREAKING / NON-BREAKING,
affected clients, rollout and exact verification evidence. Additive syntax alone does not prove compatibility.

| Interface | Author must specify | Verification owned by the contract/implementation change |
|---|---|---|
| OpenAPI 3.1 | Operation IDs, methods/paths, media types; authentication/trusted gateway boundary and authorization; field constraints/units; required, omitted and nullable semantics; pagination; actual HTTP/business-code mappings including legacy exceptions; gateway errors and streams | Schema/example checks; valid/invalid and authorization cases; handler mappings, website behavior and gateway/router parity when exposure changes |
| gRPC | Caller trust/authentication and authorization; native types/presence/units; validation; per-RPC errors and HTTP translation; deadlines, unavailable behavior and retry safety; unknown enums and reserved fields | Established protobuf toolchain when changed; caller compatibility, authorization, error, deadline/cancellation and retry cases |
| Events | Trigger/transaction, producer/consumers, topic/key; envelope and versioned payload schemas with identity/dialect; constraints/units/nullability; additive unknown properties; ordering/revisions, replay and migration | Separate envelope/payload/key/byte checks; valid, missing, mistyped and extra-field examples; unsupported versions, minimization, metadata preservation, replay and durable effect deduplication |

New event schemas use JSON Schema draft 2020-12. M1-06 supplies reconciled envelope/payload schemas and synthetic compatibility fixtures, including version switching, unsupported versions and an isolated archive-independence check. Its permanent catalog/checks do not depend on active OpenSpec paths. M1-13 and producers/consumers verify atomic dual-publication creation,
independent status, partial failure, retry/restart, acknowledgement/status-write failure, replay and aggregate
ordering. M0-14 owns the mixed-version legacy judge diagnostic compatibility matrix. These are future checks;
M0-10 validates their documentation, not their runtime implementation.

## Handoffs

See [ADR-0005's roadmap](../adr/0005-api-and-event-conventions.md#contest-handoffs-and-dependency-roadmap).
M0-12 confirms boundaries and lifecycle decisions; M1-06 makes shared event contracts ready; M1-13 supplies durable
publication runtime guarantees. M2-01 engineers Contest REST/RPC/event interfaces before integration; M2-02 and
M2-03 can prepare contracts in parallel once standings/finalization semantics are stable, but runtime readiness
requires M2-01 and the delivery-plan dependencies. Settled ranking, penalty, no-freeze and rating rules remain
unchanged. No subsequent milestone is authorized by this index.


## M1-03 track compatibility

REST optional fields/filter and protobuf response field 6 are NON-BREAKING wire
additions. Interpreting formerly ignored supplied `track` is BREAKING input behavior;
website and server ship together. Omission preserves DSA creation. Runtime compatibility
requires closed ingress/drain/old Problem stop, migration, new Problem verification,
then strict Submission consumers; an old server's missing field yields 503. The
DSA-only CHECK does not detect ignored author intent. No new routes/headers/events.

Validate both draft and implemented OpenAPI plus synthetic schema fixtures with
`python scripts/check-content-track-contracts.py` in an environment containing
`openapi-spec-validator==0.7.2` (and its dependencies). These are document checks;
`make test-db`/`make test` verify runtime paths. No entitlement or teaser projection
is defined by this contract. See the [M1-04 handoff](../../../openspec/changes/archive/2026-12-15-add-content-tracks/design.md#handoff-to-m1-04).
## Notification implementation drafts

M1-10's [permanent contract packet](notification/README.md) contains proposed REST/private-native contracts,
shared actor/snapshot semantics and planning checks. The [program ledger](../notification/program.md) assigns
exclusive child ownership and keeps F-READY/owner approvals unpublished until actual evidence. These drafts do
not change the accepted [domain event contracts](events/README.md) or authorize runtime implementation.
