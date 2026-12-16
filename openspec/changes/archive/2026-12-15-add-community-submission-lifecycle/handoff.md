# P0 counts dormant source handoff

Authority: actual Orchestrator P0-COUNTS-01 bounded source Apply for planning head `c97680613e085b6b59e83872f925067f6f8b08c7`, independent ChatGPT coordinator Gate 1 PASS, with P0-R01/P0-R02. Base `93dd209ebc9eef85680711887c3d43d8b678e8b8`; branch `feature/add-community-submission-lifecycle`; draft [PR114](https://github.com/nvawntien/astracode/pull/114). Exact committed source and hosted results are recorded in the verification evidence supplied with this handoff.

The execution addendum at reviewed `d8e302faa83f4387e4f13c6ac4bd0197cef47c5b` authorizes P0-S01/S02 corrections. Current candidate/source hashes supersede the earlier snapshot candidate hash; the frozen native bytes and both released migrations remain identical. Corrected source must receive its own hosted evidence and focused independent re-review. Checkpoint B's LCQ-01 packet remains a proposed separate business source boundary, not an extension of this source approval.

## Implemented source

- Domain/application: canonical nonzero UUIDs, exact native seconds/nanoseconds, current recovery-day09:00/exclusive09:15 policy, fixed counts purpose and authenticated caller binding, exact0..9007199254740991 counts, immutable evidence validation, injectable clock and no retry loop. Waiting-item predicates have no current author eligibility/activity/entitlement filter (P0-R01).
- PostgreSQL: globally keyed immutable binding committed before materialization; primary row locking before any first observation/replay; snapshot UUID/count/time/MVCC evidence atomically materialized; raw storage errors sanitized; uncertain binding/materialization commits return unavailable and later same-ID primary recovery reads the outcome. Permanent identity tombstones survive evidence eviction and day changes. Seconds/nanoseconds are integer columns, never a lossy timestamp round trip.
- Observation boundary: statement-start lower boundary and in-statement observation time must both fit the recovery window; no pre-window snapshot can be relabeled with a later time (P0-R02). Database and application clock checks surround materialization; precommit and postcommit cutoff races refuse successful responses. No time sample is represented as commit time.
- Dormant gRPC: exact approved generated interface, verified client certificate chain/leaf/URI and operation access, finite1..64 admission, maximum2s child deadline/earlier caller deadline, cancellation, wire validation and bounded error messages. No logger/telemetry export. No runtime registration/listener/config change.
- P0-S01: database-trigger retention from real `pg_catalog.clock_timestamp()`, immutable empty/preexisting evidence on prepared/ready eviction, canonical tombstones and a TRUNCATE guard. `EvictExpired` ignores the observation fixture clock. Exact non-owner runtime grants and DELETE/TRUNCATE/DDL/trigger-bypass denial remain promotion gates.
- P0-S02: immediately-before-success cancellation/deadline guards after final application validation and after gRPC response construction, with deterministic final-clock regressions and permit-release assertions.

`NewReviewDigestRepository(primary, clock)` deliberately installs only unavailable queue coverage. Success-capable queue injection is unexported and used only by package-local tests. The baseline lacks authoritative moderation/Quiz business persistence. Candidate snapshot SQL is not active, and this source **is not a functioning counts dependency**.

## Native provenance and migration candidate

Only these approved files were copied byte-for-byte from immutable `a6f50dc24622d594d88d6e888241de7d50aa265f`, coordinated through existing Issue94. No generator, field/comment edit, registry/ledger overwrite or whole Central import was used. Classification: **NON-BREAKING**.

| Artifact | SHA256 |
| --- | --- |
| `proto/problem/v1/review_digest.proto` | `f8d4cc0a3f57b592eac6b7859bbfa93117c5c8861dfa45dae628dd6d0f7a3d8e` |
| `pkg/pb/problem/v1/review_digest.pb.go` | `4b719ff1ebd4484c0f4e1f5d1710721b137c4fa64fb3cbba27142c67bc9eee4e` |
| `pkg/pb/problem/v1/review_digest_grpc.pb.go` | `f190ae97210446fd039cfa98b4edd25913324d868762c80cc06dc89db4fa5b3a` |

Snapshot candidate: `contracts/00003_review_digest.sql`, not in the active migration directory; no version is reserved/promoted/executed. Full source/candidate hashes are in `source-sha256.txt`. Released migrations remain `af5a27fa4937f70bfe3e991f3ede5146211575e4a19f2fa494d130c6e32e9edf` (00001) and `bd85a98f68abbf40dd8c5dfe52c18d155b803ba591ff7c66dc89e1241aef5ae2` (00002). Expected versions are unchanged.

## Consumer adoption

Member3 keeps the accepted counts-r2 client and its source/restart retry budgets; no B04/B05 task is completed here. Codex4 can inspect/adopt the three exact native files through the existing narrow provenance-preserving path; they are the original approved bytes, not a new contract revision. Do not import this branch's ledgers over member records or merge whole PR104/112/Foundation.

For source review only, composition would connect the owning primary `*sql.DB` to `postgres.NewReviewDigestRepository`, then `application/usecase/reviewdigest.New`, then `grpc.NewReviewDigestServer` with trusted certificate workload URI/admission/clock configuration. Nothing in this handoff authorizes registering that adapter or calling it through the current public/internal listener. Continue approved client/double work until an actual private endpoint and authoritative lifecycle coverage are independently accepted.

## Remaining gates

1. Accept and implement the minimum concrete [lifecycle/Quiz scope](lifecycle-quiz-scope.md): real reviewable Quiz revisions, pre-check/reference-solution authority, admission and all Problem/Quiz claim/decision/delete/current-cycle mutation paths. Then replace unavailable coverage with the reviewed one-statement query and invariant checks. This follow-up scope is proposed, not approved.
2. Review/promote the candidate through owning migration policy and establish retained tombstone capacity/operational bounds. No active migration or capacity claim follows from source tests.
3. Execute prepared PostgreSQL and private-TLS conformance fixtures under their own exact resource authority. Controlled fixture clocks and synthetic queue tables prove persistence/SQL mechanics only, not complete production lifecycle coverage.
4. Establish real private mTLS trust/hostname/rotation/workload identity/method ACL and independent database/admission capacity; obtain actual remote/security integration acceptance before listener activation.
5. Obtain focused independent source review and the normal protected lifecycle gates. No deployment, merge, activation, staging or archive is authorized here.

P1 moderation producers must reuse permanent M1-06 `content-review` and Codex2's M1-13 relay; no producer/relay is implemented here. Historical detail still requires acceptance of its existing proposed owning contract. PR99, Member4 A04 and all member evidence remain unchanged.


## Corrected immutable checkpoints

Checkpoint A is **c6dcaaee208629a2fed39407110ca59cad7508e1** (P0-S01/S02). Checkpoint B is **b981faf246677ae93a82c7d3b4b563a1ba40f465** (LCQ-01 packet); it changes no implementation artifact from A. Hosted combined-head CI48290277433/OpenSpec48290276736 succeeds19checks/3conditional skips, actual merge0d41d38c775d4091664ebc613863c51f8ffb5065 into93dd209e. Current hashes/test selection and actual evidence supersede the earlier source checks, retained historically in verification-results.md.

Source correction candidate hash is97399e5bf680af28097edc9f8a29d296b182f64e56e9a9bf8670bf6599611c22. Prepared17 SQL groups/private TLS remain unexecuted; exact non-owner grants and SQL/private integration remain acceptance gates. Counts remain unavailable. Review the unchanged frozen native bytes through the existing narrow adoption path, not the whole branch as active infrastructure.

A focused independent re-review is requested through PR114 comment7549423868, Issue94 comment7549424503 and PR100 comment7549425229. LCQ-01 decisions/source Apply are separately requested through Issue94 comment7549314663 and PR114 comment7549315501; their packet was prepared concurrently and does not inherit P0 approval. Member3/Member4 source/tasks/evidence and Codex2 relay ownership remain unchanged.

## Approved dormant LCQ source handoff

Tested immutable source b1f31afba9c675d4b94f7138e8e38ca31af86801;9 new hashes in dormant-source-sha256.txt, original19 correction artifacts unchanged. CI48589267356/OpenSpec48589267369:19SUCCESS/3conditionalSKIPPED; exact merge/base/results in verification-results.md and evidence/hosted-lifecycle-source.txt. New source focused review request PR114:7592352557; original correction Codex10 PASS7592142958 remains separately scoped.

Adopt immutable domain values and internal QuizRevisionWriter only as dormant owning components. `postgres.NewQuizRevisionWriter(existing *sql.Tx)` returns an application-port writer whose Save persists content_revisions plus complete quiz_revisions within that exact caller transaction. A matching Quiz anchor/schema must already exist through separately accepted promotion. Caller owns current author/track permission, locks, transaction commit and full rollback on ANY error; success is not admission or a commit receipt. No autocommit, retry, public read or runtime registration. Driver errors are sanitized and cancellation propagated.

Candidate schema/rollback-only SQL tests are partial and UNEXECUTED. Filenames reserve no migration versions. Dataset/source truth, real roles/constraints/concurrency and complete legacy writer/backfill cutover still require actual acceptance. Policy helpers neither verify external authority nor prove database concurrency. External D01/D02/D04/D06 and tasks6.3–6.5 remain pending; Counts remains UNAVAILABLE. P1 producers/history require separate scope/contract prerequisites and shared outbox adoption. No Notification consumer/member evidence or activation changed.


## Current Notification-only handoff

Verified implementation source40e90f9efd9ed4ac227a22025a919c122caa3865 has CI48600192071/OpenSpec48600188952 SUCCESS19checks/3conditional skips. Use the scoped producer/detail/transaction sources and exact83-input notification-acceptance-manifest.json, retaining the listed independent Codex6 verdicts and all unexecuted-resource distinctions. P1-A/P1-B dormant source task criteria are complete20/23; actual authority/writer/Counts tasks6.3–6.5 remain open.

The exact approved historical target is now narrowly copied to contracts/problem-moderation.openapi.yaml (SHA904572ec9ae820d154b31c8d546da8e5e7c8df21d7279bf754d5bbabb203be59), without promoting its planning-only contract or registering a route. Missing current staff/visibility/TrackAccess authority returns unavailable. Codex3/Member3 may consume reviewed contract/source and fallback behavior, never infer deployed endpoint or Counts readiness.

Codex2 owns current missing external-contract routing/central migration allocation; Codex9 owns the one shared preparation/image verifier. The consolidated notification-acceptance-request.md is a proposed source-bound operation, not an executable grant. The existing controller must explicitly enroll the new Problem slice and pass focused review/preflight; no duplicate controller, old grant reuse or operation was created here. Preserve earlier shared Outbox SQL evidence only for identical accepted inputs; new owning bridge/Counts/private SQL is not that acceptance.


## December11 final-sprint increment — task6.4

Internal `ReviewTransaction.Supersede` conditionally retires the exact current live Problem/Quiz cycle and releases its reservation in the existing owning UoW. Frozen inputs, claim evidence, public/current pointers and original publication bytes remain retained. Same-command replay returns the original retired-review ID without rerunning writes; stale/terminal/binding/storage/cancellation failures latch rollback even if ignored. Explicit caller authorization is required before entry; no timeout-based release or public activation is added.

Local baseline `make test-quick` and final `make test` PASS; full includes627website tests/build and16strict OpenSpec items. These repository commands used installed Go1.27.0-X:nodwarf5/Node25.9.0; additionally the owning Problem module passed test/vet/race with explicit `GOTOOLCHAIN=go1.25.8`. Focused source tests: `TestReviewSupersedeAtomicityAndReplay` (both kinds) and `TestReviewSupersedeRollbackEvenWhenIgnored` (10 cases). Independent focused Codex source review PASS, without SQL/runtime acceptance. `TestReviewSupersedePostgres` compiles but SKIPS without the existing isolated fixture; prepared precheck/Pending/claimed queue/retention/replay scenarios are UNEXECUTED. Existing frozen manifests and consumed grants are unchanged and do not cover this successor.

Dependencies: existing candidate00004/00005 lifecycle storage and owning UoW, accepted explicit mutation authorization; no new API/event/native contract, migration, environment variable, service registration, gateway route or flag. Existing runtime migration promotion still requires Codex1 allocation. D01/D02/D04/D06 and full mutation/backfill/Counts authority remain blockers; tasks stay20/23. Codex1 received the request at PR112comment7623600143; Codex2 Platform/CI/CD ownership is preserved. No deployment change was identified.

Fixture smoke (pending actual execution): admit a frozen cycle, pass/claim it, explicitly supersede, verify reservation0 and removal from waiting counts while history/public pointers/publications remain byte-identical, replay the same command, then reject a new supersession command against the terminal cycle. This is not an executed end-to-end product smoke or a completed production capability.


## Focused actual PostgreSQL verification — December11

Current user instruction authorizes focused local SQL on existing infrastructure. Existing cached PostgreSQL15.6, official Goose3.30.0 migration image and current Go1.25.8 static test binary were used; no runner/framework or shared tooling was added. Each owned fixture retained1CPU/512MiB/zero additional swap/256MiB tmpfs and loopback-only publication; final container absence was verified. Successful lifecycle phase4s; digest phase8s.

PASS:00004 immutable-revision acceptance;00005 lifecycle transaction acceptance; `TestReviewLifecycleSQLProducerConformance` (7parents/11leaves); `TestReviewSupersedePostgres` (all3states);00007 legacy backfill/replay and nonowner privilege scripts; all17 `TestReviewDigest.*SQL` groups, without skips. Existing atomic publication, exact category binding, replay, reservation release, audited membership, precision and real database retention boundaries were exercised. Synthetic queue/admission/precheck fixtures are explicit; real external authority, public Counts, full writer cutover, Kafka/private transport, negative legacy corruption matrix and deployment remain unaccepted.

Preserved failures: initial temporary copied migrations had0600 permissions inaccessible to the migration image; fixed copied permissions only. pgx then rejected `service=''` because it explicitly requests a named service; two test binders now clear PGSERVICE and retain explicit endpoint/credentials. Docker NAT correctly failed the test's server-loopback identity guard; running the static binary in the existing PostgreSQL network namespace preserved that guard and passed. All failed fixtures were removed before the diagnosed successor run. Frozen manifests/old grants are unchanged and do not claim these new results.
