## Context

Follow docs/codebase/ARCHITECTURE.md,DATA.md,FLOWS.md and ADR0011: Auth alone owns auth_db; Goose alone promotes owning schema. Existing verification calls UserRepository.UpdateUser; admin suspension/unsuspension uses the same method; registration may DELETE after failed mail. No historical activation/suspension source exists. Current users.updated_at and membership_audit do not reconstruct lifecycle history.

## Goals / Non-Goals

Goals: atomic observed history including deletion,explicit baseline boundary,deterministic revisions,coherent cutoff resolution,exact immutable request recovery and privacy.
Non-goals: historical backfill before enrollment,generic audit platform,full RatingEligibility without owner evidence,new anti-cheat subsystem,public APIs,new current-visibility implementation or activation.

## Decisions

NON-BREAKING internal candidate interface in contracts.md. Candidate four tables: singleton coverage start; per-account revision head; append-only facts; immutable bound account snapshots. No official version allocated here; Codex1 coordinates AFTER reserved Auth00003. Existing migrations and expected Auth version remain unchanged.

Enrollment acquires users write exclusion and seeds existing accounts with baseline revision1 at ONE actual clock_timestamp,then installs owning triggers in the same migration transaction. Enrollment fails atomically on NULL source booleans rather than fabricating facts;the capture trigger rejects later NULL states. Runtime INSERT/changed active/suspended UPDATE/DELETE records states via security-definer trigger,with per-account head upsert serializing revisions. Effective time comes from DB clock,clamped to prior effective time/enrollment on clock reversal; revision orders ties. Unchanged profile/entitlement writes create no fact. DELETE leaves present=false/inactive tombstone; identity changes/TRUNCATE are rejected so journal cannot silently lose coverage. Facts,snapshots and coverage are append-only. Runtime cannot write heads/facts/coverage directly; named grants/private pool require Codex1 acceptance before promotion.

The account component validates/canonicalizes full binding and participant set without mutating caller slices. A repository transaction uses the bounded writer barrier followed by a fresh whole-set latest-fact query at cutoff. It stores original request and account evidence atomically under unique RatingInputID. Retry recovers original bytes; changed bindings conflict,including changed participant set. Concurrent insertion loses to the existing immutable record and reloads it; no current-state replacement. Future cutoff is rejected against actual DB time. Missing tables/grants/source failures sanitize to unavailable. No runtime DDL or migration happens in constructors/requests.

A single transaction-local advisory barrier closes the in-flight-writer race: triggers take its shared side before DB timestamp/journal capture; new snapshots try its exclusive side and return unavailable if a writer is active. A READ COMMITTED whole-set SELECT runs AFTER the barrier,so prior committed writers are visible and later journal capture waits. Transaction-local statement/idle timeouts bound observer failure; no session lock,writer service,waiting loop or new retry mechanism. This deliberately replaces a naive RR snapshot taken before waiting,which could omit an in-flight prior writer.

The history represents effective DB mutation observations atomically committed with each state write; it does not claim to reconstruct unknown pre-enrollment or cross-service commit chronology. Coverage before enrollment is false even if an account's current state or creation timestamp is known. After coverage,absence of a fact proves the account was absent at cutoff; deletion is known ineligible. Roles never exclude. Full RatingEligibility Complete requires owning disqualification capability proof and applicable explicit F22 evidence separately; this store emits no FlagsAvailable/default disqualification assertion.

## Risks / Trade-offs

Promotion/correct named grants/trigger enrollment are required → candidate stays unregistered until coordinated. Pre-enrollment contests cannot obtain invented history → keep pending. The original coherent account observation remains bound on retry; later authoritative corrections are handled by existing Contest correction policy,never rewritten snapshots. Large manifests/source failures may exhaust two-second budget → unavailable,never partial promotion. Stored proof contains private lifecycle evidence → private owning port only,no public response/logs.

## Documentation impact

contracts.md and Issue129 record exact input/output,coverage semantics,migration order/grants and activation prerequisites. No canonical specs edited.
