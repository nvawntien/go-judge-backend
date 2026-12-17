# LCQ-01 — consolidated lifecycle/Quiz decision and bounded Apply packet

Status: **Dormant D09 source approved by the actual Orchestrator; external-owner decisions and successful admission/precheck/counts remain gated.** This is the concrete business prerequisite to replace P0's unavailable queue source. The follow-up authority and exact quote are recorded in design.md; the original P0-COUNTS-01 scope remains separately accounted. Keep M1-07 `add-community-submission-lifecycle` and M1-08 `add-quizzes`; use their existing ownership and review workflow rather than a new Notification tracker. The tables and paths below are candidate source boundaries, not installed objects or accepted business decisions.

This is Checkpoint B, prepared concurrently with Checkpoint A's P0-S01/S02 corrections. It is one decision packet; no additional Notification tracker or separate relay is proposed. M1-07 owns common review/admission/current-cycle authority and digest integration; M1-08 owns actual Quiz content/revisions. M1-08's named change folder is absent at the reviewed baseline; after applicable approval its normal artifacts must use `add-quizzes`, without inventing another identity. No lifecycle runtime source or migration SQL is written by preparing this packet.

Source inspection is pinned to reviewed `d8e302faa83f4387e4f13c6ac4bd0197cef47c5b`, plus committed Integration `aae00850ccc897f1bd4e698d7bfc9d21af62826e` and M1-13 core `3ce3892b413344bd6d76ca0122c281afe1d70165`. Missing-interface findings apply to those inspected committed sources, not to unpublished owner work. An owner can satisfy a dependency by supplying an already accepted immutable handoff; duplicate design is not required.

## Accepted rules versus decisions requested

Already accepted: Problem owns both kinds and `problem_db`; verified eligibility plus five distinct Accepted problems and the three-item limit; Draft → actual successful pre-check → Pending → claimed-undecided → final decision; changes requested returns to Draft, rejection is final, staff may hide Published content, and published changes require another review. Quizzes have four options and exactly one correct answer, with an explanation. R01 forbids reapplying current author activity/entitlement as a digest filter. R02 binds counts to actual in-window SQL observation. M1-03 containment and M1-04 prerequisites, atomic state/outbox publication and official testcase privacy remain binding.

The following decisions are not implied by those rules. Proposed defaults are concrete review inputs, not approvals:

| Decision | Proposed bounded choice / exact owner acceptance |
| --- | --- |
| LCQ-D01 verified-account authority | Auth reuses `User.IsActive` activation/verification and independent suspension status; no new verification column. Accept a private canonical-user-UUID review eligibility query, exact caller ACL, decision/observation evidence and freshness. Existing public username resolution is not this contract. |
| LCQ-D02 distinct Accepted semantics | Submission reuses its current-state `COUNT(DISTINCT problem_id) FILTER (WHERE status = Accepted)` aggregate, not Accepted submission count. Owner must accept current-state versus lifetime-ever semantics and any future contest/deleted-problem treatment; rejudge behavior must be explicit. No historical-attempt reinterpretation or cross-database read. |
| LCQ-D03 cross-kind reservation | Reserve one author slot when the admitted pre-check cycle is committed; retain through pre-check/Pending/claimed and unresolved execution/commit; release on definite pre-check failure, final decision, deletion or supersession. At most three Problem+Quiz reservations. This bounds pre-check work but pre-check reservations are not digest membership. The earlier product pending-limit wording does not itself choose this interval. |
| LCQ-D04 eligibility/entitlement freshness | Auth/Submission/Problem owners accept evidence freshness and check-to-admission consistency; no distributed transaction is promised. Dependency outage/unknown outcome remains unavailable or unresolved, never a fabricated denial/pass. M1-04 supplies accepted TrackAccess design and runtime readiness; DSA containment alone is not rule-6 acceptance. |
| LCQ-D05 immutable Problem inputs | Problem accepts immutable statement/metadata/reference-solution revision and dataset object/checksum/count identity. Current mutable testcase version is insufficient because delete/reupload can reuse version1. Proposed live-review input edits are refused until changes requested/final resolution or an explicitly accepted supersession transaction. |
| LCQ-D06 trusted execution/recovery | Problem/Judge/Platform accept a separate review/revision/attempt-bound pre-check protocol and exact frozen-dataset authorization, language/limit policy, sanitized outcome and finite recovery budget. Choose same-attempt durable result recovery or explicitly bounded repeated frozen execution with overlap/fencing rules; timeout is not failure or proof of termination. No Worker database or Submission AttemptID reuse is implied. |
| LCQ-D07 Quiz validator | Accept versioned deterministic validation of the already accepted four-option/single-correct payload and complete immutable review revision, including the explicit normalization/size bounds proposed in the model below. Missing validator/dependency is unavailable, not a fabricated pre-check pass or failed content verdict. |
| LCQ-D08 mutation compatibility | Accept exact author/staff edit, publication/hide, delete, claim ownership/release and resubmission rules enumerated below; no invented claim expiry or automatic cancellation. Retain currently published revision during replacement review and freeze submitted revision inputs. Breaking behavior changes need corresponding M1-07 deltas/contracts before Apply. |
| LCQ-D09 source Apply boundary | Approve only the exact dormant owning paths/tasks below after review. This permits model/storage/validator/ports/test preparation and fail-closed application dependencies; successful real admission/pre-check/counts wait for the accepted authority and complete writer coverage. Activation, migration execution/promotion and external service source are excluded. |

## Existing usable interfaces and minimal missing contracts

| Reusable source | What is still missing |
| --- | --- |
| Auth `internal/domain/entity/user.go`, `application/port/outbound/user.go`, `application/usecase/auth/verify_email.go` activation; login/refresh account checks | Private by-UUID review eligibility evidence. `proto/auth/v1/user_internal.proto` PublicUserService resolves public username visibility; committed Notification-only ModeratorDirectory is not review eligibility. |
| Submission `application/port/outbound/submission.go` ProfileStatsRepository and postgres/submission.go distinct-solved aggregate | Private by-UUID threshold/observation authority after D02 acceptance; user-facing `/me/profile-stats` and public username HTTP routes are not approved service authority. |
| `pkg/contenttrack/track.go`, Problem `application/usecase/track.go`, released00002 DSA containment | M1-04 `premium_until`/gateway propagation/shared TrackAccess implementation and accepted contract/runtime handoff. ADR-0007 §4.1 expressly prevents treating containment as compliance. |
| Problem testcase staging/current metadata, `WithLockedProblem`; Worker OfficialTestCaseLoader/TestcaseDatasetIdentity/CodeExecutor | Immutable review dataset and reference-solution authority plus trusted pre-check protocol. Current `GetTestCase(problem_id)` resolves mutable current metadata; RunCode accepts caller tests/raw outputs and cannot establish trusted review evidence. |

Concrete minimal owner decision drafts now accompany this packet: `contracts/review-eligibility-authority.md` (D01/D02), `contracts/review-freshness-track-authority.md` (D04), and `contracts/review-precheck-authority.md` (D06). They pin reusable committed source and exact missing semantics; all remain proposed until actual owner acceptance. Existing accepted business choices are preserved.

Minimal proposed additive private contracts are **NON-BREAKING additions requiring their actual owners/security acceptance**, not edits to counts-r2: Auth eligibility by canonical user/request identity; Submission distinct-Accepted threshold/evidence; Problem exact-review-dataset authorization bound to review/revision/attempt; and Problem↔Judge trusted frozen-input pre-check/outcome/recovery. Proposed owner draft paths are `proto/auth/v1/review_eligibility.proto`, `proto/submission/v1/review_eligibility.proto`, `proto/problem/v1/review_dataset.proto` and `proto/judge/v1/review_precheck.proto`; no such file is written by this packet. An accepted existing equivalent handoff supersedes those names. Contract drafts/generated files belong to the accepted owning workstreams only after exact native acceptance. Return only minimum decisions/observations/bindings; no email/profile, official testcase data, reference solution or raw stdout in eligibility/result payloads or telemetry. No existing official Submission/AttemptID contract is repurposed.

The deliverable of this follow-up would be a real, success-capable owning queue for both kinds, with lifecycle writes and coverage evidence. It is smaller than the full Quiz roadmap: quiz answering, attempts, scoring, learner UI, analytics, roadmap integration and quiz teasers are excluded. P1 moderation event producers and the proposed historical-detail API remain separate source/contract decisions; this packet does not authorize either.

## Proposed owning data model

All objects belong to Problem and `problem_db`. A common review model permits one PostgreSQL observation without cross-service SQL. Preserve released migrations 00001/00002 and the active expected schema version. First prepare a new versioned migration candidate under this change's `contracts/`; promotion must select the then-current unused version through the normal owning migration review.

| Candidate object | Minimum persisted authority and invariants |
| --- | --- |
| `quizzes` | Canonical nonzero UUID, immutable author/track, deletion and mandatory moderation anchor after validated backfill. Retain DSA-only storage containment; no answering/scoring/teaser path is included. |
| `review_contents` | One anchor per canonical Problem or Quiz, exactly one real typed FK, unique typed identity, matching kind/author/track. Separate draft/public revision pointers and latest/current review pointer; `(content_id,current_review_id)` must reference the same content's review. Required canonical Problem/Quiz anchor references make coverage total after cutover. |
| `content_revisions` | Immutable UUID and unique positive revision number per anchor, owning kind/track/tags/difficulty. Composite `(content_id,revision_id)` identity supports ownership-bound references. No mutation/delete/truncate by runtime roles. |
| `problem_review_revisions` | Exact submitted statement, input/output format, public examples, constraints, hints, limits and immutable testcase dataset/reference-solution IDs for one Problem content revision. Preserve existing published projection while another revision is under review (D08 proposed choice). |
| `quiz_revisions` | Complete immutable question, four stored options, exactly one correct-option index1–4, explanation. Proposed versioned validator trims outer whitespace, rejects blank/duplicate options after trim and unsupported track; proposed maximum UTF-8 sizes are question16KiB, each option4KiB, explanation64KiB, subject to D07 acceptance. Do not expose private answer material through digest or events. |
| `problem_testcase_revisions` | Immutable dataset UUID, owning Problem, staged immutable object key, checksum/test count and archive/executor policy version. Composite owning-Problem/dataset references prevent cross-Problem binding. Current numeric testcase Version is not identity: deletion/reupload can restart it at1. |
| `reference_solution_revisions` | Immutable owning Problem/content reference, author, language/source/hash and policy version. A review pins the exact revision; no mutable current-solution resolution at execution. |
| `content_reviews` | Stable review UUID, same-content submitted revision FK, explicit precheck/precheck_failed/pending/claimed/decided/superseded state, submitted/Pending/claim/decision evidence and same-cycle admission/precheck references. Partial uniqueness permits at most one live precheck/Pending/claimed review per content. Draft is an unadmitted content revision, not a hidden flag. |
| `review_admissions`, `review_prechecks`, `review_decisions` | Immutable same-review/content/revision evidence. Admission pins trusted eligibility/track observations; a passed Problem precheck also pins dataset/reference solution/execution policy, while Quiz pins validator revision. Exactly one final decision per review with controlled category and owning private text. |
| `review_author_admission_locks`, `review_reservations` | Author-keyed serialization and durable one-slot-per-review reservation enforce the accepted cross-kind interval/limit. Unresolved execution/commit retains its reservation; no timeout-based silent release. |
| `review_commands` | Immutable logical command ID, actor/content/revision/purpose binding and durable outcome/fact references for admission/claim/decision/supersession recovery. A retry resolves the same outcome; changed binding fails. Digest request IDs, review IDs, precheck attempt IDs, event IDs and publication IDs remain distinct. |

Review/current-cycle foreign keys may require deferred constraints or an insert-then-link transaction. The candidate must prove content/review ownership and submitted-revision binding with constraints plus transaction tests. A mutable `coverage_complete=true` flag is not authority: promotion evidence must establish installed schema, complete backfill, both real content stores and participation of every relevant mutation path.

Backfill all canonical `problems`, including soft-deleted rows, only as visibility/ownership-preserving content anchors with no inferred Pending cycle. Verify legacy author/reference formats rather than rewriting ownership. Existing Published rows retain explicit legacy-publication provenance and a frozen public revision; that is not an invented Approved decision or event. Hidden drafts, Published content and old hide/publish history contain no authoritative pre-check or review evidence. They cannot be backfilled into the waiting queue. A fresh authoritative Quiz store can validly be empty only after its full reviewable-content/lifecycle path and migration have been accepted; absent Quiz tables or identity shells remain unavailable coverage.

## Admission eligibility and digest population

**P0-R01 remains controlling:** account verification/activity, five distinct Accepted problems, author pending limit and track access are admission checks. Capture and commit their authoritative evidence before a review can enter the lifecycle. Later author suspension/activity or entitlement changes do not remove an otherwise valid Pending or claimed-undecided item from the digest. The count query must not join current Auth/Submission eligibility, recheck current entitlement, or filter authors using a copied mutable profile flag. Any future policy that explicitly cancels a review must be a separately authorized lifecycle transition, not an invisible read-time filter.

The success population is exactly one current admitted review per undeleted content item whose submitted revision has genuine passed pre-check evidence, whose state is Pending or claimed-undecided, and which has no final decision or supersession. A Published item can have a Pending replacement revision: public visibility and review membership are independent. A claim changes ownership of review work; it does not remove the item from waiting counts. Exclude Draft, pre-check still running, failed/system-error pre-check, decided, superseded, deleted and structurally inconsistent review rows. `is_hidden` is not a population predicate.

The production observation must audit authority before returning counts. The following complete proposed statement fixes names to the candidate model above; it is a contract/design draft in this packet, not installed runtime SQL. Typed/composite constraints and matching immutable payload bindings remain mandatory, not substitutes for the audit.

```sql
WITH observed AS MATERIALIZED (
  SELECT pg_catalog.statement_timestamp() AS started_at, pg_catalog.clock_timestamp() AS observed_at,
         pg_catalog.pg_current_snapshot()::text AS mvcc
), authority AS MATERIALIZED (
  SELECT c.id, c.kind, c.problem_id, c.quiz_id, c.current_review_id,
         p.id AS actual_problem, p.deleted_at AS problem_deleted,
         q.id AS actual_quiz, q.deleted_at AS quiz_deleted,
         r.id AS review_id, r.content_id AS review_content, r.revision_id,
         r.state, r.pending_at, r.claimed_by, r.claimed_at,
         v.id AS actual_revision, v.content_id AS revision_content, v.kind AS revision_kind,
         pr.revision_id AS problem_payload, qr.revision_id AS quiz_payload,
         pr.dataset_id, pr.reference_solution_revision_id,
         a.id AS admission_id, a.review_id AS admission_review,
         a.content_id AS admission_content, a.revision_id AS admission_revision,
         k.id AS precheck_id, k.review_id AS precheck_review,
         k.content_id AS precheck_content, k.revision_id AS precheck_revision,
         k.outcome, k.dataset_id AS checked_dataset,
         k.reference_solution_revision_id AS checked_solution, k.validator_revision,
         d.id AS decision_id, d.content_id AS decision_content, d.revision_id AS decision_revision
  FROM public.review_contents c
  LEFT JOIN public.problems p ON p.id=c.problem_id
  LEFT JOIN public.quizzes q ON q.id=c.quiz_id
  LEFT JOIN public.content_reviews r ON r.id=c.current_review_id
  LEFT JOIN public.content_revisions v ON v.id=r.revision_id
  LEFT JOIN public.problem_review_revisions pr ON pr.revision_id=v.id
  LEFT JOIN public.quiz_revisions qr ON qr.revision_id=v.id
  LEFT JOIN public.review_admissions a ON a.id=r.admission_id
  LEFT JOIN public.review_prechecks k ON k.id=r.successful_precheck_id
  LEFT JOIN public.review_decisions d ON d.review_id=r.id
), violations AS MATERIALIZED (
  SELECT 1 FROM authority x WHERE
    x.kind IS NULL OR x.kind NOT IN ('problem','quiz') OR
    (x.kind='problem' AND (x.actual_problem IS NULL OR x.quiz_id IS NOT NULL)) OR
    (x.kind='quiz' AND (x.actual_quiz IS NULL OR x.problem_id IS NOT NULL)) OR
    (x.current_review_id IS NOT NULL AND
      (x.review_id IS NULL OR x.review_content IS DISTINCT FROM x.id
       OR x.actual_revision IS NULL OR x.revision_content IS DISTINCT FROM x.id
       OR x.revision_kind IS DISTINCT FROM x.kind)) OR
    (x.review_id IS NOT NULL AND (x.state IS NULL OR x.state NOT IN
      ('precheck','precheck_failed','pending','claimed','decided','superseded'))) OR
    (x.state IN ('precheck','pending','claimed') AND
      (x.admission_id IS NULL OR x.admission_review IS DISTINCT FROM x.review_id
       OR x.admission_content IS DISTINCT FROM x.id
       OR x.admission_revision IS DISTINCT FROM x.revision_id
       OR (x.kind='problem' AND (x.problem_payload IS NULL OR x.dataset_id IS NULL
                                OR x.reference_solution_revision_id IS NULL))
       OR (x.kind='quiz' AND x.quiz_payload IS NULL)
       OR x.problem_deleted IS NOT NULL OR x.quiz_deleted IS NOT NULL)) OR
    (x.state IN ('pending','claimed') AND
      (x.pending_at IS NULL OR x.precheck_id IS NULL OR x.outcome IS DISTINCT FROM 'passed'
       OR x.precheck_review IS DISTINCT FROM x.review_id
       OR x.precheck_content IS DISTINCT FROM x.id
       OR x.precheck_revision IS DISTINCT FROM x.revision_id OR x.decision_id IS NOT NULL
       OR (x.kind='problem' AND (x.checked_dataset IS DISTINCT FROM x.dataset_id
                                OR x.checked_solution IS DISTINCT FROM x.reference_solution_revision_id))
       OR (x.kind='quiz' AND x.validator_revision IS NULL))) OR
    (x.state='decided' AND x.decision_id IS NULL) OR
    (x.state IN ('precheck','precheck_failed','superseded') AND x.decision_id IS NOT NULL) OR
    (x.state='claimed' AND (x.claimed_by IS NULL OR x.claimed_at IS NULL)) OR
    (x.state='pending' AND (x.claimed_by IS NOT NULL OR x.claimed_at IS NOT NULL)) OR
    (x.decision_id IS NOT NULL AND
      (x.decision_content IS DISTINCT FROM x.id OR x.decision_revision IS DISTINCT FROM x.revision_id))
  UNION ALL
  SELECT 1 FROM public.content_reviews r
  LEFT JOIN public.review_contents c ON c.id=r.content_id AND c.current_review_id=r.id
  WHERE r.state IN ('precheck','pending','claimed') AND c.id IS NULL
  UNION ALL
  SELECT 1 FROM public.problems p
  LEFT JOIN public.review_contents c ON c.id=p.review_content_id AND c.kind='problem' AND c.problem_id=p.id
  WHERE c.id IS NULL
  UNION ALL
  SELECT 1 FROM public.quizzes q
  LEFT JOIN public.review_contents c ON c.id=q.review_content_id AND c.kind='quiz' AND c.quiz_id=q.id
  WHERE c.id IS NULL
), audit AS MATERIALIZED (
  SELECT count(*) AS violations FROM violations
), counts AS MATERIALIZED (
  SELECT count(*) FILTER (WHERE kind='problem') AS problems,
         count(*) FILTER (WHERE kind='quiz') AS quizzes
  FROM authority
  WHERE state IN ('pending','claimed') AND problem_deleted IS NULL AND quiz_deleted IS NULL
)
SELECT audit.violations,
       CASE WHEN audit.violations=0 THEN counts.problems END AS problem_count,
       CASE WHEN audit.violations=0 THEN counts.quizzes END AS quiz_count,
       observed.started_at, observed.observed_at, observed.mvcc
FROM audit CROSS JOIN counts CROSS JOIN observed;
```

Required schema checks reject missing/unvalidated constraints, unsupported schema versions, wrong typed payloads, dataset/solution ownership and public/draft projection violations before any coverage is accepted. This statement deliberately uses LEFT joins and explicit NULL/`IS DISTINCT FROM` checks: malformed live/current authority cannot vanish through inner joins. Model acceptance must reconcile every named column/constraint and add corresponding negative SQL cases before query source Apply. Any violation, NULL count, missing table/function/Quiz support or storage failure maps to UNAVAILABLE; overflow maps to OUT_OF_RANGE. Both counts and the audit share this one statement/MVCC snapshot, retaining exact P0-R02 timing evidence and cutoff checks. There is no `is_hidden`, current-author activity/entitlement or cross-service SQL predicate.

Coverage requires the accepted owning schema/version, validated typed/composite FKs, immutable/transition guards, all canonical anchors/backfill, non-owner runtime grants and every writer's cutover/acceptance. A caller boolean, GUC, fixture observer, identity-only Quiz store or empty Quiz table is not proof. The baseline public digest constructor stays unavailable until those criteria are genuinely met.

## Exact source and candidate boundaries requested

All following code paths are relative to `services/problem/`. New files include their matching `_test.go` and explicitly named opt-in `_sql_test.go` test implementations. No broad service rewrite is requested.

| Work | Exact proposed source boundary |
| --- | --- |
| Common domain (M1-07) | New `internal/domain/review/{content,revision,review,decision,admission,precheck}.go` and tests. Keep existing `domain/reviewdigest` contract unchanged. |
| Actual Quiz domain (M1-08) | New `internal/domain/entity/quiz.go`, `internal/domain/review/quiz_validator.go`, tests; complete immutable four-option payload, not an identity shell. |
| Owning ports | New `internal/application/port/outbound/{review_uow,review_revision,review_lifecycle,quiz,review_artifact,review_eligibility,review_precheck}.go`; extend `problem.go`/`testcase.go` only for the same-transaction and retained-reference seams. |
| Owning applications | New `internal/application/usecase/quiz/{create_draft,revise_draft,delete_draft}.go`; `internal/application/usecase/review/{submit,complete_precheck,claim,decide,resubmit}.go` and tests. No route/listener registration. |
| Persistence | New `internal/adapter/outbound/persistence/postgres/{review_uow,review_content,review_revision,review_lifecycle,review_artifact,review_command,quiz,review_digest_queue}.go` and tests; adapt existing `problem.go`/`testcase.go` only for accepted same-transaction/retention compatibility. |
| Exact accepted native clients, later | Proposed `internal/adapter/outbound/auth/review_eligibility.go`, `internal/adapter/outbound/submission/review_eligibility.go`, `internal/adapter/outbound/judge/review_precheck.go`, plus client tests, only after exact external native owner/security acceptance. Until then use typed fail-unavailable ports/doubles; no incompatible generated interfaces. |
| Problem mutation compatibility | Existing `internal/application/usecase/admin/problem/{create_problem,update_problem,delete_problem,publish_problem,hidden_problem}.go`, `internal/domain/entity/problem.go`, tests; exact policy below must be accepted before behavior changes. |
| Testcase/manual/cleanup compatibility | Existing `internal/application/usecase/admin/testcase/{upload_testcase,delete_testcase,reconcile_objects}.go`, `internal/application/backfill/problem_formats.go`, `internal/adapter/outbound/persistence/postgres/{problem,testcase}.go`, existing testcase reference port and their tests. Audit `cmd/{backfill-problem-formats,reconcile-testcase-objects}/main.go`; edits only for explicit safe invocation/guard propagation, no command execution. |
| Digest hookup | The new `review_digest_queue.go` single-statement observer and existing `review_digest.go` may adopt success coverage only after the complete model/writer gate. Preserve immutable request/tombstone/time/security behavior and frozen counts-r2. Do not add a caller coverage switch. |
| Planning/evidence | Existing M1-07 change and named M1-08 `add-quizzes` artifacts after approval, access-matrix additions, source inventory, module test dependency only if required, docs/codebase affected DATA/FLOWS/ARCHITECTURE/DEVELOPMENT updates for the final accepted source. No canonical spec direct edits. |

Candidate files proposed, **not written or promoted**: `contracts/00004_review_lifecycle_quiz.sql` for typed anchors/Quiz/admission/precheck/decision/reservation/command authority, and `contracts/00005_review_artifact_retention.sql` for Problem/dataset/reference-solution revisions and public/draft projection/retained references. These names reserve no released versions; owning promotion chooses the then-current unused sequence. Preserve released00001/00002, active schema pins and P0's snapshot candidate separately. Candidate00004 creates common objects first; artifact FKs are added only after their target tables exist in00005, with deferred current-cycle FKs resolved after both sides exist. Expand nullable anchors → visibility/ownership-preserving backfill → validate constraints → contract only under promotion authority.

A source grant does not install these objects. Dormant implementations must preserve existing schema2/runtime behavior and its tests: use separate revision/persistence mappers and unregistered composition rather than making current DAO writes require unpromoted columns/tables. Refactor shared lock bodies without changing current default behavior. Full coverage is not accepted while legacy writers still bypass the new model; promotion/cutover and existing-writer activation remain separate gates. No startup DDL or silent fallback to synthetic authority is permitted.

## Compatibility inventory requiring D08 acceptance

| Existing path | Proposed exact behavior at later accepted lifecycle cutover |
| --- | --- |
| `create_problem.go` | Canonical content + anchor + initial draft revision in one owning transaction, no inferred Pending. |
| `update_problem.go` | Freeze submitted revisions; staff cannot directly mutate Published payload after cutover. Prepare a new draft replacement; keep the previous approved public payload/dataset until a new approval. Track immutable; preserve postcommit cache invalidation. |
| `delete_problem.go` | Under the common lock order, soft delete plus accepted live-cycle supersession and one-time reservation release; retain history/artifacts. Whether author may delete claimed work requires explicit D08 choice. |
| `publish_problem.go` | Existing staff/active-tag-only path cannot remain a bypass. Final accepted approval atomically sets public revision/payload/current official dataset; direct manual publish is refused or routed through the same accepted review decision. This is a **BREAKING behavior change** relative to CM-13 and needs the M1-07 delta. |
| `hidden_problem.go` | Hide visibility without reopening a final cycle. Proposed active replacement review stays an independent current cycle unless an explicit supersession command is accepted. Existing hide-to-edit behavior changes need the corresponding CM-05/CM-14 delta. |
| `upload_testcase.go`, `delete_testcase.go`, postgres/testcase.go | Retain staged immutable keys and uncertain-commit protection. Create dataset UUID/checksum history; never overwrite a reviewed dataset or reuse numeric version as identity. Refuse in-place live/public dataset mutations; accepted revision approval switches canonical payload and official metadata together. |
| `UpdateFormatsForBackfill`, application/backfill/problem_formats.go | Existing manual writer bypasses `WithLockedProblem`. Restrict to accepted pre-cutover migration/backfill or route through the same frozen-revision guard/transaction. No maintenance bypass for reviewed/public payload. |
| `ListAllZipObjectKeys`, `ReconcileObjects` | Include retained revision/review/dataset references and uncertain objects, not only current testcase rows. Preserve quiescence/download lifetime/second reference check; never reclaim a still-reviewed historical package. |
| Current catalog/GetProblem/official testcase/cache readers | Continue seeing the retained approved/legacy-public projection and matching dataset while a replacement is Pending. New draft/submitted readers use explicit revision identity. No `is_hidden` shortcut for review membership, no unreviewed payload leakage through cache, and no user-facing reader activation in this grant. |

Published replacement behavior, claim release/reassignment, self-review, author withdrawal/deletion while claimed, and whether rejected content may begin a new cycle are business compatibility decisions. Rejecting a review is final for that review; any accepted resubmission creates a new review ID and never rewrites the old decision. No automatic claim lease/expiry, silent cancellation or invented historical approval is proposed.

## Atomic transactions and lock ordering

Use one Problem-owned unit of work: **author reservation row → canonical content row (kind/typed-ID order for multiple) → anchor/current review → current dataset/public projection → outbox stream locks last**. Do not acquire an author lock inside today's already content-locked `WithLockedProblem`. Extract/reuse its row-lock body within the reviewed UoW, preserve the existing wrapper for paths that cannot acquire author locks later, and re-read current ownership/revision under the lock. No distributed SQL or external RPC is held inside the database lock interval.

- Admission: resolve immutable logical command first; obtain accepted external observations outside locks; then author lock, content/current-revision recheck, fresh bound evidence check and cross-kind count/reservation. Commit admission, cycle, reservation, command outcome and required publication identities together. Same-command uncertain commit resolves on the primary before any new slot/cycle.
- Pre-check: persist a frozen attempt bound to content/review/revision/dataset/solution/validator and trusted policy before external work. Only accepted trusted result authority can complete it; timeout/connection loss stays unresolved and retains its reservation. Completion locks in order, rejects stale/superseded/mismatched outcomes and atomically stores outcome plus actual Pending/time and required distinct facts.
- Claim: authorize staff against the current undecided cycle, row-lock one winner, retain queue membership. Reassignment/release requires the separately accepted D08 policy, not a hidden timer.
- Decision: authorize the exact current review/revision; insert unique immutable decision and terminal state, release reservation once, and for approval move the public payload and official dataset atomically. Commit all required logical facts/publications in the same transaction; cache invalidation is postcommit and never queue authority.
- Delete/supersede/resubmit: preserve the old immutable cycle and decision, release its reservation once, and create a new command/review/revision only when accepted policy allows it. No old failed/decided cycle is relabeled Pending.
- Digest: lock only its request ledger, then observe audit/counts in one MVCC statement. Lifecycle writers never acquire digest request locks.

## Immediately eligible dormant work versus blocked transitions

“Eligible” means technically ready for the requested source grant, **not already authorized by P0-S01/S02**. After LCQ-D09 approval, domain/ports, immutable content/Quiz/dataset/solution persistence candidates and repositories, deterministic Quiz validator, command/UoW/reservation logic, fail-unavailable dependency adapters and test implementations can proceed without waiting for unrelated Foundation completion. No active public path, migration version or startup composition changes.

Real admission needs accepted Auth/Submission eligibility and M1-04 contract/readiness; trusted Problem pre-check needs the accepted Judge/dataset protocol and result/retry authority; actual legacy-writer cutover/public behavior needs D08 plus owning migration/runtime gates; success counts needs complete real Problem+Quiz authority and SQL/writer acceptance. Missing authority remains unavailable/unresolved, never false ineligibility, failed pre-check, passed result or successful zero. Activation/private security/capacity acceptance is separate even after source is complete.

## Decision receipt and owner dependencies

The coordinator should decide LCQ-D01–D09 against this exact committed packet, identifying accepted choices/corrections and the precise dormant source grant. LCQ-D09 does not fabricate Auth/Submission/Judge/M1-04 owner acceptance. Already accepted immutable owner handoffs may satisfy a dependency; owners should supply their exact source/contract/evidence rather than redesign approved interfaces. No per-task ordinary-operation approval is requested after the selected source slice is approved.

External handoffs still needed: Auth private verified eligibility and M1-04 TrackAccess; Submission distinct-Accepted semantics/private evidence; Problem/Judge/Platform frozen dataset/execution/result/recovery authority; Problem/Orchestrator D03/D05/D07/D08 compatibility/model choices. No new `IsVerified` column, public-profile RPC reuse, raw RunCode result authority, lifetime-acceptance reinterpretation or implicit Worker database is permitted. Source adapters remain unavailable until exact accepted interfaces exist.

Independent source review, correct runtime grants, owning migration promotion, actual SQL/private/security/resource acceptance and activation stay distinct from business/source approval. The shared-host hold remains in force; no fixture or resource request is included in LCQ-01. Canonical specs change only through normal reviewed deltas/archive; existing native counts-r2 acceptance is not reopened.

## Proposed executable task slice after acceptance

- [ ] LQ01 Finalize accepted reviewable Quiz and moderation constraints, eligibility/pre-check contracts and lock order; add the smallest M1-07/M1-08 delta/tasks with explicit business decisions and contract classifications.
- [ ] LQ02 Prepare immutable owning schema/backfill candidates and version-compatibility/invariant checks; preserve released migration hashes and active versions until promotion authority.
- [ ] LQ03 Implement real immutable Quiz review payload persistence and draft/revision/delete paths with DSA containment; no answering/scoring endpoints.
- [ ] LQ04 Implement authoritative eligibility reads, cross-kind admission serialization and immutable admission evidence; verify concurrent limit enforcement and dependency failure with no partial cycle.
- [ ] LQ05 Implement reference-solution/testcase-bound and Quiz-validator-bound pre-check completion; only trusted passed evidence can atomically establish Pending with its true transition time.
- [ ] LQ06 Implement claim/final-decision/current-cycle/resubmission/deletion transitions and adapt every existing Problem/testcase mutation selected by the accepted compatibility policy.
- [ ] LQ07 Implement the real single-statement queue observation and coverage/invariant checks through P0's existing transaction-bound port. Remove unavailable behavior only for genuinely complete accepted coverage.
- [ ] LQ08 Add deterministic state/admission/privacy tests and SQLmock rollback/query tests. Add actual PostgreSQL tests for concurrent cross-kind admission, reference/revision binding, claim/decision/delete races, superseded-cycle exclusion, genuine empty queues, missing Quiz/schema failures and digest observation consistency across transitions.
- [ ] LQ09 Obtain hosted tests/race/vet/contract/OpenSpec results and separately authorized real SQL acceptance; commit an immutable source handoff with actual readiness levels. No P1 event publication, historical-detail acceptance, listener activation or lifecycle completion claim follows automatically.

Required focused evidence includes `TestReviewAdmissionCrossKindLimit`, `TestReviewAdmissionDependencyFailure`, `TestReviewPrecheckRevisionBinding`, `TestReviewPendingRequiresTrustedPrecheck`, `TestReviewClaimRemainsWaiting`, `TestReviewDecisionAtomicity`, `TestReviewDeleteAndSupersedeAtomicity`, `TestReviewMutationCannotBypassCycle`, `TestQuizReviewableRevisionPersistence`, `TestReviewDigestAuthorEligibilityNotReapplied`, `TestReviewDigestAuthoritativeEmptyQueues`, `TestReviewDigestMissingQuizCoverage` and `TestReviewDigestConcurrentQueueTransitions`. Names are proposed, not implemented or passed. PostgreSQL cases must exercise actual candidate SQL and application transactions; no in-memory fixture substitutes for acceptance.

P1's state-plus-event work must reuse M1-06's permanent `content-review` cohort and Codex2's M1-13 enqueue/relay. The required GORM transaction-to-`*sql.Tx` bridge, owning outbox migration, immutable facts/publications and failure-order tests remain that separate producer source slice. The inspected M1-13 commit supplies the isolated core; no completed service bridge is claimed. ADR-0007 still requires state plus every required publication to commit atomically: separate source ownership is not permission to activate business transitions without that producer acceptance. Historical detail must retain its existing proposed contract and obtain explicit owning acceptance before source Apply.


## P1-A — distinct proposed owning moderation producer boundary

This is a separate selectable source boundary/dependency within this one packet, **not P0 correction authority or a new relay**. Permanent M1-06 source is `docs/architecture/contracts/events/{registry.json,semantics.md,handoffs.md,approvals.md}` plus the existing four moderation schemas. Actual M1-13 core at `3ce3892b413344bd6d76ca0122c281afe1d70165` supplies `pkg/outbox/publication.go` immutable Fact/Input/Prepared and registry validation, `pkg/outbox/postgres/store.go` `Store.Enqueue(ctx, tx *sql.Tx, prepared)`, and the shared relay/store/sender interfaces. Enqueue refuses nil transactions. Its branch still contains legacy Submission integration; there is no accepted completed service bridge to copy.

| Exact owning transition | Permanent logical fact / occurrence |
| --- | --- |
| An admitted logical review submission is recorded | `astracode.problem.content-submitted.v1`, immutable review/author/kind/content identity, submitted time |
| Genuine accepted pre-check outcome is recorded | `astracode.problem.pre-check-completed.v1`, once per accepted outcome/attempt, passed/failed/system_error |
| Passed result actually enters Pending | Separate `astracode.problem.review-pending.v1` at actual Pending transition time |
| Final author-facing decision commits | `astracode.problem.moderation-decided.v1`, immutable decision ID and approved/changes_requested/rejected; rejected requires controlled category |

A passed completion and Pending transition require **two distinct facts**, Enqueue-completed-pass then Enqueue-Pending in the same owning transaction. They are not two same-lane outputs of one fact; the shared core rejects duplicate same-fact lane obligations. Claim/hide/delete/supersession introduce no new event type under these schemas.

All four retain producer `problem`, source `astracode/problem-service`, topic `astracode.problem.events`, kind `problem` or `quiz`, and canonical content subject/key (positive decimal Problem ID or Quiz UUID). The semantic `content-review` cohort spans all four types and every review cycle of that content; review ID is never a stream key/lane suffix. Exact concrete lane/registry mapping requires Problem/Codex2 acceptance. Persist logical transition/command ID, stable event UUID and independent publication UUID(s) atomically. Recovery loads their original bytes/IDs before enqueue; Enqueue duplicate-insert errors are not business-command retry resolution.

The existing Problem seam is private `problemTxKey` carrying the GORM transaction from `WithLockedProblem`. The new reviewed UoW/bridge must obtain **the same underlying `*sql.Tx`**, reject absent/incompatible context, and pass it to shared Enqueue. Never open an autonomous publication transaction. Stream locks follow author/content/review/projection locks. State, actual Pending time, command/fact identities and all required publications commit or roll back together.

Exact proposed producer paths after applicable approval: `internal/application/port/outbound/review_publication.go`; `internal/adapter/outbound/outbox/{moderation_publications,registry}.go`; `internal/adapter/outbound/persistence/postgres/{review_outbox,review_tx}.go`; producer calls in the accepted lifecycle use cases; matching unit/SQLmock/opt-in PostgreSQL tests; an owning unpromoted `contracts/00006_review_outbox.sql` candidate based on the accepted shared schema. No pkg/outbox core/relay edits, runtime relay startup, active migration/catalog/registry promotion or Notification consumer changes. Candidate numbers reserve nothing. The reviewed baseline lacks the shared core package: its exact narrow adoption must be supplied/accepted by Codex2 and the integration owner, preserving their source and ownership. Fact/domain/port preparation can proceed independently; a compiling adapter to that core depends on that direct handoff, not the entire Foundation branch. Do not copy a relay, silently vendor fixture SQL as active schema, or import the whole M1-13 branch.

Owner decisions: accepted lifecycle/pre-check authority, exact M1-13 schema/registry/transaction bridge, pre-check attempt/result identity and retry semantics, and permanent Analytics failure classification. Never label every failed pre-check “broken”. Internal attempt/dataset/solution IDs stay internal: the reviewed producer validator does not permit ad hoc undeclared payload additions merely because the JSON Schema has `additionalProperties: true`. No content/reasons/comments/testcase material/stdout/diagnostics or staff personal data in events or telemetry.

Required tests: state/all-publications rollback; pass+Pending dual-fact atomicity/sequence; repeated and concurrent command/uncertain-primary recovery with unchanged IDs/bytes; new review cycle same-content order; failed/retry-wait predecessor blocks every cohort type while unrelated streams progress; ACK/status split preserves publication identity; numeric IDs retain exact decimal encoding; wrong schema/source/topic/key/size/correlation rejected; privacy; and later separately authorized actual broker replay/failure tests. SQLmock/isolated core tests do not substitute for owning SQL/broker acceptance or claim exactly-once broker delivery.

## P1-B — distinct proposed historical-detail boundary

Existing proposed contract is `aae00850ccc897f1bd4e698d7bfc9d21af62826e:openspec/changes/integrate-notifications-core/contracts/problem-moderation.openapi.yaml`, SHA256 `904572ec9ae820d154b31c8d546da8e5e7c8df21d7279bf754d5bbabb203be59`. It remains `x-planning-only: true`, **NON-BREAKING candidate**. D04 approves ownership and frontend→Problem direction, not endpoint/fields/security acceptance. This packet does not promote/edit that contract.

Owner acceptance is required for its exact `GET /api/v1/content-reviews/{review_id}/decisions/{decision_id}` behavior: decision → review → typed canonical content → immutable submitted revision, current owning author **or independently authorized current Moderator/Admin**, plus independent current deletion/visibility/TrackAccess checks on every read. Recipient/navigation IDs confer no access. Same historical decision remains immutable across later cycles; access may later be denied.

Missing/foreign/deleted/invisible history returns safe404; a recognized current owner without required supported-track access receives403 without exposing foreign premium existence. Staff full TrackAccess does not replace moderation permission or hidden/reserved visibility policy. Unsupported track/storage/invariant failure fails closed. Response is only IDs, kind, canonical subject string, decision/category/time and plain-text reason/comment; no title, body, reference solution, testcase or staff personal data. Preserve the candidate's changes-requested nonempty comment and rejected nonempty reason/category requirements. `Cache-Control: no-store`; no Notification/Kafka free-text copy or UI detail caching.

Exact proposed paths after contract/lifecycle acceptance: `internal/application/port/outbound/moderation_detail.go`; `internal/application/port/inbound/review/moderation_detail.go` and `internal/application/dto/moderation_detail.go`; `internal/application/usecase/review/get_moderation_decision.go`; `internal/adapter/outbound/persistence/postgres/moderation_detail.go`; dedicated authenticated `internal/adapter/inbound/http/handler/review/get_moderation_decision.go`; tests. Bind immutable history and current owning authorization in one consistent owning read. Reusing admin GetProblem would expose an overbroad payload and foreign-author403, so it is not this implementation.

Router and `envoy/routes.json` adoption, API registry publication and route parity are **separately enumerated and gated after contract acceptance**, not implied by dormant handler source. Preserve existing gateway JWT verification/header replacement/session revocation and private direct-listener containment. Existing Envoy already supports access_token cookie and Bearer clients; no new auth transport, direct header trust or Notification→Problem detail RPC is required. M1-04 design/runtime/access-matrix readiness remains necessary for this new content read path, even with DSA containment.

Outstanding owner decisions: accept exact existing OpenAPI or supply explicit amendments; canonical subject validation (positive decimal int64 Problem string / canonical Quiz UUID); bounded owning reason/comment validation without silent truncation; current staff visibility/permission policy; no implicit historical-deletion exception; and TrackAccess/access-matrix readiness. Test author+staff success for both kinds; foreign/former owner404; revoked/unsupported staff; mismatched review/decision/content/revision; deleted/hidden/reserved/unknown track; owner track403/exact expiry; old immutable decision after later cycles; plain-text/minimized/no-store; safe400/401/403/404/500/503 and non-JSON gateway failures; storage/cancellation/privacy.

## Acceptance and member handoff after applicable source approval

LCQ real SQL must exercise typed/composite FK and current-cycle mismatch; duplicate live cycle; immutable Problem/Quiz revision update/delete/TRUNCATE denial; malformed option/correct-index payload; fourth concurrent cross-kind reservation; command replay/uncertain commit; exact frozen solution/dataset/pre-check binding; stale result after supersession; concurrent claim winner/membership; decision atomicity/uniqueness/replay; deletion/decision/supersession races; staff publish/edit/testcase bypass refusal; canonical public payload+dataset atomic switch; manual format-backfill guard; retained historical/uncertain object references; missing schema/Quiz; malformed authority→UNAVAILABLE rather than undercount; genuine complete empty queues; R01 author changes; R02 timing and coherent concurrent(1,0)→(0,1) observations. Preserve existing Problem/Testcase mutation PostgreSQL suites as regressions, not substitutes. Exact runtime grants and migration-owner integrity need separate tests.

Immediately after source approval the lead reuses the five agents with explicit disjoint file ownership: SA1 review UoW/lifecycle/command persistence; SA2 lifecycle applications and existing application mutation compatibility; SA3 external authority ports/clients under exact accepted native interfaces; SA4 content/Quiz/revision/dataset domain and persistence; SA5 only selected accepted producer/history files. Lead retains shared candidates, existing shared persistence/port seams, planning/evidence, source integration and sole commits. Final per-file allocation is recorded before writes; no concurrent schema/registry/contract edits or agent commits. Ordinary corrections inside that accepted allocation need no new approval.

Member3 PR100 receives immutable owning producer/counts source and exact native/registry/schema/test receipts; B02/B04/B05/B06/B07 stay Member3-owned. Member4 receives the accepted exact detail contract plus endpoint availability and positive/negative/TrackAccess/no-store evidence through the accountable Inbox owner. IDs are navigation only; unavailable detail remains a generic retry/fallback, never authority to disclose/cache text. No PR99/member source, task/evidence or consumer changes are authorized by this packet.

**Decision requested:** review LCQ-D01–D09 and select the exact dormant LCQ source grant; record actual external contract/business decisions or immutable handoffs; select P1-A/P1-B only under their stated acceptance prerequisites. This is one consolidated request, not blanket full M1-07/M1-08 Apply. No SQL/resource execution, schema promotion, listener/network registration, reserved capacity claim, managed activation, merge, deployment or archive is requested. Counts remain UNAVAILABLE until complete authoritative lifecycle coverage is established and accepted.
