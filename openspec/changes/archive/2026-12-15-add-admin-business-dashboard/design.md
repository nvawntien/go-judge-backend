## Context

Auth already supplies retained signup and first qualifying checkout observations. The dashboard uses issue 158 and the analytics contract for UTC calendar boundaries, account creation cohorts, exact day seven activity and checkout attribution.

## Decisions

Each owning service validates administrator claims, performs bounded reads on its own database and returns aggregates only. Reports use a half-open interval capped at the current instant. Discard stale requests on account or interval changes. Keep unavailable measurements separate from measured zero. No client-side join of identifiable user histories.

## Risks

Receipt coverage and first-verification history differ between sources. Display retained coverage explicitly. Cohort intersections require authoritative internal contracts and verified completeness before displaying rates.

## Owner reads

The Submission denominator includes pending and Contest receipts. Count rows by creation time, never join attempts. Null tracks are unclassified, including legacy records. Problem measures completed reviews by decision time and includes requested changes. Each failed review counts once within the month, excluding infrastructure outcomes. Failure alone does not prove broken content. Quiz attempts retain their original track. All owner intervals are independent and these cards do not claim a common snapshot.

## NON-BREAKING first verification source

Use the existing astracode.auth.user-verified.v1 account lifecycle event only on successful token verification. Record the transition and outbox fact atomically with primary time and the user ID alone. Lock the inactive account and update only activation fields. Concurrent profile, password, role and suspension changes survive. Benchmark activation and administrative edits do not verify an address. Count the first recorded verification per account in UTC weeks, disclose partial source coverage and never infer history from active status.

## NON-BREAKING activity projection

Analytics consumes the existing Submission, Problem, Contest, Learning and Auth topics from the earliest retained positions. Only approved event types contribute activity. Deduplicate source and event ID, then count each submission or quiz attempt once, each contest registration and learning node once per account. Rejudging preserves the original submission day. UTC calendar day, Monday week and month are clipped to the requested period. Return aggregate observations, never member or submission identities. Missing producer coverage does not establish an empty cohort. Preserve the owner receipt denominator for acceptance including pending submissions.

## NON-BREAKING observed cohorts

Consume the existing Auth entitlement-changed contract. Persist only the grant identity, user and time needed for the aggregate. Extend the administrator activity response with aggregate counts for conversion and mature signup cohorts. The selected month bounds signups and active users. Later activity may finish a signup window across a month boundary. Display unavailable rates for zero denominators and label the first retained grant rather than claiming lifetime history.

## NON-BREAKING signup source

Auth 8 adds the catalogued user-registered.v1 mapping on the existing account lane after draining earlier mappings. Enable only with Follow and Premium notices. Save the hashed verification token before committing an inactive public registration. Mail is sent only after the account and registration fact commit. An unsuccessful write discards the undistributed token with the existing TTL as fallback. This avoids publishing a registration before a cache failure that would compensate account creation. Benchmark and staff creation stay outside this producer.
