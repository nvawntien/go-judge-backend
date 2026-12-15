# progress.md — add-auth-account-state-history

## Verified state
- Candidate branch codex9/auth-account-state-history from current visibility6c523e4f (PR165),now merged actual developa118f50a/private112 without conflicts. Existing Auth/migrations/expected versions/User/Membership/JWT/router/private registration untouched.
- Source unit/race/vet PASS. Full integrated make test PASS: Go/unit/vet/race,859website/44files,typecheck/build,contracts/lifecycle,Compose,strict34/34. Log auth-history-integrated-full.log.
- ACTUAL disposable Auth SQL PASS: bootstrap TestAuthAccountHistoryPrepareFixture0.01s and TestAuthAccountStateHistoryPostgres0.05s/no skips. Owning Goose00001/00002 unchanged;candidate Up applied ONLY in one fixture transaction,not promoted00004. Existing retained-data down guard PASS;container removed/suite-label absence verified.

## Last session
- Implemented private account-only proof bound to full canonical ContestID/RatingInputID/Submission SnapshotID/nanosecond cutoff/participant set;immutable response+ID recovered after changes,changed binding conflicts. One parameterized UUID-array whole-set query avoids independent batches and scalar parameter limits.
- Candidate journal:actual enrollment baseline at DB clock under users write exclusion;atomic INSERT/active-suspended UPDATE/DELETE,tombstones,per-account revision ties. Unknown NULL legacy state blocks enrollment;later NULL rejected,never fabricated known. No backdating from created_at.
- Single transaction-local writer-shared/observer-exclusive PG barrier closes in-flight mutation race;busy returns unavailable. Fresh coherent whole-set read after lock;statement+idle caps preserve stricter role limits and caller deadline. No new scheduler/retry/lock service.
- Real cases:old account before coverage unknown;Admin/Moderator eligible;exact cutoff/revision3tie;active cutoff/suspended later;suspended before;inactive cutoff/activated later;deactivate/unsuspend/delete;original replay;changed full set/contest/snapshot/cutoff;open writer unavailable+rollback/commit retry;NULL rejection;public-writer/private-observer actual42501denials;no email/role/flag evidence leakage;closed-DB sanitized failure. Current UUID visibility also tested against actual users.
- Existing EMPTY fixture guard runs before synthetic seed;prepared phase retains exact identity/version/marker/known dataset guards. Only new Auth case-specific setup in existing runner;no new framework/default suite/CI/limits.

## Broken or unverified
- Source candidate only,UNREGISTERED. Codex1 proposed Auth00004 after reserved Directory00003 (Issue1297644696529);production named grants/trigger owner/schema/startup/native mapping still require coordination/review. Do not change existing Email read-only pool into snapshot writer.
- Account-only AccountsComplete is NEVER complete RatingEligibility. Contest-owned explicitly enrolled new-contest disqualification proof and applicable explicit F22 capability/evidence remain required;lookup failure/unknown cannot become unsupported/empty. Earlier cutoffs remain unknown.
- Task1.2 candidate SQL/fxt verified;production schema/grant review pending.1.5 publication/handoff and1.6 hosted CI/review pending. No full rated runtime,external Email,cloud or production activation claimed.

## Next action
- Publish separate candidate PR and focused exact-head review;provide constructors/fixtures/schema requirements through129. Keep PR165 current visibility independently mergeable. Logs auth-history-integrated-real-postgres.log and tmp-email/astracode-postgres.GoxzaEXm;prior fixture proof retained separately.

## Acceptance on 2026-12-15

PR #179 delivered the candidate and recorded the handoff in [issue #129](https://github.com/nvawntien/astracode/issues/129#issuecomment-7647012313). PR #250 promoted Auth Goose 4 and the private historical account reader. S2 used the reader to rate the 45 submitters in the archived Contest round.

On the #306 merge tree the disposable Auth history suite passed baseline preparation, owning migration, restricted grants, state observations and evidence recovery, repeat migration and guarded downgrade checks. The hosted Notification foundation job on #306 passed both repository verification modes. This supersedes the pending candidate notes above.
