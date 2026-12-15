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
