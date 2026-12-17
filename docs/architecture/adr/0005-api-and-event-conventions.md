# ADR-0005 — API and event conventions

| Field | Value |
|---|---|
| Status | Accepted |
| Date | 2026-11-24 |
| Accepted | 2026-12-06 — Orchestrator approval after independent technical review of `b7f4907352bb892798e12e93658dddeb305433a7`; PR #85 remains subject to independent GitHub review and required checks |
| Milestone | M0-10 |
| Requirement | Contract rules in `AGENTS.md` (BREAKING / NON-BREAKING); NFR-R04, NFR-O01, NFR-S13 |
| Implementation | M1-06 (first event contracts), M1-13 (relay), M0-14 (correlation in logs); every change that adds or changes an interface |
| Owner | Orchestrator |
| Review | Service owners |

This ADR fixes the **shape** shared by every AstraCode interface: HTTP responses and errors, domain event envelopes,
topics, data formats, versioning and the meaning of BREAKING / NON-BREAKING, and where contract files live. It
defines no specific endpoint or event. M1-06 and each feature change define those within these rules. Service
boundaries and the dependency map are in [ADR-0007](0007-service-boundaries-and-data-ownership.md) (Proposed).
Identity headers and entitlement propagation are in ADR-0007 §4.

## Context

- **HTTP.** Gin JSON API responses use `pkg/response` with `{status, code, msg, data}`. `code` is a five-digit
  business code from one registry ([codes.go](../../../pkg/response/codes.go)). The registry follows the pattern
  "first three digits = HTTP status" (`40001`, `40900`, `42900`). [`GetHTTPStatus`](../../../pkg/response/errors.go)
  does not fully enforce it:
  - Its fallback maps `40000–40999` to 400, so an unregistered `404xx` code would return 400. Registered
    not-found codes already map explicitly to 404.
  - The registered `CodeInternalError` (`50001`) maps to 400.

  There is no field-level validation detail. List endpoints use `page`, `limit`, `total` and `total_pages`. JSON fields
  are snake_case.
- **Client.** The website is the only API client and lives in this repository. It reads `code` and `msg`, and falls
  back to `httpStatus × 100` when the body cannot be parsed ([api.ts](../../../website/src/lib/api.ts)). Errors
  produced by the gateway, such as a missing or invalid token, return 401 with an empty body
  ([gateway notes](../../../envoy/README.md)).
- **Events.** The only Kafka contracts are the judge command messages
  ([`JobMessage`](../../../pkg/judge/job_message.go), [`ResultMessage`](../../../pkg/judge/result_message.go)). They are
  plain JSON without an envelope, event ID or version, keyed by submission ID, and made idempotent by `attempt_id`.
  ADR-0007 introduces domain events from several producers to several consumers.
- **gRPC.** Packages are versioned `…/v1` in `proto/`. Handlers return canonical gRPC status codes. No compatibility
  tooling (such as buf) exists, and `AGENTS.md` forbids inventing toolchains without establishing them first.
- **Correlation.** Envoy generates and logs `X-Request-ID` ([envoy.yaml](../../../envoy/envoy.yaml)). Services neither
  read nor propagate it.
- **Contracts.** `AGENTS.md` requires a BREAKING or NON-BREAKING label. The proposed
  [contract index](../contracts/README.md) exists, and the first machine-readable domain event schemas are planned for M1-06.

## Options

| Topic | Options considered | Chosen |
|---|---|---|
| HTTP error body | Keep the current envelope and extend it · RFC 9457 `application/problem+json` | **Keep and extend.** RFC 9457 is more standard, but it is BREAKING for every handler and for the website, and adds no capability we need. |
| Event envelope | Own envelope · **CloudEvents 1.0 structured JSON** | **CloudEvents.** Same effort as an own envelope, with a published specification, libraries and recognizable field names. |
| Judge messages | Wrap them in the new envelope · leave them as they are | **Leave them** as legacy command contracts. Wrapping them is BREAKING on the judging path and its protected rollout, for no new consumer. |
| Topics | One topic per event type · **one topic per producing service** | **Per producing service.** Fewer topics on a single-node Kafka; consumers filter by type. |
| REST versioning | Every BREAKING change → `/api/v2` · **BREAKING allowed in v1 when the website changes in the same PR and release** | **The latter**, while the website is the only client. |
| Contract files | Hand-written Markdown · machine-readable schemas | **Machine-readable**: JSON Schema for events, OpenAPI 3.1 for REST (incremental), `proto/` for gRPC. |

## Decision

### 1. HTTP responses and errors

1. Service-generated JSON API responses use `{status, code, msg, data}`. `status` is `success` or `error`, and
   errors omit `data`; successful responses may omit `data` when there is no value (`omitempty`). `msg` may be empty.
   Successful non-JSON responses, including
   [submission SSE](../../../openspec/specs/realtime-updates/spec.md#requirement-rt-15-sse-setup-and-heartbeats),
   follow their own media type and existing contract.
2. A validation error may add `errors: [{field, code, msg}]`. `field` is the JSON path of the input field. This is
   additive and NON-BREAKING.
3. Business codes are registered only in `pkg/response/codes.go`; services do not define codes locally.
   **New codes use their first three digits as the HTTP status** (`40405` → 404), with an explicit mapping in
   `GetHTTPStatus` and a test of the actual response. Its legacy range fallback is not a prefix decoder and must
   not be relied on for new registrations. Existing mappings remain compatible: notably `CodeInternalError`
   (`50001`) currently returns 400. Contract authors describe that exception as it runs today. Correcting an
   existing status requires a separate BREAKING change with the website updated in the same PR and release.
4. Clients rely on the HTTP status first. They must handle unknown business codes by their HTTP status, and must
   accept errors with an empty or non-JSON body, which the gateway can produce.
5. `msg` is safe to show to a user. It never contains stack traces, SQL, internal hostnames, tokens or personal data
   of another user.

### 2. Data conventions

These defaults apply to REST JSON and domain event data, not protobuf wire encoding. Existing contracts retain
their declared types and values.

| Item | Convention |
|---|---|
| JSON field names | `snake_case` |
| Timestamps | RFC 3339 in UTC with `Z` (`2026-11-24T09:00:00Z`) |
| Enum values | `lower_snake_case` strings |
| IDs | New entities use UUID strings. Existing entities keep their current types. |
| Lists | Pages with `page`, `limit`, `total`, `total_pages`. A list that grows without bound (for example a notification inbox) may use a cursor (`next_cursor`) instead. |

Protobuf uses native scalar, message, enum and repeated fields; enums are numeric on the wire and must tolerate
unknown values where compatibility requires it. Use an explicit presence mechanism (`optional`, message or `oneof`)
when absent differs from a default value. New timestamp fields use `google.protobuf.Timestamp` unless the contract
justifies another representation; existing integer durations retain their declared units. IDs remain strings for
UUIDs and the existing numeric type for numeric IDs. ProtoJSON has its own field-name, enum and int64 encoding
rules; any JSON exposure must explicitly document them rather than assuming REST defaults apply.

### 3. Domain events

**Envelope.** A domain event is a Kafka record whose value is a UTF-8
[CloudEvents 1.0 structured JSON object](https://github.com/cloudevents/spec/blob/v1.0.2/cloudevents/formats/json-format.md#3-envelope).
The attributes below are required for AstraCode producers except `correlationid`.

| Attribute | Content |
|---|---|
| `specversion` | `"1.0"` |
| `id` | Globally unique event UUID, assigned with the originating transaction and required outbox publications. Retries and replay keep the same ID (NFR-R04, [ADR-0007 §2](0007-service-boundaries-and-data-ownership.md#2-communication-rules)). |
| `source` | Stable producer URI reference `astracode/<service>-service`, for example `astracode/problem-service`. `<service>` is the same short producer name used in the topic. |
| `type` | `astracode.<domain>.<event-name>.v<N>`, for example `astracode.problem.moderation-decided.v1`. Event names are kebab-case past-tense facts. |
| `subject` | Aggregate ID as a nonempty string. Use the decimal representation for existing numeric IDs. IDs inside `data` keep their declared types. |
| `time` | UTC timestamp recorded with the state change and outbox entry in the originating transaction, in RFC 3339 with `Z`. It is stable on redelivery. |
| `datacontenttype` | `"application/json"` |
| `correlationid` | Optional canonical lowercase UUID containing known originating request correlation (§5). Omit it when the event has no originating request, such as a scheduled reminder. |
| `data` | JSON object matching the payload schema for the full versioned `type`. |

**Identity.** CloudEvents identifies an event by the pair `source` + `id`. AstraCode additionally requires event
UUIDs to be globally unique across producers. Distinct facts must never intentionally reuse an event ID, even
across sources. Therefore a consumer may deduplicate by `id` in its own durable effect namespace; using
`source` + `id` is also valid. Neither `type` nor publication identity belongs in that effect deduplication key.
An emitted correction is a new fact with a new ID; replay of the original fact retains its identity.

| Identity | Meaning | Stability |
|---|---|---|
| Request correlation | Diagnostic link across operations; many events can share it | Propagated when usable; normalization may create a safe operation ID (§5) |
| Domain event `source` + `id` | One business fact, independent of representation | Stable on retry, replay and dual publication |
| Durable outbox publication identity | One required representation of a fact to a destination | Separate durable identity/status per publication; stable on retry/restart |
| Judge `AttemptID` | Official judging attempt and stale-result fence | Remains authoritative on the legacy judge path; never replaced by correlation or event ID |

**Payload.**

- `data` carries the facts that consumers need, so that they do not call the producer back (event-carried state).
- It refers to people only by `user_id`. It never contains email addresses, names, passwords, tokens, source code,
  testcase data or premium content such as full statements or readings.
- The limit is 64 KiB (65,536 bytes) for the serialized UTF-8 Kafka value, including the envelope and payload.
  Producers check the encoded byte count before writing the outbox entry.

**Topics and keys.**

- Each producing service publishes its domain events to one topic, `astracode.<service>.events`, for example
  `astracode.problem.events`. Routing uses the producer's short name. Dispatch within the topic uses the full `type`.
- The Kafka key is the UTF-8 encoding of `subject`. This groups events about an aggregate in a partition.
  Consumers still tolerate redelivery and out-of-order arrival as required by ADR-0007.
- Consumers skip unsupported types or versions before recording an event as processed. For supported types, they
  validate required payload fields and ignore new optional fields. A malformed supported event must have no business
  effect. Its consumer defines and verifies failure handling without logging the payload.
- Each consumer deduplicates its own effects by `id`. It records processing with the durable effect, or uses an
  equivalent idempotent operation, so recovery between the effect and Kafka acknowledgement cannot apply it twice.
- Partition counts and retention are operational settings.

The following is a synthetic envelope example. M1-06 will define real event types and their payload schemas.
For this example, the topic is `astracode.example.events` and the key is the string `42`.

```json
{
  "specversion": "1.0",
  "id": "b206e975-f8e6-497b-bc9c-8e32d430b642",
  "source": "astracode/example-service",
  "type": "astracode.example.item-recorded.v1",
  "subject": "42",
  "time": "2026-12-03T00:00:00Z",
  "datacontenttype": "application/json",
  "data": { "item_id": 42 }
}
```

**Judge messages.** `judge.submission.jobs`, `judge.submission.results` and the DLT keep their current format as
legacy command contracts. They may only change in NON-BREAKING ways (§4). A future BREAKING change to them moves them to
this envelope.

### 4. Versioning and compatibility

A change to any contract is labelled **NON-BREAKING** or **BREAKING** in its change and PR, using these definitions.

| Interface | NON-BREAKING | BREAKING | How a BREAKING change ships |
|---|---|---|---|
| REST (`/api/v1`) | New endpoint; new response field; new optional input; new business code | Removing or renaming a field; changing a type, unit or meaning; a new required input; changing the HTTP status of an existing case; removing an endpoint | Inside v1 only if the website is updated in the same PR and the same release. `/api/v2` is introduced only when a client outside this repository exists. |
| Events (`type … .vN`) | New optional field in `data`; new event type | Removing or renaming a field; changing a type or meaning; making a field required | Publish `.vN` and `.vN+1` for at least one release and until all consumers have migrated. Keep the same `id` for both representations of the same fact. |
| gRPC (`proto/…/v1`) | New field; new RPC; new enum value that callers can treat as unknown | Reusing or renumbering a field; changing a field type; removing a field or RPC | New package `v2`. Removed fields and their numbers are declared `reserved`. Until tooling is adopted, compliance is checked in review. |
| Judge messages | New optional field | Any other change | Moves the message to the event envelope (§3), in a change with its own rollout plan |

**Dual-publication invariants.** Both versions represent the same fact and retain `source`, `id`, `subject`,
`time` and any known `correlationid`. Each full versioned `type` has its own payload representation and required
publication to its destination. Publication identity is distinct from event identity: the durable model must
uniquely identify each required destination/type publication without treating a shared event ID as a unique row.

- The state change, fact identity and all required publications commit atomically or all roll back. A payload
  validation or size failure for either version prevents that transaction from committing.
- Each publication has independent claim, status, acknowledgement and retry state. Success of v1 cannot mark v2
  delivered. Partial failure leaves the other publication durably retryable; retries and restarts preserve its
  identity, destination, type, key and stored bytes. A broker acknowledgement followed by a status-write failure
  can redeliver the publication; it cannot create a new fact.
- Replay retains event identity and representation content. Its delivery work is independently tracked without
  erasing original publication evidence or consumer deduplication history. Replay scheduling/storage is outside M0-10.
- Each consumer selects one supported version per effect, ignores other versions before recording processing,
  and retains durable effect deduplication history when switching versions. Switching must account for backlog
  and replay so no unprocessed facts are lost. Processing either representation prevents a second effect from
  its sibling. Unsupported versions must not poison that history.
- Both versions use the same aggregate key. Preserve ADR-0007's ordered publishing obligation for each aggregate
  and supported version across facts; retries of an earlier required publication must not let later facts bypass
  that obligation. Contracts needing sequence/revision metadata define it explicitly. Consumers still tolerate
  redelivery and out-of-order arrival; there is no total order across aggregates or topics. M1-13 determines the
  concrete claiming, ordering and failure-recovery implementation, including visibility of blocked work.

A migration records consumer owners, selected versions, backlog/replay verification and retirement evidence.
Retire the old version only after at least one release and all consumers have migrated.

A change to gateway routes or identity headers follows the REST rules. ADR-0007 already classifies the
`X-User-Premium-Until` header as NON-BREAKING.

### 5. Correlation ID

These are future obligations, aligned with the **proposed**, not accepted, M0-14 committed artifacts
`openspec/changes/observability-baseline/contracts/correlation.md` and `correlation-extension.schema.json` at
`feature/observability-baseline` commit `0b03e2369763b816e4d9862628a4e86032082b74`. Those files are not present on this
branch. This reconciliation neither approves M0-14 nor claims its runtime behavior is available here.

- Managed ingress supplies one normalized `X-Request-ID`; Go context carries it and gRPC metadata uses
  `x-request-id`. A usable value is exactly one lowercase 36-character UUID in `8-4-4-4-12` hexadecimal form.
  Missing, malformed or duplicate HTTP/RPC metadata creates one safe operation ID at ingress. Copy outgoing
  metadata and retain other keys while setting this key to one value. Verify behavior through the pinned proxy
  chain, including local replies, JWT header sanitation, deadlines and stream flushing.
- Correlation is diagnostic and never authorizes a caller or establishes business identity. A propagated operation
  ID alone does not prove an original HTTP request. Preserve known provenance in context; an RPC receiver without
  that knowledge states transport propagation with origin unasserted.
- Producers persist known originating request correlation as CloudEvents `correlationid`; consumers restore it
  into context. Scheduled events without an originating request omit it. Do not synthesize this attribute from
  the event ID or an AttemptID fallback. Logs carry safe correlation under M0-14 (NFR-O01).
- M0-14 proposes optional legacy judge JSON `correlation_id`, without a CloudEvents wrapper or schema migration.
  Absent, null, empty, malformed, duplicate, oversized or wrong-type diagnostic values are unusable without
  invalidating otherwise valid business fields. A canonical valid AttemptID can provide diagnostic fallback with
  source `legacy_attempt`; equality with AttemptID reconstructs that provenance even after serialization. This
  is never proof of originating HTTP identity. If neither value is valid, use safe broker coordinates without
  inventing authority. Preserve original stored bytes during relay inspection.
- Mixed old/new workers may drop correlation. M0-14 owns the old/new job and result compatibility matrix and
  fallback fixtures; full original-request propagation requires all participating components to upgrade.
  AttemptID fencing, business validation, Kafka keys and retry/offset behavior remain unchanged.

### 6. gRPC errors

- Services return canonical gRPC codes. The mapping follows the HTTP classes:

  | HTTP class | gRPC code |
  |---|---|
  | 400 | `InvalidArgument` |
  | 401 | `Unauthenticated` |
  | 403 | `PermissionDenied` |
  | 404 | `NotFound` |
  | 409 | `AlreadyExists` or `FailedPrecondition` |
  | 422 | `InvalidArgument` (field validation) |
  | 429 | `ResourceExhausted` |
  | 503 | `Unavailable` |
  | 504 | `DeadlineExceeded` |
  | Other server errors | `Internal` |

- This is a semantic guide, not an invertible mapping. Each RPC declares exact outcomes, including how callers
  distinguish `AlreadyExists` from `FailedPrecondition`, and maps them to registered HTTP codes where exposed.
- Messages carry no sensitive data.
- The caller translates the code into its own HTTP error. It never forwards the callee's message to the end user.
- Only `Unavailable` and `DeadlineExceeded` qualify for bounded retries within the caller's deadline, and only
  when the operation is read-only or its contract explicitly makes retry safe. These codes alone do not prove that
  an earlier attempt had no effect.

### 7. Where contracts live

| Interface | File | Created when |
|---|---|---|
| Events | `docs/architecture/contracts/events/<type>.json`: one JSON Schema of `data` per event type and version | The change that adds the event (first: M1-06) |
| REST | `docs/architecture/contracts/openapi/<service>.yaml`: OpenAPI 3.1 | Incrementally: a change that adds or changes endpoints of a service adds those endpoints. Existing endpoints are described when they are next changed. |
| gRPC | `proto/` (source of truth); generated Go in `pkg/pb/` | Unchanged |
| Index and rules | `docs/architecture/contracts/README.md` | This ADR |

Every contract change records its compatibility label, affected callers/consumers, rollout and verification
commands/results. New constraints, enum expansions and behavioral changes require consumer compatibility review;
a syntactically additive field is not sufficient evidence when it changes existing semantics.

| Contract | Required authoring details | Required verification in the owning change |
|---|---|---|
| REST OpenAPI 3.1 | Stable operation ID; method/path; media types; authentication scheme and trusted gateway boundary; authorization/ownership/entitlement checks; parameter location; field types, ranges, lengths, units and enum values; required vs omitted vs nullable; defaults; pagination bounds/order/cursor semantics; success/error HTTP status and registered business-code pairs; validation details; empty/non-JSON gateway errors and streams where applicable | Valid and invalid requests/responses; unauthenticated and unauthorized cases; actual handler status/code mapping including legacy exceptions; website fallback behavior; examples checked against the schema; router/gateway parity for exposure changes |
| Internal gRPC | Versioned service/RPC; caller authentication/trust and authorization inputs; protobuf types, units and presence; validation constraints; exact status outcomes and caller mappings; deadline budget and unavailable behavior; retry safety; unknown enum handling; reserved removed names/numbers | Proto compilation with established toolchain when changed; old/new caller compatibility review; validation, status, authorization, cancellation/deadline and safe-retry cases; no generated-code-only changes |
| Domain events | Trigger and transaction boundary; producer, intended consumers, topic, subject/key; full versioned type; JSON Schema dialect and schema identity; types, constraints, required fields, units, nullability; additive unknown-property policy; identity and correlation semantics; ordering/revision obligations; replay and migration plan | Envelope, key and byte limit checked separately from payload; synthetic valid/missing/mistyped/extra-field examples; unsupported versions; data minimization; transactional persistence, replay and effect deduplication; dual-publication scenarios below |

M1-06 must reconcile its envelope schema and each event contract with this finalized convention before contract
readiness is claimed. Use JSON Schema draft 2020-12 for new event schemas; payload schemas and readers permit
unknown optional properties for additive evolution. Define envelope validation separately from each versioned
`data` schema. An envelope schema must enforce the required attributes, identity/correlation formats and data
object; topic/key consistency and encoded byte size also require checks outside payload validation. `events/`
and `openapi/` are future locations, not existing contract coverage.

### 8. Acceptance and review scenarios

M0-10 is documentation-ready when ADR and index agree, current behavior is separated from future obligations,
all three findings have explicit resolutions, local links/examples pass checks, and the handoffs below have owners
by milestone. Record exact commands, results, skipped checks and blockers in the PR or final summary. Existing CI
(including OpenSpec validation) still applies. ADR acceptance requires independent human review and explicit
Orchestrator approval; documentation readiness does not imply runtime readiness.

The following are required acceptance scenarios for later owning changes, reviewed here as invariant walkthroughs:

| Scenario | Expected result | Evidence owner |
|---|---|---|
| HTTP legacy/new codes | Existing `50001` remains 400; a new `40405` explicitly maps to 404; no fallback assumption or incidental legacy correction | First code-adding change |
| Correlation compatibility | Old/new job and result combinations retain business behavior; unusable diagnostic metadata falls back safely; AttemptID fallback never asserts HTTP origin or bypasses stale-attempt checks | M0-14 |
| Atomic publications | Rollback or invalid/oversized v2 creates neither state change nor v1-only delivery work; commit creates both required publications | M1-13 and producer |
| Independent status / partial failure | v1 acknowledged and v2 failed leaves v1 published and v2 retryable; v2 failure is visible and cannot be hidden by shared event ID | M1-13 |
| Retry / restart | Restart resumes pending v2 with the same bytes and identity; acknowledgement/status-write failure may redeliver but never duplicates a durable consumer effect | M1-13 and consumer |
| Replay | Replaying either/both representations preserves event identity and original evidence; the same consumer effect is applied at most once | Producer/consumer; replay tooling when introduced |
| Version switching | After processing v1, switching to v2 and replaying does not repeat the effect; unprocessed backlog facts are still applied once | M1-06 fixtures and consumer |
| Unsupported version | Seeing v2 before a supported v1 records no effect/dedup marker; v1 can subsequently apply once | M1-06 fixtures and consumer |
| Aggregate ordering | Facts A then B with failed A-v2 cannot publish B-v2 ahead of A-v2; any permitted v1 progress preserves A-v1 before B-v1; consumers handle duplicate/late deliveries | M1-13 and producer/consumer |

M0-10 checks documentation and synthetic examples, not runtime fulfillment of these scenarios. No schema,
protobuf, API, outbox or correlation implementation is introduced by this ADR.

### Out of scope

- Idempotency keys for HTTP writes.
- Rate-limit response headers.
- Tooling to generate or check OpenAPI or protobuf compatibility.

A change that needs one of them proposes it.

## Trade-offs

- Keeping the existing envelope avoids rewriting every handler and the website. It is not a public standard, and the
  `errors` extension is AstraCode-specific.
- CloudEvents adds a few attributes per message, but makes deduplication, routing by type and tracing uniform for
  every consumer.
- One topic per producer keeps the topic count low, but consumers receive event types they skip. At AstraCode volumes
  this cost is negligible.
- Allowing BREAKING REST changes within v1 relies on the website and services being released together. This holds
  while the website is the only client; the rule changes when that stops being true.
- Without compatibility tooling, protobuf and schema rules depend on review discipline.

## Consequences

| Change | What it must do because of this ADR |
|---|---|
| M1-06 `add-notification-event-contract` | Reconciles its envelope schema and versioned event contracts with §§2–8; provides schemas, synthetic compatibility fixtures and consumer migration evidence requirements. |
| M1-13 `fix-outbox-relay-delivery` | Defines the durable publication model and verifies atomic creation, independent status, partial failure, restart, ordering and replay invariants; publishes with `subject` as key and preserves known `correlationid`. |
| M0-14 `observability-baseline` | Logs carry the correlation ID; services propagate `X-Request-ID` (§5). |
| First change that adds a business code | Ensures new registered codes follow rule 1.3 without changing an existing response status as a side effect. A separate change that corrects the existing `CodeInternalError` response from 400 to 500 must be labelled BREAKING and validate the website behavior in the same PR and release. |
| Every change touching an interface | Labels it BREAKING or NON-BREAKING by §4 and updates the contract files in §7. |

`docs/architecture/contracts/README.md` indexes the contracts and summarises these rules. ADR-0007 refers to this ADR
for envelope, versioning and compatibility.

## Contest handoffs and dependency roadmap

This is a handoff recommendation, not an edit to the Orchestrator-owned delivery plan. ADR-0007 remains Proposed.
[PRD Appendix A](../../product/prd.md#appendix-a--agreed-product-rules-temporary) already fixes solved descending,
penalty ascending (solve times plus five minutes per wrong attempt before acceptance), **no leaderboard freeze**,
Codeforces-style expected/actual-rank Elo with initial 1500, and rating eligibility/exclusions. Preserve those rules,
DSA-only visibility and registration rules. The questions below concern technical semantics or residual ambiguities,
not reopening those product choices.

| Handoff | Contract readiness prerequisite and output | Runtime readiness prerequisite / remaining decision |
|---|---|---|
| M0-12 | Confirm ADR-0007 ownership and dependency boundaries, including Submission → Contest admission and Contest → Problem reservation; record where subsequent technical decisions belong | Reconcile “finished (standings and ratings final)” with separate M2-01/M2-03 delivery: lifecycle milestones and notification/analytics triggers must be unambiguous |
| M1-06 | M0-10 reviewed conventions; reconcile envelope and event schemas, including judged-attempt context and Contest events, with §7; obtain producer/consumer review | Contracts do not imply producers exist; event triggers/finality require M0-12 and Contest lifecycle decisions |
| M1-13 | M0-12 boundaries plus M0-10 publication invariants; coordinate schema expectations with M1-06 | Shared relay before a second producer; durable identities, ordered publishing, independent recovery and failure visibility verified without weakening legacy judge delivery |
| M2-01 | M0-12 boundaries, M1-06 shared event contracts and agreed Contest semantics; review REST, admission/reservation RPCs and judged-event contracts together before consumers implement in parallel | Delivery-plan M1-03 and M1-10 dependencies plus M1-13 for domain-event delivery; owning migrations, gateway/auth checks and integration evidence |
| M2-02 | Stable M2-01 standings model and interfaces; specify snapshot/delta revision, reconnect/resume, gap recovery, authorization and freshness behavior; preserve no-freeze rule | M2-01 operational; consistent projection updates and single-replica SSE per ADR-0007 until M4-06; verify latency under M2-07 |
| M2-03 | Stable M2-01 finalization/eligibility input and M1-06 event semantics; specify exact Codeforces-style algorithm/version, rounding, tied-rank handling and deterministic fixtures within settled rating direction | M2-01 operational; atomic once-per-contest rating/history updates, job ownership and restart recovery; define correction/rejudge policy without silently rerating |

Before Contest contracts are declared ready, subsequent changes resolve admission-time authority/window boundaries,
check-to-write races, reservation/rescheduling failure recovery, late verdicts and attempt-aware rejudge corrections,
standings revision/finalization and rating input snapshots. Genuine remaining product ambiguities include equal
solved/penalty rank assignment, which verdict categories count as wrong attempts, and treatment of post-finalization
corrections. Confirm these through the owning product/spec review rather than inventing outcomes in M0-10.

Contract work can proceed in parallel after the shared lifecycle, admission and standings/finalization interfaces
are reviewed; runtime integration still follows delivery-plan dependencies. M2-07 additionally depends on M2-06
capacity work and M1-13 delivery recovery. M0-10 authorizes no subsequent milestone work or acceptance.

## M0-10 documentation verification (2026-12-06)

The following records verification of the Proposed revision. The acceptance record below supersedes its pending
architectural approval statement; implementation obligations and separate workstream approvals remain unchanged.

This revision resolves the correlation, legacy business-code and dual-publication review findings at the
convention level. Self-review covered §§1–8 against the contracts index, existing response helpers, protobuf
sources, judge structs and outbox entity/relay, plus the pinned M0-14 artifacts and PRD Appendix A. No runtime
behavior was changed; scenario rows in §8 remain implementation acceptance requirements, not executed tests.

Commands executed successfully from this branch:

```sh
git diff --check
OPENSPEC_TELEMETRY=0 openspec validate --all --strict --no-interactive
python3 envoy/generate.py --check
python3 envoy/tests/route_parity.py
POSTGRES_ENV_FILE=./environment/postgres.env.example REDIS_ENV_FILE=./environment/redis.env.example SERVICE_ENV_FILE=./environment/service.env.example GATEWAY_JWK_FILE=./envoy/symmetric.json docker compose config --quiet
```

Results: OpenSpec 11 passed, 0 failed (existing informational long-requirement notices); route parity 1 test passed;
generation, whitespace and Compose validation exited 0. An inline `python3` documentation check also passed:
16 local links/anchors resolved, the synthetic JSON envelope/UUID/subject-key/byte limit checked, Markdown tables
were rectangular, ADR/index identity and milestone terms agreed, all seven publication scenarios were present,
status remained Proposed, and the legacy 50001-to-400 mapping matched source. This checks the documented example,
not an M1-06 schema that does not yet exist here.

`make test-quick` and `make test` were not run: their wrapper writes local environment files and runs runtime
suites/dependency setup beyond this ADR-only change. Go/race/database integration, frontend build/tests, container
builds, live proxy/broker/replay/load tests and deployment checks were not executed locally. Existing repository CI
remains required; a push is not evidence that CI has passed. No services, native fixtures, shared resources,
M0-14 working files or Azure resources were accessed or changed. Human review and explicit Orchestrator acceptance
remain pending, as do the implementation evidence and technical decisions assigned in the roadmap.

### Acceptance record

The Orchestrator confirmed that independent technical review of `b7f4907352bb892798e12e93658dddeb305433a7` passed,
all three findings were resolved, and GitHub CI and OpenSpec CI were independently verified. The Orchestrator
approved these architectural decisions and authorized acceptance and completion of M0-10 subject to repository
human-review and merge requirements. [PR #85](https://github.com/nvawntien/astracode/pull/85) records integration
and final-commit verification evidence. Synchronization with `develop` at `8c377b0` introduced no documentation
conflicts; the reviewed architectural decisions and member work were preserved. Acceptance does not imply runtime
implementation, approval of M0-14, or completion of another milestone. Independent GitHub approval of the final
push and required CI checks remain merge gates; this record does not waive them.
