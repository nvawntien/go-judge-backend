# Contest participation and judging priority
Status: NON-BREAKING additive contract within add-contests. Existing practice, Judge JobMessage/results, AttemptID and public projections are retained.

## Browser statement
GET /api/v1/contests/{contest_id}/problems/{problem_id}/statement is owned by Problem Service. Existing verified authentication and RoleUser guard apply. No browser role, clock, registration, policy, schedule revision or priority claim is trusted. Cache-Control: no-store.

200 uses the existing response envelope and ProblemDetailResponse: public statement, public examples, constraints, hints, tags, limits and DSA track. No official testcase data, storage locations, reference source, author ID, hidden flag or reservation credentials. Normal discovery/practice stays restricted; this read never publishes or unhides a problem.

Every read resolves the VERIFIED claims.Username through existing Auth PublicUserService.ResolvePublicUser and requires returned canonical user_id == verified claims.UserID. Inactive/suspended/missing accounts are denied; Auth failure is unavailable. Fresh authenticated Contest authority binds user, contest, numeric problem, confirmed schedule revision, registration UUID, primary observation time and schedule.
Codex5 source PR163 eb910f7363dae3a214a51628d39e568dadee06c0:
application.NewStatements(store).AuthorizeStatement(ctx, caller, domain.StatementBinding{ContestID,UserID,ProblemID}).
Caller label problem-contest-statement is method authorization, never a credential.
Map ObservedAt -> EvaluatedAt, ContestEndsAt -> EndsAt. Preserve ScheduleRevision, RegistrationID, StartsAt, Policy=registered-from-start and AccessExpiresAt=nil exactly.
Registered participants may read from StartsAt inclusive indefinitely, including after end. Before start, missing registration, foreign binding, stale revision, deleted/non-DSA/nonmember problems are denied. Owning Problem reservation and current DB time are checked before safe projection. EndsAt limits NEW submissions, never expires statement access.

400 invalid identity; 401 unverified identity; 403 denied authority/account; 404 unavailable Problem; 409 reservation conflict; 503 failed/unconfigured authority. No partial statement on error. Authenticated native client and gateway route registration remain Codex1/Codex2 integration dependencies.

## Existing browser submission
POST /api/v1/submissions retains problem_id, language, source_code and existing 201 CreateSubmissionResponse envelope. Add contest_id and operation_id, both canonical nonzero UUID strings.
Both absent -> existing practice. Both valid -> existing contest.Operations.Execute (durable Prepare, admission, admission-bound metadata, atomic Commit using submissionwrite.Persist). Partial, null, empty, wrong type, duplicate paired keys, case aliases or malformed UUID ->400; never practice fallback. Unknown priority fields cannot obtain priority.
Verified claims identify the actor. No database transaction spans an external authority RPC.

A new logical submission uses a new operation UUID. Retry uncertain responses with EXACT original operation UUID and payload. The durable operation preserves numeric submission ID, original AttemptID, exact request hash, original admission and judge identity. Identical retry returns the original submission; changed source/language/actor/binding conflicts (409). Admission denied ->403; authority outage/unconfigured integration ->503. An original admitted operation may complete/recover after end, but no new admission bypasses [StartsAt,EndsAt). Abort fences reject late commit.
GET submission detail and existing stream-ticket/SSE contracts remain unchanged. Events follow successful owning commit; stale AttemptID cannot update/publish.

Numeric Problem/Submission IDs remain positive signed int64 JSON integer tokens; URL IDs use canonical decimal. Preserve exact numeric tokens (including values above 2^53-1) with a lossless client parser/serializer. They are not UUID aliases. Private transport maps full int64 and timestamp precision without float conversion.

## Trusted judging lanes
Normal destination: judge.submission.jobs (unchanged).
Contest destination: judge.submission.jobs.contest.
Same pkg/judge.JobMessage, result contract, sandbox and AttemptID pipeline.
Only the original admitted attempt with full committed operation/admission/request binding receives Contest routing. Classification occurs inside the SAME owning write transaction after its association is marked committed and submission/attempt rows exist. Failure rolls back association, submission, attempt and job Outbox together. Persist exactly one selected topic in existing outbox_messages; retries retain destination and identity, even after contest end.
Codex5 decision Issue129 comment7644451972: ALL ordinary administrative rejudges are NORMAL, including Contest-associated submissions. No priority from registration, browser claims or original association alone.

NewPriorityOutboxJudgePublisher(repo,classifier,normalTopic,contestTopic) validates topic configuration; an empty Contest topic disables official routing and fails closed, with no silent normal fallback.
NewPriorityOutboxRepository(primary,contestTopic) selects <=100 FIFO candidates PER lane, merges <=200, dispatches <=100 in 3Contest:1Normal order under contention, borrows idle capacity and excludes existing retry-exhausted rows. The existing relay batch is 100. Batch sizes 2/3 reserve a Normal slot; size1 prefers Normal and cannot provide both-lane fairness statelessly. Existing records keep saved topics.
candidate/priority-outbox.sql provides complementary partial FIFO indexes; Codex1 must promote through official owning Goose/version/grants. Predicates must match configured Contest destination. No runtime DDL.

## Owner integration and deployment
Codex2 may provision the UNUSED Contest destination with 6 partitions/replication1 matching existing normal topic. Both use existing judge.submission.jobs.dlt with origin topic/partition/offset/attempt metadata and unchanged retry/ack/DLT safety. No normal offset reset, retention change or producer activation.
Codex1 owns independent bounded lane intakes, final consumer groups/config and ONE shared resource scheduler including RunCode. Proposed group judge-worker-v1-contest, normal judge-worker-v1 retained; proposed config kafka.contest_job_topic / KAFKA_CONTEST_JOB_TOPIC stays empty until compatible consumers and broker ACLs exist. Codex8 consumes the owner-published config field; no competing shared config edit.
75/25 shared execution capacity under contention, idle borrowing, nonpreemptive reclamation, bounded normal progress, unchanged per-partition acknowledgement/cancellation/rebalance and replica aggregate resource budget. RunCode cannot exhaust Contest-reserved capacity. Codex2 owns deployment/resource validation; no additional worker/service/broker is introduced.

Activate compatible consumers/topic/ACLs and schema BEFORE producers. Preserve all queued jobs. Source/SQL tests do not prove scheduler or mixed workload performance. Actual same-workload Contest/Normal queue p50/p95/p99, saturation, RunCode contention, retries/restart/rebalance, post-end drain and unchanged results/AttemptID/ranking/rating remain separate required runtime acceptance.

## Whole-manifest and judged publication
Reuse PR140 ContestJudgedMapping in the existing shared registry/store and opted-in result constructor with the real attempt repository. Verdict, attempt and astracode.submission.judged.v1 publication commit atomically; practice has no Contest publication. Shared Outbox schema/catalog and relay wiring require owning activation.
Reuse PR157 NewContestFinalizationRepository(primary) -> contest.NewFinalizationSnapshots(repository).FinalizationSnapshot(ctx,requestID,contestID,completeAdmissions).
Map exact DTO fields over authenticated method-level native ACLs; never import Submission internals into Contest. ONE complete manifest/transaction/cutoff, never separately committed chunks. Codex5 owns closure/completeness and later corrections/rating. Check actual bounded transport size/deadline before activation.
Problem reservations -> Submission operations -> finalization schema dependency ordering stays with Codex1. PR157 exact focused PASS does not approve inherited136/140; designated parent reviews remain outstanding. No runtime/demo or priority performance acceptance is claimed here.

## Local statement integration (NON-BREAKING)

The optional Contest profile routes the protected statement GET to Problem.
Problem alone may call Contest StatementAuthority.Authorize and the dedicated
Auth PublicUserService.ResolvePublicUser listener over mutually verified TLS.
Each request requires current matching user identity and a fresh registered
schedule binding. Authority transport failures return 503. No private method is
routed at the gateway. The standings pending field is a nonnegative count.

## Contest RPC v1 (NON-BREAKING)

The local opt-in profile uses the method ACLs and typed bindings in
`proto/contest/v1/judging.proto`. Only Submission calls Admit or Metadata,
only Problem calls Verify, and only Contest calls Snapshot. Verify compares
the complete stored admission without creating one. Snapshot distinguishes a
bounded live observation from whole-manifest finalization. An incomplete or
unavailable final snapshot never closes standings. Submission Goose 2 installs
operation, priority, finalization and shared outbox tables. The local Worker
subscribes to both durable job destinations within the same execution budget.
