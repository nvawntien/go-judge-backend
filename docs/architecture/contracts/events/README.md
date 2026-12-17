# M1-06 domain event contracts

**Gate 1 approved; contract-only Apply complete · NON-BREAKING.** Independent finalized-head review passed at `81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d`; the Orchestrator explicitly approved Gate 1 and authorized the 14 contract tasks, now reverified complete. D01–D06 and prior technical corrections are preserved. ADR-0014 remains Proposed; protocol acceptance and runtime readiness are separate gates.
The [permanent inventory](catalog.md#event-inventory)
describes producers, triggers, subjects and consumers.

- The [registry](registry.json) maps each full event type to its payload schema, producer, topic,
  source, subject field, correlation policy and event-side aggregate kind/ordering cohort. Concrete lane IDs remain M1-13-owned. The Kafka key is the subject. In particular, the
  Quiz event belongs to the Problem producer and uses `astracode.problem.events`.
- The [envelope schema](envelope.schema.json) validates the common CloudEvents attributes. A
  file named after an event type validates that version's `data` object.
- The [supported examples](examples.json) cover all fourteen event types. Failed pre-check examples
  identify the author, content and review cycle for both problems and quizzes.
- Each fixture declares `context.origin` as `request`, `scheduled` or `unknown`. Known
  `originatingRequestId` in request context must match the wire `correlationid`, a canonical
  lowercase 8-4-4-4-12 UUID. Omit the wire field when request correlation is unavailable or unverified.
  The event ID and AttemptID cannot establish request correlation. See
  [ADR-0005](../../adr/0005-api-and-event-conventions.md#5-correlation-id). The fixture fields
  `name`, `context`, `topic` and `key` sit outside the wire `event`.
- The [correlation fixtures](checks/correlation-fixtures.json) cover canonical and malformed UUIDs,
  empty or omitted values, and a judged submission without verified request origin.
- The [identity fixtures](checks/identity-fixtures.json) verify stable identity, skipping unsupported
  versions before recording processing, and switching versions with replay and backlog. The synthetic
  v2 representations exist only in these fixtures.

## Run the contract checks

Run from the repository root with Node.js 22.12+ and npm:

```sh
npm --prefix docs/architecture/contracts/events/checks ci --ignore-scripts
npm --prefix docs/architecture/contracts/events/checks test
```

This isolated tool uses Node's test runner, Ajv `8.18.0` in Draft 2020-12 mode and
`ajv-formats 3.0.1` with UUID and RFC 3339 date-time validation enabled. Its lockfile pins
transitive dependencies. No root or website dependencies are needed.

| Check | Expected result |
|---|---|
| Consumer compatibility | Validate registered source, broker topic, aggregate subject/key, envelope and required fields of known payloads. Accept new optional fields. Classify an unsupported version as skipped before interpreting its payload. |
| Producer contract | Enforce the registry's source, topic, subject/key and origin context. Reject undeclared envelope and payload fields, including email, free-text comments, tokens, source code and testcases. |
| Payload and format | Cover moderation outcomes and failed pre-checks for both content types, both reminder recipients, and entitlement grant/extension/revocation. Fail on missing or mistyped required fields, invalid UUIDs/dates, and invalid numeric IDs. |
| Wire value size | Measure actual raw UTF-8 Kafka bytes before decoding when `rawValue` is supplied. The object-only fixture path serializes compact JSON as a synthetic input; it does not establish original broker size. Test consumer acceptance at 65,536 bytes and rejection at 65,537 using a synthetic optional field and ASCII/multi-byte Unicode. Producers still reject that undeclared field. |
| Identity and dispatch | Preserve identity across versions. Skip unsupported versions with an empty processing history. After switching, suppress repeated effects and apply pending facts once. |

The draft uses the **65,536-byte limit** in accepted ADR-0005.
Object-only synthetic fixtures use safe integer Numbers; raw fixtures also cover the full positive int64 range. Integrations must preserve existing integer IDs without rounding.
The checks cover contract shape, origin metadata, routing and simulated consumer behavior. The
owning producer, relay and consumer changes verify durable effects during crash, restart, concurrent
delivery and version transitions.

## Review remediation

[Semantic handoffs](semantics.md) define lifecycle, revisions, reminder uniqueness and approved authorization/catch-up policies, with the detailed new protocol awaiting independent review. [KPI audit](analytics.md) maps every PRD KPI and identifies incomplete sources.
The inventory grew from 12 to 14 types: `contest.standings-finalized.v1` and `problem.review-pending.v1`.
Existing draft payloads gained judged applicability/completion/track, quiz track, reminder identity/revision/window,
and combined-finish rating evidence. These drafts have not been released; no deployed v1 is changed.

Numeric source identities are positive Go int64/PostgreSQL bigint, range 1..9223372036854775807, encoded as
canonical positive decimal JSON integer tokens matching `^[1-9][0-9]*$`. Signs, leading zeros, fractional tokens (including `1.0`), and exponents (including `1e0`) are rejected for declared numeric identities. Revision strings use the same positive range. Consumers must decode losslessly before validation
or routing (Go UseNumber/int64, or equivalent). Never first decode into JavaScript Number. The raw checker uses
JSON.parse source-aware revivers (Node >=22.12) to retain EVERY original numeric token, including fractions that round to safe integers, exact BigInt range checks for identities declared by the selected schema, and an integer surrogate for Ajv shape validation only. Routing uses the original exact value. Already unsafe Number fixture inputs fail closed.
Unknown optional numeric fields remain compatible and are not interpreted as identity; exact range guards apply to declared numeric identities.
Actual raw bytes include whitespace, escapes and multibyte UTF-8; malformed UTF-8 is rejected before parsing.
Producer raw inputs and consumer raw inputs both use this path. Compact fixture checks are explicitly separate.

Revision range checks likewise inspect only declared revision fields in the selected schema, never arbitrary
optional names ending in `_revision`. Unsupported types pass raw-size and envelope validation and are then
skipped before payload identity/revision interpretation. Object-only fixtures serialize a synthetic canonical
wire value and cannot establish what lexical form a previously decoded broker value had; raw integrations must
supply the original bytes. The two supported track identifiers are `dsa` and `beyond-leetcode`; `system-design`
is reserved/unsupported. Contest-scoped judged facts require DSA and paired contest/admission evidence.
The semantic handoff's all-type cohort table and the primary design table both cover all 14 registered types.


## Archive independence and owner handoffs

The [permanent inventory](catalog.md), registry, schemas, examples, semantics, [handoffs](handoffs.md) and KPI
audit do not depend on an active change folder. The suite compares the permanent inventory with all 14 registry
types. Its isolated archive test runs the full contract/policy suite before and after moving a synthetic change
into a synthetic archive, without modifying the real active change or invoking OpenSpec archive.
Product approvals do not assert protocol acceptance or future runtime correctness. The handoffs retain all
implementation, security, quota, Auth-isolation and managed-activation gates.
