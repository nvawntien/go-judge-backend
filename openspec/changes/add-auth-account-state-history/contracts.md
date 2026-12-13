# Auth rating account evidence — NON-BREAKING candidate

Input reuses the COMPLETE PR156 RatingEligibilitySource binding:
`ContestID, RatingInputID, SnapshotID, Cutoff, Participants []string`.
UUIDs canonical/nonzero; complete participant set sorted/deduplicated by validation
(duplicate IDs are invalid; reordered identical sets replay). Cutoff normalized to
UTC without discarding nanoseconds. Same RatingInputID with different ANY binding
conflicts. A DB-authoritative future cutoff is invalid.

`postgres.NewRatingAccountSnapshotStore(db)` →
`user.NewRatingAccountSnapshots(store).Snapshot(ctx,request)` returns an
immutable Auth `AccountEvidence{ID,Request,CoverageStartedAt,AccountsComplete,Accounts}`.
Each account: `UserID,Known,Present,Active,Suspended,Revision,EffectiveAt`.
Revisions serialize as decimal strings in persisted evidence. No role,email,name,
password,token,free text or capability guess. This is PRIVATE account evidence,
not a replacement full RatingEligibility or a public profile DTO.

Before actual observed enrollment: AccountsComplete=false,each Known=false.
At/after boundary: choose latest effective_at<=cutoff with revision tie ordering.
No prior fact means known absent; deletion means known absent/inactive. Existing
accounts' baseline fact applies only from actual enrollment,never created_at.
New account activation after cutoff leaves its earlier inactive/absent state.

The original request and response are stored once atomically. Successful/lost-reply
retries recover original evidence ID/binding/content through later account changes.
Never silently build a new current-state snapshot for a persisted request.
Source failures are unavailable,not invisible/known. All calls honor earlier caller
or two-second source budget. One whole-set owning observation after the bounded writer barrier covers the full set. Active writer contention is unavailable,never partial evidence.
No current users-table fallback and no cross-service SQL.

Codex5's new-contest disqualification capability=not-implemented proof remains
Contest-owned and exact-bound; historical/failed/unknown lookup cannot become an
empty set. Explicit applicable F22 capability/evidence remains its owner. Central
integration maps this ACCOUNT proof with those real sources to existing PR156
RatingEligibilitySource; absent evidence keeps full rating pending. Account-only
AccountsComplete never authorizes full RatingEligibility.Complete.

Candidate schema is outside active migrations. Codex1 coordinates actual version
AFTER reserved Directory Auth00003,named trigger-owner/runtime/private grants,
Goose-before-start and verified private native registration. Public Auth runtime
may mutate users only; journal function owner appends heads/facts. Private snapshot
role requires SELECT coverage/facts/snapshots and INSERT snapshots only. No direct
fact/head/coverage writes,no trigger disable/TRUNCATE authority,no activation here.
No new environment names,secret refs,services,queues,schedulers,providers or public
routes. Codex2 deploys only after accepted schema/composition; no cloud action.

Snapshot persistence needs a dedicated private role/pool with narrowly scoped INSERT
on snapshots. Never turn the existing Email recipient read-only pool into a writer.
Statement/idle transaction caps preserve stricter role defaults and caller bounds.
