# Notification persistence and native ports — draft

Read [design](design.md), [contract index](../contracts/notification/README.md) and the permanent
[event handoffs](../contracts/events/handoffs.md) first. This is a design, not SQL or
runtime skeleton. Only `notification_db` is accessible to Notification. Cross-service identifiers have no SQL FK.

## Proposed owning schema

All UUIDs are native PostgreSQL UUID; time is `timestamptz` UTC. External positive int64 revisions use `bigint`
with `>0` checks; frontend wire revisions use canonical decimal strings. Unknown optional event numbers remain
unparsed. User identity is UUID (actual Auth model); Problem ID is signed positive int64; Quiz ID is UUID.

| Table / entity | Key, fields and invariant | Query/index and owner |
|---|---|---|
| event_receipts | PK `(source,event_id)`; selected type, subject, known-field digest, occurred/received times. No raw event/body. Unsupported/malformed events never enter successful receipts | Source/event exact lookup. T02 base; T05/T10 transactional use |
| effect_receipts | PK `(source,event_id,recipient_id,effect_kind)`; FK event receipt; immutable target UUID/effect reference | Atomic with actual effect/obligation, never a marker committed alone. T02 |
| recipient_state | PK recipient UUID, monotonic version `bigint>=0`; no email/name/profile | Row lock before changes; version increments only on actual visible change. T01/T04 |
| inbox_items | PK UUID; recipient UUID, kind enum, safe typed references, occurred_at/created_at, nullable first read_at; generic effect_key UNIQUE; nullable fact-effect, digest-recipient or unique delivery_id FK with exactly-one-origin check | `(recipient_id,created_at DESC,id DESC)` and unread partial index `(recipient_id,kind) WHERE read_at IS NULL`. T04 schema frozen in T01 |
| channel_deliveries | PK UUID; channel, logical key, source alias, recipient, reminder UUID/contest UUID/revision/start/trigger/expiry, state, next_eligible_at, retry budget, current fence/owner/lease | UNIQUE `(contest_id,schedule_revision,recipient_id,reminder_kind,channel)`; eligible pending partial index `(next_eligible_at,id)`. T01 schema, T09/T10 behaviors |
| reminder_fact_aliases | PK `(source,event_id,channel)`; FK event receipt and delivery; durable logical tuple consistency checks | Distinct fact IDs for same logical tuple map to one channel effect, not permission to send twice. T10 |
| delivery_attempts | PK attempt UUID; FK delivery, ordinal UNIQUE per delivery, immutable worker fence/binding/predecessor, authorization decision/revision/grant/deadlines, launch intent and outcome reference | One live claimed generation per delivery via locked row/CAS; no grant transferred between fences. T09/T10 |
| attempt_evidence | PK evidence UUID; FK attempt, decision revision/authorized identity, channel-specific bounded outcome/evidence reference/time, append-only | Unique assessment revision; immutable terminal outcomes, safe idempotent report queue indexed by pending next time. No raw SMTP errors. T09/T10 |
| digest_batches | PK local date + digest kind; due/cutoff, Problem snapshot/counts and Auth directory snapshot, status/scan position; no counts on failed lookup | One durable daily batch. Successful snapshots immutable. T06 |
| digest_recipients | PK `(batch_date,recipient_id)`; batch FK, effect/inbox ref/status | Resume paged fanout with unique daily recipient effect; never duplicate on partial restart. T06 |
| transport_dispositions | PK topic/partition/offset; SHA256 of raw value, bounded reason, safe known source/type, seen_at | Sanitized supported-rejected/unsupported/completed transport disposition; no business dedup for skipped/rejected facts, no raw value/address. Foundation F04 |

Safe references use a discriminated, validated shape, not arbitrary JSON: moderation has content_kind,
content_id text, review_id, decision_id/category when applicable; reminder has contest_id/start/revision;
digest has counts and local date. The API exports the existing string subject rather than coercing event content_id. No titles, statements, premium snippets, comments, diagnostics or URLs from
events. Frontend builds allowlisted internal links. Notification cannot authorize a Problem detail read.

## Transactions, read state and concurrency

T04 `InsertInboxOnce`/`MarkRead` lock recipient_state, mutate only the caller's rows, increment version only
when a row actually changes, and commit together. Counts are computed from indexed unread rows with the same
role visibility predicate as list/read; no denormalized unread counter to drift. Read-only list/count use one REPEATABLE READ snapshot for rows/count/version. MarkRead uses a READ COMMITTED owning transaction that first locks recipient_state, observes latest committed state after the wait, applies only a first read transition, then reads current version/count under that lock. Its response is current at that snapshot, not necessarily at browser arrival; every visible writer uses the same lock discipline. The first successful mark-read time is retained on every retry, but its returned version/unread_count are the CURRENT coherent locked snapshot, not frozen at the first read version. A duplicate read does not itself increment version; other inserts/reads can advance it. List returns unread_count with page/total/version in the same snapshot; the separate count endpoint remains.
Cross-recipient writes order locks by recipient UUID; digest fanout uses one recipient transaction at a time.

T05 event receipt, effect receipt and inbox commit together. Recheck uniqueness after lock/insert conflict;
duplicate receipt with conflicting canonical known fields cannot overwrite old effects. Out-of-order distinct
decision facts remain separately visible historical outcomes, not stale aggregate replacement.

T10 consumes a reminder into independent channel obligations and aliases, then commits; this is not yet an
inbox delivery. In-app execution requires its own valid grant and commits unique inbox row + winning attempt
EFFECT_COMMITTED outcome in one transaction. A receipt cannot prematurely mark an unfinished channel complete.
No network/RPC is performed inside an effect transaction.

Claims use owning row locks/SKIP LOCKED and a monotonically increasing fence with owner UUID. Every mutation
uses expected delivery/attempt/generation CAS. Lease takeover only applies to conclusively unstarted work;
expired lease on MAY_HAVE_STARTED never permits another send. Durable outcome/evidence is written before
reporting to Contest. Late conflicting evidence is visible and reconciled under the current owner, not discarded
as permission to retry. Same-ID Resolve can continue read-only after expiry.

In-app primary recovery waits for or fences the old transaction before deciding absence. DB timeout keeps
RECOVERING; only proven rollback plus authoritative absence yields EFFECT_NOT_COMMITTED. Email uncertainty
is terminal for automatic resend, independent from local in-app recovery. See ADR-0014 for the authoritative
state matrix; this design does not replace it.

## Application interfaces frozen at F-READY

Conceptual Go signatures below are a contract draft, not compilable service code. Use native UUID/int64/time
types and context, domain errors and typed enums. A `Tx` is Notification-owned and never passed across services.

| Port | Responsibility / conceptual methods | Implementation owner |
|---|---|---|
| InboxStore | `ListOwned(actor, page, limit) -> Page+UnreadCount+Version`, `CountUnread(actor) -> Count+Version`, `MarkReadOwned(actor,id) -> FirstReadAt+CurrentUnreadCount+CurrentVersion` | A / T04 |
| EffectUnitOfWork | `ApplyFactOnce(fact, typedEffect) -> ExistingOrCommitted`; atomic receipt/effect/inbox or channel obligation, no callback with network access | Foundation T02; B/E use it |
| RevisionReader / ChangeHub | `Snapshot(actor)`, `WatchVersion(actor, cancellation)`; bounded latest-only signal, durable DB authority | C / T07 |
| ReviewCountsReader | `Snapshot(ctx, requestID, dueDate) -> CountsSnapshot` using Problem RPC; unavailable differs from zero | B / T06 |
| DigestRecipientDirectory | `Begin/ListSnapshot(ctx,snapshotID,pageToken) -> IDs+next`; immutable generation and expiry, no addresses | B client, Auth server coordinated I02 |
| EmailRecipientResolver | `ResolveCurrent(ctx,userUUID) -> Eligible(address in memory) / Ineligible / TemporaryFailure` | D client; Auth server I02 |
| DeliveryStore | `Claim`, `RenewCAS`, `StoreDecisionCAS`, `BeginLaunchCAS`, `RecordOutcomeCAS`, `RecoverPrimary`, `ScheduleKnownSafeRetry` | D / T09, shared contract with E |
| ReminderAuthority | typed Authorize/Resolve/RecordOutcome with full binding, decision revisions and immutable evidence | E / T10; Contest server M2-01 |
| InAppExecutor | `CommitAuthorized(ctx, binding, grant, fence, cutoff) -> Committed / ProvenNoEffect / Recovering` | E coordinates A store, central transaction adapter |
| MailTransport | `SendBounded(ctx, oneLaunch, transientMessage) -> Accepted / KnownTransientNoAcceptance / KnownPermanentNoAcceptance / Indeterminate` plus joined cleanup | T08 mechanics; D controller only |
| Clock / DeadlineBarrier | authoritative UTC and monotonic remaining budget/skew health; deny unknown clock bound | T03 doubles; T10/T13 measured runtime proof |

The frozen DeliveryStore is a composition of nonoverlapping adapters: D owns claim/launch/email-outcome CAS, E owns authorization-decision/alias/in-app commit CAS, with shared transaction/lock helpers in foundation. Each uses the same delivery/attempt fence, not duplicate claim protocols. Digest effects use local daily-job keys and their own recipient FK, never fabricated Kafka facts.

No member changes a frozen shared signature, enum, migration or generated file ad hoc. Raise a contract gap
with a failing example to the integration owner; update draft/delta and obtain required owner review first.

## Proposed package map

```text
services/notification/
  go.mod; config/config.yaml; migrations/00001_initial_schema.sql   # foundation only
  cmd/server/{main.go,wire.go,wire_gen.go}                         # central wiring
  cmd/smtp-attempt/                                              # D, trusted controller helper
  internal/domain/{entity,errors.go}
  internal/application/port/{inbound,outbound}                    # frozen foundation contracts
  internal/application/usecase/{inbox,moderation,digest,realtime,delivery,reminder}
  internal/adapter/inbound/{http,kafka}
  internal/adapter/outbound/{persistence/postgres,auth,problem,contest,mail,stream}
  internal/container/providers.go                                # central only
  internal/testkit/                                              # foundation, shared synthetic fixtures
pkg/mailtransport/                                               # separate transport refactor
website/src/features/notifications/{api.ts,types.ts,Inbox.tsx,stream.ts}
```

Feature repository files mirror use-case names; directory ownership alone never permits editing another slice's
file. T01 owns initial SQL; later SQL versions are centrally allocated after the migration directory is frozen,
never renumbered concurrently. No runtime skeleton, SQL migration or generated file is created in Propose.

## Migration, retention and privacy

Use official Goose v3.30.0 and schema check at startup before HTTP/workers, with separate migration/runtime
roles per ADR-0011. Transactional initial schema includes all reviewed common constraints so members do not
race over migration 00002. Rollout is additive/disabled first. Preserve dedup/accepted/indeterminate tombstones
through the full event replay/recovery lifetime. No purge job or retention duration is invented; policy approval
and measured storage limits precede deletion. An expired reminder is not deletable dedup evidence.

Transient addresses/bodies are never persisted, cached or logged, including IPC/error/trace dumps. Service
databases have no FK to Auth/Problem/Contest. Audit logs contain bounded actions/categories and safe evidence
references, not moderation comments. Review account-deletion/retention duties with the privacy owner before a
purge feature; no cross-service erase workflow is assumed here.

Auth directory snapshots require an Auth-owned, centrally allocated Goose migration/version and least-privilege review in I02; Notification never stores or reads Auth snapshot tables. Problem count-snapshot persistence/migration stays M1-07-owned. Freeze those server-side durability/expiry contracts with their owners before live digest readiness. No new owning migration is executed in Propose.

## Focused concurrency and protocol contracts

Frontend maintains a numeric decimal-string version high-watermark per credential/actor scope. Accept only
responses belonging to the current scope with version >= watermark; lower/stale responses cannot regress rows,
count or version. Clear/cancel state on logout, role/credential change and user switch. First read_at remains
immutable even when a later retry returns a newer version/count due to intervening mutations. Never blindly
subtract unread counts per request. Equal-version contradictions are visible contract errors, not guessed merges.

Foundation owns a per-topic/partition/claim-generation frontier. Default processing is serial within each
partition, bounded parallel across partitions. If concurrency is added, maintain observed ordered records and
advance only the longest prefix with durable dispositions. Kafka offsets can have numeric gaps; do not wait
for an unobserved compacted offset or skip an observed unresolved record. Sarama MarkMessage(offset N) implies
N+1 for earlier records too: feature adapters never call it directly on later completion. Old claim generations
cannot commit; rebalance cancels/joins work and durable receipts make new-owner replay safe. Supported effect
and transport disposition commit atomically. Unsupported/malformed safe disposition can advance the prefix
without creating successful fact/effect dedup markers; DB failure cannot advance it. Replaying a prior unsupported
transport record after version selection is not blocked by that diagnostic record.

Shared ReminderAttemptState DTO contains complete echoed decision binding, optional immutable grant and any
committed ReminderOutcomeEvidence. Resolve returns stored outcome even after grant expiry; reporting returns
that same state, never bare ACK. Outcome evidence binds attempt/delivery/fence/channel/grant/evidence identity,
Notification recorded time, Contest committed time and independent positive outcome_revision. Compare decision
and outcome revisions in their own namespaces; no stale reply replaces terminal/immutable evidence. Unknown,
missing/mismatching binding, conflicting evidence or transport uncertainty permits only bounded same-ID recovery,
not a replacement attempt. A missing outcome on a read does not prove an in-flight report cannot commit.
