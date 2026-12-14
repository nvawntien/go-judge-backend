# Rating interfaces — NON-BREAKING additions

Version: cf-classic-v1, exact Orchestrator-approved decisions in specs/elo-rating/spec.md.
No permanent proto/event schema changes. Use existing response status/code/msg/data,
errors, trusted gateway/session middleware and current public standings DTO unchanged.
All UUIDs canonical; every int64 identity/revision is a decimal string. Ratings,
deltas and eligible ranks are JSON integers; times are UTC RFC3339Nano.

## Read APIs for Codex3

- GET `/api/v1/contests/{contest_id}/ratings`: data
  `{contest_id,state:"pending",application:null}` while normal rating is not
  applied; state is independent of finalized standings. Applied response:
  `{contest_id,state:"applied",application:{rating_application_id,rating_input_id,
  standings_revision,snapshot_id,algorithm:"cf-classic-v1",applied_at,entries:[]}}`.
  Entry: `{user_id,eligible_rank,old_rating,new_rating,delta,rating_revision}`.
  Empty eligible pools return applied with an empty entries array, never pending.
  Entries are ordered by canonical user UUID, not public standings rank. Eligible
  ranks are recomputed within the pool; preserve existing public standings.
- GET `/api/v1/contest-ratings/users/{user_id}`: data
  `{user_id,rating,rating_revision,updated_at}`. A verified visible user with no
  history has rating1500, revision"0", updated_at:null. Auth-owned visibility is
  checked on every profile/history read. Missing owner adapter503; hidden or
  nonexistent account404. Do not treat an unavailable request as an unrated user.
- GET `/api/v1/contest-ratings/users/{user_id}/history?page=1&page_size=20`:
  data `{items,total,page,page_size}`; page_size1–100. Item:
  `{contest_id,rating_application_id,rating_input_id,standings_revision,algorithm,
  applied_at,change:{user_id,eligible_rank,old_rating,new_rating,delta,rating_revision}}`.
  Newest user rating revision first; count/page use one consistent read snapshot.
- Existing Admin corrections adds nullable `rating_application_id`; eligibility
  correction kind is `post_cutoff_eligibility`. Existing rating_input_id also links
  corrections recorded before rating application to the eventual application.
  No raw eligibility/account/flag evidence is exposed by public rating endpoints.

Unknown/missing actual schema or private dependencies returns503. No public write,
recompute, approve-correction or rerating endpoint exists. Codex1 owns shared gateway
registration; Codex3 owns website/profile integration. These are actual handlers,
not claims of deployed/gateway readiness.

## Owning eligibility contract for Codex9/Codex1

`RatingEligibilitySource.Snapshot(ctx, RatingEligibilityRequest)` receives
`ContestID, RatingInputID, SnapshotID, Cutoff, Participants[]` (complete sorted
canonical user candidates, derived only from frozen COMMITTED admissions).
Response `RatingEligibility{ID,ContestID,RatingInputID,SnapshotID,Cutoff,Complete,
FlagsAvailable,Participants[]}`. Every entry has `UserID,Known,Active,Suspended,
Disqualified,Flagged,Reason`. Complete guarantees authoritative account,
disqualification and available F-22 flag evidence associated with the exact frozen
cutoff, plus explicit capability availability; it cannot mean current guesses.
Unknown/partial entries or missing evidence keep application pending. Same request
identity is RatingInputID; owning snapshots must be immutable/recoverable for that
cutoff. Native adapters authenticate sources and preserve authority; no public body
or untrusted role can supply these fields. Admin/Moderator alone never excludes.
No new anti-cheat/disqualification subsystem is requested. Preserve current owners
of those capabilities; if unavailable, do not invent their implementation.

Creator ID and all verified scheduling actors are captured locally before Problem
reservation calls. Missing historical provenance prevents normal application.
Application persists creator/scheduler provenance with owning eligibility evidence,
frozen standings/snapshot/input identities, algorithm, filtered pool, old ratings,
user revisions and resulting changes. No metadata/account API is queried while
user rating rows are locked.

`Ratings.RecordEligibilityChange(ctx, contestID, EligibilityChange)` is an internal
application port, not an HTTP route or a second event pipeline. An authenticated
owning adapter supplies canonical change ID/user/source-snapshot ID, observed_at
and entry evidence. It creates durable, deduplicated pending correction work tied
to frozen standings/input and existing rating application when present. Conflicting
content under one source ID is retained separately. It never rerates/reopens.
Existing judged pipeline supplies rejudge corrections unchanged.

## Persistence and activation for Codex1/Codex2

Candidate: services/contest/candidate/rating-schema.sql, after owning Contest00001.
Tables: contest_user_ratings; one immutable contest_rating_applications row per
contest with unique application/input; immutable contest_rating_history with
unique(contest,user) and unique(user,user_revision). Existing Contest anchor plus
sorted PostgreSQL user row locks serialize overlap. Current ratings/history,
application and existing astracode.contest.finished.v1/shared Outbox commit together.
N=0 still produces one application and completion without user history; N=1 records
one zero-delta history. Lost responses recover one application before fresh lookup.

Codex1 retains official migration version/allocation/schema activation and native
registration; published00001 and runtime DDL stay unchanged. No self-allocated
migration version, new service, scheduler, lock service, Redis rank store or bus.
Runtime reuses its existing lifecycle ticker. Rating processing is composed only
with an actual eligibility provider; startup read-checks table readiness when that
provider is supplied. CLI provides none; no normal rating capability is claimed.
Profile/history additionally require actual RatingProfileVisibility.Visible(ctx,id)
from Auth ownership. No new env variables or deployment machinery. Codex2 applies
the coordinated migration before enabling the existing image/native composition.

## Fair pending traversal — RATING-R01

The existing lifecycle ticker uses an application-owned `(FinalizedAt,ContestID)`
keyset cursor and queries at most20pending applications per step. It advances after
every actual attempt, including unavailable eligibility, and resets only after a
successful empty page. Query failure preserves the cursor. Previously unavailable
contests remain pending and are retried in the next sweep; restart simply begins
at the start, with existing transactional once-per-contest guards unchanged.
Each rating step has a30-second processing budget and a2-second query deadline;
cancellation stops before the next candidate. The cursor is in memory only.
Static failure categories use the existing sanitized/rate-limited logger, never
raw account evidence, snapshot bodies or transport errors. This is an internal Go
query/loop correction; no public DTO, native schema, migration, env or registration
changes are introduced by R01.

## Conditional release disqualification evidence

Orchestrator decision1297644592914 authorizes only NEW management-created contests
to carry an explicit release-policy declaration. Existing create retries MUST NOT
backfill it. Candidate policy ID: `unsupported-disqualification-release-v1`.

NON-BREAKING for deployed public APIs/events; BREAKING semantic requirement for the
unpromoted private eligibility candidate: a complete nonempty-candidate eligibility
response must include `Disqualifications` proof, not just false per-user booleans.
Codex9/Codex1 coordinate this field before native generation/activation. The existing
RatingEligibilitySource.Snapshot interface is preserved.

Proof `RatingDisqualificationEvidence` contains `ID`, `Scope` (the exact existing
RatingEligibilityRequest with canonical full participants), `Complete`, `Capability`
(`not-implemented` or actual `available`), `Policy`, `DeclaredAt` and explicit
`DisqualifiedUserIDs` array. Nil/missing proof, unknown capability, partial evidence
or failed lookup keeps application pending. Available-capability evidence must
explicitly identify its affected subset and match eligibility entry flags.

Contest-owned source candidate:
`NewDisqualifications(store, capabilitySource).Snapshot(ctx, caller, request)`.
The explicit capability source must resolve the exact cutoff/request; nil/unknown,
lookup error and `available` never fall back to the release empty-set policy.
This source only implements the intentionally unsupported capability proof; an
introduced capability uses its real owning authority. No fallback is registered
by runtime, and no provider is activated in CLI. The caller label is an additional
private method check, not an authentication credential. Codex1 retains native ACL.

The source validates finalized scope/committed candidate set on Contest's owning
immutable evidence and requires the creation-time declaration before the cutoff.
It deterministically derives identical proof ID/content from canonical scope and
immutable declaration; no second snapshot store/table or event pipeline is added.
Normal application persists the proof with other eligibility evidence and rejects
unsupported-policy proof for historical contests. Empty candidate pools contain no
per-user disqualification determination and retain the approved durable no-op rule.
Historical Auth and applicable F22 evidence are never replaced by this policy.

The concrete caller label is `contest-rating-eligibility`; it is never a public
header/credential. `DisqualificationCapabilitySource.Capability(ctx,request)` is a
required explicit owning cutoff/capability decision. Runtime does not register a
constant/fixture provider automatically. New metadata carries a conditional
DisqualificationPolicy{Policy,RecordedAt}, written by Management.Create at primary
CreatedAt; existing create recovery never fills a missing declaration. The native
owner must replace the unsupported source when an actual capability is introduced.

The exact eligibility response field is
`RatingEligibility.Disqualifications *RatingDisqualificationEvidence`. A nonempty
candidate response without complete canonical proof stays unavailable even if its
per-user false booleans and Known fields are filled. Available-capability subset
must match each entry's Disqualified value. Unsupported proof must exactly match
the owning declaration and deterministic scope/body/ID. Repeated empty arrays must
be mapped explicitly from a positively complete supported policy response, never
from missing/failed native data. Scope/candidate slices are cloned at private
adapter boundaries so an adapter cannot rewrite the protected canonical pool.
The existing capture validation is reused for both rating and evidence; no second
admission/standings implementation or Submission snapshot store is introduced.

## Composite eligibility provider (private candidate, NON-BREAKING public)

`NewEligibilityProvider(accounts, disqualifications, capabilities, flags)` implements
existing RatingEligibilitySource; no new wire/proto or public route is introduced.
Auth account evidence maps the owning account-only response: ID, exact Request,
CoverageStartedAt, AccountsComplete and complete AccountProof rows (UserID, Known,
Present, Active, Suspended, Revision, EffectiveAt). AccountsComplete never means
full eligibility Complete. Missing historical coverage, unknown users or malformed
revision/time evidence keep application pending; current account lookup is invalid.

Disqualification capability and F22 evidence require an explicit complete, immutable
scoped declaration with ID, exact Scope, capability, policy, CoverageStartedAt and
optional exclusive CoverageEndedAt. These boundaries are authoritative deployment/
owning evidence, not client timestamps or inference from service absence. The
cutoff must be covered. Unsupported disqualification additionally requires the
reviewed Contest creation declaration/proof. Introduced/failed/unknown capability
never falls back. F22 explicitly not implemented requires an explicit empty subset;
available capability requires the owning complete flagged subset. No new anti-cheat
or disqualification authority is created here. Native owners provide authenticated
adapters and immutable declaration recovery; runtime does not activate fixtures.

Every component must bind the same ContestID, RatingInputID, Submission SnapshotID,
cutoff and complete canonical participant set. Duplicate/missing/foreign members,
nil subsets, dependency errors and partial results leave rating pending. A complete
composite retains all typed source evidence in private immutable application JSON;
its deterministic identity includes canonical provenance and rows. No private
account evidence is exposed in public rating DTOs or logs. Existing once-per-contest
application, formula, history, locking and publication are unchanged.

## Local integration (NON-BREAKING)

Auth Goose 4 enrolls account history from its actual transaction boundary.
The dedicated RatingAccounts RPC grants only Contest access over verified mTLS.
Visibility is current. Historical snapshots bind the complete canonical request
and return account-only evidence. A separately credentialed Auth reader owns
these reads and snapshot insertions. The local Contest release explicitly
declares disqualification and F22 unimplemented from profile enrollment until
withdrawn. No unknown capability or missing historical interval permits rating.

## Standard release (NON-BREAKING)

The owner approved deferring F-22 for newly created contests while unimplemented
on 2026-12-14. Issue 129 decision 7644592914 covers disciplinary evidence.
Only the exact pair CONTEST_F22_POLICY=unsupported-f22-release-v1 and
CONTEST_DQ_POLICY=unsupported-disqualification-release-v1, with explicit
CONTEST_POLICY_START and CONTEST_POLICY_END UTC boundaries and a private
CONTEST_RATING_AUTH_ADDRESS, selects this release. Deployment owns those
immutable boundaries. Record a fingerprint of both policies and the interval
at creation, never on retry or edit. Both creation and snapshot cutoff must be
inside the same half-open interval. A changed policy, introduced capability,
historical gap or failed authority cannot become an empty set. Remove the
unsupported selection before introducing either capability. Unconfigured
standings remain independently available.
