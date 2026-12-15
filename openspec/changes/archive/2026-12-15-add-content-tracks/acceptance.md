# M1-03 implementation acceptance evidence

Gate 1 approved at cc6b785; independent Gate 2 is still required. Results below are local disposable/unit/adapter verification, not staging or production acceptance. No deploy/archive performed.

## Executed commands

- `scripts/test-content-tracks-migration.sh`: PASS fresh/existing/soft-deleted backfill, full-row/package fingerprints, both CHECKs, repeat Goose, injected SQL failure rollback, non-DSA guarded down, old-writer omitted track→DSA.
- `GOTOOLCHAIN=go1.25.8 make test-db`: PASS four suites plus the read-only inventory fixture, **no required suite skipped**. Includes PostgreSQL 15.6, dedicated Redis 7.2, real loopback HTTP/gRPC adapters and metadata cache. The dedicated fixture explicitly removes CHECKs only for synthetic premium/corrupt data; supported migrations retain them.
- `bash scripts/test-content-tracks-inventory.sh`: PASS compatible DSA/soft-deleted associations, independent provenance digest, exact snapshot binding, missing/unknown/premium historical provenance, unresolved imports and read-only preservation. See [procedure](../../../scripts/content-track-inventory/README.md).
- `TestCatalogRawQueryAcrossRoutes`: PASS 17 inputs × public/own/staff, malformed query returns 400/40000 with zero application calls; encoded identifiers and combined filters preserved. `TestPrivateCatalogAuthenticationPrecedesQueryValidation`: PASS missing credentials remain 401 before parsing.
- Problem `go test ./...`, metadata/cache `go test -race`, Submission `go test ./...` and targeted user/admin/result/adapter/HTTP race suites: PASS.
- Website typecheck/full tests: PASS; rendered `content-tracks.test.ts`: 7/7, both premium states and positive DSA controls.
- `TestServerFirstMetadataCutover`: PASS real RPC old-server/strict-consumer refusal (503) and new-server DSA success. `TestLegacyConsumerIgnoresAdditiveTrackField`: PASS actual legacy protobuf response descriptor ignores field 6. PostgreSQL `schema_cutover_rejects_old_startup` rejects schema 1 expectation and accepts schema 2.
- Formal OpenAPI and schema checks: PASS using validator 0.7.2, `scripts/check-content-track-contracts.py`; gateway generation/parity PASS. Full final repository/CI results are recorded in progress/PR after task 4.3.

Local cutover evidence covers database transitions, version refusal, RPC compatibility and stop/restart of isolated listeners. It does **not** execute managed ingress/drain operations or certify a production fleet. Closed ingress, admitted-work drain, old-Problem stop, migration, new-server verification, consumer upgrade and guarded reverse rollback remain mandatory release-owner steps. The CHECK cannot detect author intent in an ignored old-client input. Incompatible imported premium historical data blocks release and requires Orchestrator scope, never history deletion/reclassification.

## A01–A24 results

| Case | Executed test / command | Result and assertion |
|---|---|---|
| A01 | `TestContentTrackPostgresAccessMatrix/combined_predicates_and_deterministic_pagination` | PASS — DSA intersection and tie order; 25 matches, page 2 returns 5 |
| A02 | `TestContentTrackPostgresAccessMatrix/premium_direct_reads_owner_nonowner_and_staff` | PASS — Hidden/mistakenly Published premium public NotFound and no public total |
| A03 | `TestListMyProblemsRoleAndOwnershipMatrix; TestContentTrackPostgresAccessMatrix` | PASS — Own author and current-role eligibility, including inactive tags |
| A04 | `TestGetProblemRoleAndOwnershipMatrix` | PASS — DSA privileged owner/staff and non-owner denial |
| A05 | `TestContentTrackPostgresAccessMatrix/premium_direct_reads_owner_nonowner_and_staff` | PASS — User owner/non-owner x both visibility states uniform 404 |
| A06 | `website/tests/content-tracks.test.ts; TestContentTrackPostgresAccessMatrix` | PASS — Both premium states inspectable by staff without edit/delete/publish/hide/package/Run/Submit UI; DSA controls retained |
| A07 | `TestCreateProblemRoleMatrix; TestContentTrackPostgresAccessMatrix/real_HTTP_RPC_and_Redis_containment` | PASS — Omitted create yields owned Hidden DSA |
| A08 | `TestPremiumCreateAndMutationsDeniedAllRoles; scripts/test-content-tracks-migration.sh` | PASS — All-role create denial plus separate storage CHECK enforcement |
| A09 | `TestUpdateAuthorizationBeforeTrackConflict; TestContentTrackPostgresAccessMatrix/authorization_before_conflict_is_atomic` | PASS — Authorization before conflict; atomic rejection and target-independent invalid syntax |
| A10 | `TestPremiumCreateAndMutationsDeniedAllRoles; TestContentTrackPostgresAccessMatrix/real_HTTP_RPC_and_Redis_containment` | PASS — Valid premium mutations uniformly forbidden; no conflict oracle |
| A11 | `TestProblemMutationPostgresConcurrency; TestDSAPublicationRetainsPrerequisitesAndIdempotence` | PASS — DSA row-lock concurrency, rollback, hide, publish/idempotence/active tags |
| A12 | `TestPremiumPackageInspectionRequiresCurrentStaffClaims; TestTestCaseMetadataDoesNotSerializeStorageKey` | PASS — Staff package inspection, User denial; metadata omits object key/access |
| A13 | `TestPremiumPackageMutationsNeverStageOrDelete; TestTestcaseMutationPostgresConcurrency` | PASS — Premium no staging/delete, DSA package permissions and transaction regressions |
| A14 | `TestMetadataTrackCacheMatrix; TestContentTrackPostgresAccessMatrix/real_HTTP_RPC_and_Redis_containment` | PASS — Real Redis/RPC cold/warm/corrupt/missing/null/unknown/v1 entries and all-role premium denial |
| A15 | `TestGetProblemAccessMatrix; TestCachedGetProblemPreservesHiddenAccessMatrix` | PASS — DSA visibility checks after cache load and on hits |
| A16 | `TestPremiumAdmissionHasNoExecutionOrDurableEffects` | PASS — All roles: premium Run has zero Judge calls; invalid metadata unavailable |
| A17 | `TestGetCurrentDetailPostgresSnapshots/denied_tracks_leave_no_secondary_data` | PASS — Real owning database: zero Submission/Attempt/Outbox/results after denied requests |
| A18 | `TestGetCurrentDetailPostgresSnapshots/denied_tracks_leave_no_secondary_data; TestGetSubmissionAccessMatrix` | PASS — Empty denied-request history/detail and preserved existing DSA detail/source rules |
| A19 | `TestGetCurrentDetailPostgresSnapshots/denied_tracks_leave_no_secondary_data; TestSubmissionEventsHandlerSendsHubTerminalEventAndIgnoresAttemptMismatch` | PASS — No submission/ticket after denied submit; existing DSA SSE ownership/current-attempt regression |
| A20 | `scripts/test-content-tracks-inventory.sh; TestRejudgeAdminSubmissionCreatesNewAttemptAndJob; TestRejudgeAdminSubmissionOutboxFailureRollsBack` | PASS — compatible DSA including soft-deleted association; imported premium/unknown/unresolved history explicitly STOPs cutover before activation, even with a DSA Problem CHECK; unverified provenance also STOPs. DSA rejudge/outbox unchanged. Migration down refusal is separate rollback evidence, not inventory evidence |
| A21 | `TestGetCurrentDetailPostgresSnapshots/denied_tracks_leave_no_secondary_data; TestGetPublicProfileStatsResolvesAuthOwnedIdentityBeforeSubmissionStats` | PASS — Denied requests add zero stats; existing Auth-resolved public aggregates retained |
| A22 | `TestExactSupportedTracks; TestCacheV2TrackIsMandatory; TestMetadataTrackCacheMatrix; TestContentTrackPostgresAccessMatrix` | PASS — Unknown/reserved/null/missing fail closed without staff bypass |
| A23 | `TestContentTrackPostgresAccessMatrix/real_HTTP_RPC_and_Redis_containment; TestRefreshRejectsSuspendedAndInvalidatedUser` | PASS — Verified role claims and existing Redis cutoff; User credentials deny premium inspection, invalidated old staff credentials 401; no Auth behavior change |
| A24 | `TestGetTestCaseNormalizesCanonicalExecutionLimits; TestApplyJudgeResultStaleOrLegacyAttemptIsAckNoop` | PASS — Existing trusted DSA worker delivery/limits/private-data and AttemptID boundary; no premium job can originate |

## Exact delta scenario coverage

| Capability / requirement / scenario | Executed evidence |
|---|---|
| content-moderation / CM-01 Authoring and moderation roles / Base-role user attempts authoring | PASS — `TestCreateProblemRoleMatrix; TestPublishAndHideRequireModeratorInUseCase` |
| content-moderation / CM-01 Authoring and moderation roles / Contributor attempts a moderation action | PASS — `TestCreateProblemRoleMatrix; TestPublishAndHideRequireModeratorInUseCase` |
| content-moderation / CM-01 Authoring and moderation roles / Missing authenticated identity | PASS — `TestCreateProblemRoleMatrix; TestPublishAndHideRequireModeratorInUseCase` |
| content-moderation / CM-01 Authoring and moderation roles / Actor has an unsupported role | PASS — `TestCreateProblemRoleMatrix; TestPublishAndHideRequireModeratorInUseCase` |
| content-moderation / CM-02 Contributions workspace access and states / Staff opens the Contributor Workspace | PASS — `website/tests/contributions.test.ts` |
| content-moderation / CM-02 Contributions workspace access and states / Guest opens the workspace | PASS — `website/tests/contributions.test.ts` |
| content-moderation / CM-02 Contributions workspace access and states / Base-role User opens the workspace | PASS — `website/tests/contributions.test.ts` |
| content-moderation / CM-02 Contributions workspace access and states / Author opens a Published contribution | PASS — `website/tests/contributions.test.ts` |
| content-moderation / CM-05 Ownership and draft mutation / Contributor mutates another author's draft | PASS — `TestUpdateProblemRoleOwnershipAndPublicationMatrix; TestDeleteProblemRoleOwnershipAndPublicationMatrix; TestUpdateAuthorizationBeforeTrackConflict` |
| content-moderation / CM-05 Ownership and draft mutation / Contributor edits a Published problem | PASS — `TestUpdateProblemRoleOwnershipAndPublicationMatrix; TestDeleteProblemRoleOwnershipAndPublicationMatrix; TestUpdateAuthorizationBeforeTrackConflict` |
| content-moderation / CM-05 Ownership and draft mutation / Staff edits another author's Published problem | PASS — `TestUpdateProblemRoleOwnershipAndPublicationMatrix; TestDeleteProblemRoleOwnershipAndPublicationMatrix; TestUpdateAuthorizationBeforeTrackConflict` |
| content-moderation / CM-12 Admin Console row actions / Lower role opens administrative problem management | PASS — `website/tests/content-tracks.test.ts` |
| content-moderation / CM-12 Admin Console row actions / Console displays both visibility states | PASS — `website/tests/content-tracks.test.ts` |
| content-moderation / CM-12 Admin Console row actions / Premium draft has no publish action | PASS — `website/tests/content-tracks.test.ts` |
| content-moderation / CM-13 Publication / Publish without a testcase package | PASS — `TestDSAPublicationRetainsPrerequisitesAndIdempotence; TestPremiumCreateAndMutationsDeniedAllRoles` |
| content-moderation / CM-13 Publication / Inactive attached tag | PASS — `TestDSAPublicationRetainsPrerequisitesAndIdempotence; TestPremiumCreateAndMutationsDeniedAllRoles` |
| content-moderation / CM-13 Publication / Publish an already Published problem | PASS — `TestDSAPublicationRetainsPrerequisitesAndIdempotence; TestPremiumCreateAndMutationsDeniedAllRoles` |
| content-moderation / CM-13 Publication / Premium publication is denied | PASS — `TestDSAPublicationRetainsPrerequisitesAndIdempotence; TestPremiumCreateAndMutationsDeniedAllRoles` |
| content-moderation / CM-14 Hiding and author editing / Hide a Published contribution | PASS — `TestHidingPublishedContributionRestoresAuthorEditAndDelete; TestHidingAlreadyHiddenProblemSucceedsAndStaysHidden; TestPremiumCreateAndMutationsDeniedAllRoles` |
| content-moderation / CM-14 Hiding and author editing / Hide an already hidden problem | PASS — `TestHidingPublishedContributionRestoresAuthorEditAndDelete; TestHidingAlreadyHiddenProblemSucceedsAndStaysHidden; TestPremiumCreateAndMutationsDeniedAllRoles` |
| content-moderation / CM-14 Hiding and author editing / Hiding does not grant premium author access | PASS — `TestHidingPublishedContributionRestoresAuthorEditAndDelete; TestHidingAlreadyHiddenProblemSucceedsAndStaysHidden; TestPremiumCreateAndMutationsDeniedAllRoles` |
| content-moderation / CM-15 Testcase package permissions / User manages an owned hidden package | PASS — `TestGetTestCaseRoleAndOwnershipMatrix; TestUploadTestCaseRoleOwnershipAndPublicationMatrix; TestDeleteTestCaseRoleOwnershipAndPublicationMatrix; TestPremiumPackageInspectionRequiresCurrentStaffClaims; TestPremiumPackageMutationsNeverStageOrDelete` |
| content-moderation / CM-15 Testcase package permissions / Contributor mutates a Published package | PASS — `TestGetTestCaseRoleAndOwnershipMatrix; TestUploadTestCaseRoleOwnershipAndPublicationMatrix; TestDeleteTestCaseRoleOwnershipAndPublicationMatrix; TestPremiumPackageInspectionRequiresCurrentStaffClaims; TestPremiumPackageMutationsNeverStageOrDelete` |
| content-moderation / CM-15 Testcase package permissions / Other author's package | PASS — `TestGetTestCaseRoleAndOwnershipMatrix; TestUploadTestCaseRoleOwnershipAndPublicationMatrix; TestDeleteTestCaseRoleOwnershipAndPublicationMatrix; TestPremiumPackageInspectionRequiresCurrentStaffClaims; TestPremiumPackageMutationsNeverStageOrDelete` |
| content-moderation / CM-15 Testcase package permissions / Staff replaces a Published package | PASS — `TestGetTestCaseRoleAndOwnershipMatrix; TestUploadTestCaseRoleOwnershipAndPublicationMatrix; TestDeleteTestCaseRoleOwnershipAndPublicationMatrix; TestPremiumPackageInspectionRequiresCurrentStaffClaims; TestPremiumPackageMutationsNeverStageOrDelete` |
| content-moderation / CM-15 Testcase package permissions / Former staff author cannot access premium package | PASS — `TestGetTestCaseRoleAndOwnershipMatrix; TestUploadTestCaseRoleOwnershipAndPublicationMatrix; TestDeleteTestCaseRoleOwnershipAndPublicationMatrix; TestPremiumPackageInspectionRequiresCurrentStaffClaims; TestPremiumPackageMutationsNeverStageOrDelete` |
| content-moderation / CM-15 Testcase package permissions / Staff cannot mutate a premium package | PASS — `TestGetTestCaseRoleAndOwnershipMatrix; TestUploadTestCaseRoleOwnershipAndPublicationMatrix; TestDeleteTestCaseRoleOwnershipAndPublicationMatrix; TestPremiumPackageInspectionRequiresCurrentStaffClaims; TestPremiumPackageMutationsNeverStageOrDelete` |
| problem-catalog / Required problem track / Existing catalog is preserved | PASS — `scripts/test-content-tracks-migration.sh; TestExactSupportedTracks; TestMetadataTrackCacheMatrix` |
| problem-catalog / Required problem track / Supported and unsupported input | PASS — `scripts/test-content-tracks-migration.sh; TestExactSupportedTracks; TestMetadataTrackCacheMatrix` |
| problem-catalog / Required problem track / Missing or unsupported stored classification | PASS — `scripts/test-content-tracks-migration.sh; TestExactSupportedTracks; TestMetadataTrackCacheMatrix` |
| problem-catalog / Track-aware authoring and selection / Legacy authoring remains DSA | PASS — `TestTrackJSONPresenceAndExactValidation; TestUpdateAuthorizationBeforeTrackConflict; TestPremiumCreateAndMutationsDeniedAllRoles; TestContentTrackPostgresAccessMatrix; TestTrackQueryExactAndSingle` |
| problem-catalog / Track-aware authoring and selection / Staff prepares a premium draft | PASS — `TestTrackJSONPresenceAndExactValidation; TestUpdateAuthorizationBeforeTrackConflict; TestPremiumCreateAndMutationsDeniedAllRoles; TestContentTrackPostgresAccessMatrix; TestTrackQueryExactAndSingle` |
| problem-catalog / Track-aware authoring and selection / User cannot manage premium drafts | PASS — `TestTrackJSONPresenceAndExactValidation; TestUpdateAuthorizationBeforeTrackConflict; TestPremiumCreateAndMutationsDeniedAllRoles; TestContentTrackPostgresAccessMatrix; TestTrackQueryExactAndSingle` |
| problem-catalog / Track-aware authoring and selection / Track update preserves classification | PASS — `TestTrackJSONPresenceAndExactValidation; TestUpdateAuthorizationBeforeTrackConflict; TestPremiumCreateAndMutationsDeniedAllRoles; TestContentTrackPostgresAccessMatrix; TestTrackQueryExactAndSingle` |
| problem-catalog / Track-aware authoring and selection / Premium updates never disclose track equality | PASS — `TestTrackJSONPresenceAndExactValidation; TestUpdateAuthorizationBeforeTrackConflict; TestPremiumCreateAndMutationsDeniedAllRoles; TestContentTrackPostgresAccessMatrix; TestTrackQueryExactAndSingle` |
| problem-catalog / Track-aware authoring and selection / DSA ownership denial precedes track conflict | PASS — `TestTrackJSONPresenceAndExactValidation; TestUpdateAuthorizationBeforeTrackConflict; TestPremiumCreateAndMutationsDeniedAllRoles; TestContentTrackPostgresAccessMatrix; TestTrackQueryExactAndSingle` |
| problem-catalog / Track-aware authoring and selection / Invalid update track is independent of target state | PASS — `TestTrackJSONPresenceAndExactValidation; TestUpdateAuthorizationBeforeTrackConflict; TestPremiumCreateAndMutationsDeniedAllRoles; TestContentTrackPostgresAccessMatrix; TestTrackQueryExactAndSingle` |
| problem-catalog / Track-aware authoring and selection / Omitted track filter respects visibility | PASS — `TestTrackJSONPresenceAndExactValidation; TestUpdateAuthorizationBeforeTrackConflict; TestPremiumCreateAndMutationsDeniedAllRoles; TestContentTrackPostgresAccessMatrix; TestTrackQueryExactAndSingle` |
| problem-catalog / Track-aware authoring and selection / Supported premium filter is not authorization | PASS — `TestTrackJSONPresenceAndExactValidation; TestUpdateAuthorizationBeforeTrackConflict; TestPremiumCreateAndMutationsDeniedAllRoles; TestContentTrackPostgresAccessMatrix; TestTrackQueryExactAndSingle` |
| problem-catalog / Track-aware authoring and selection / Repeated track restrictions are rejected | PASS — `TestTrackJSONPresenceAndExactValidation; TestUpdateAuthorizationBeforeTrackConflict; TestPremiumCreateAndMutationsDeniedAllRoles; TestContentTrackPostgresAccessMatrix; TestTrackQueryExactAndSingle` |
| problem-catalog / Public problem visibility / Guest reads a Published problem | PASS — `TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Public problem visibility / Hidden or deleted problem is requested publicly | PASS — `TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Public problem visibility / Beyond LeetCode cannot escape through public discovery | PASS — `TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Combined catalog filters / All restrictions must match | PASS — `TestContentTrackPostgresAccessMatrix/combined_predicates_and_deterministic_pagination` |
| problem-catalog / Combined catalog filters / Track and visibility precede pagination | PASS — `TestContentTrackPostgresAccessMatrix/combined_predicates_and_deterministic_pagination` |
| problem-catalog / Public problem identity and metadata / Listing includes problem content | PASS — `TestCatalogRepresentationPreservesDSAContentAndLimits; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Own-catalog visibility / Contributor reads their own catalog | PASS — `TestListMyProblemsRoleAndOwnershipMatrix; TestListMyProblemsEmptyCatalogAndMissingIdentity; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Own-catalog visibility / Own catalog filters by an inactive tag | PASS — `TestListMyProblemsRoleAndOwnershipMatrix; TestListMyProblemsEmptyCatalogAndMissingIdentity; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Own-catalog visibility / Guest requests an own catalog | PASS — `TestListMyProblemsRoleAndOwnershipMatrix; TestListMyProblemsEmptyCatalogAndMissingIdentity; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Own-catalog visibility / Base User requests an own catalog | PASS — `TestListMyProblemsRoleAndOwnershipMatrix; TestListMyProblemsEmptyCatalogAndMissingIdentity; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Own-catalog visibility / Former staff author loses access | PASS — `TestListMyProblemsRoleAndOwnershipMatrix; TestListMyProblemsEmptyCatalogAndMissingIdentity; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Staff-catalog visibility / Staff reads across authors and visibility states | PASS — `TestAdminListRequiresModerator; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Staff-catalog visibility / Lower role requests staff listing | PASS — `TestAdminListRequiresModerator; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Privileged individual problem visibility / Owner or staff reads a Hidden problem | PASS — `TestGetProblemRoleAndOwnershipMatrix; TestGetProblemRejectsMissingActorAndReportsMissingProblem; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Privileged individual problem visibility / User reads their own Published problem | PASS — `TestGetProblemRoleAndOwnershipMatrix; TestGetProblemRejectsMissingActorAndReportsMissingProblem; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Privileged individual problem visibility / Contributor reads another author's problem | PASS — `TestGetProblemRoleAndOwnershipMatrix; TestGetProblemRejectsMissingActorAndReportsMissingProblem; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Privileged individual problem visibility / Deleted problem is read by staff | PASS — `TestGetProblemRoleAndOwnershipMatrix; TestGetProblemRejectsMissingActorAndReportsMissingProblem; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Privileged individual problem visibility / Premium draft author loses staff role | PASS — `TestGetProblemRoleAndOwnershipMatrix; TestGetProblemRejectsMissingActorAndReportsMissingProblem; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Privileged individual problem visibility / Premium owner and non-owner visibility is uniform | PASS — `TestGetProblemRoleAndOwnershipMatrix; TestGetProblemRejectsMissingActorAndReportsMissingProblem; TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Internal problem metadata visibility / Hidden metadata respects actor visibility | PASS — `TestGetProblemAccessMatrix; TestGetProblemValidatesActorBeforeRepository; TestMetadataTrackCacheMatrix; TestPremiumAdmissionHasNoExecutionOrDurableEffects` |
| problem-catalog / Internal problem metadata visibility / Base User cannot access Hidden metadata | PASS — `TestGetProblemAccessMatrix; TestGetProblemValidatesActorBeforeRepository; TestMetadataTrackCacheMatrix; TestPremiumAdmissionHasNoExecutionOrDurableEffects` |
| problem-catalog / Internal problem metadata visibility / Internal caller omits or supplies invalid identity information | PASS — `TestGetProblemAccessMatrix; TestGetProblemValidatesActorBeforeRepository; TestMetadataTrackCacheMatrix; TestPremiumAdmissionHasNoExecutionOrDurableEffects` |
| problem-catalog / Internal problem metadata visibility / Internal caller has the retired role | PASS — `TestGetProblemAccessMatrix; TestGetProblemValidatesActorBeforeRepository; TestMetadataTrackCacheMatrix; TestPremiumAdmissionHasNoExecutionOrDurableEffects` |
| problem-catalog / Internal problem metadata visibility / Warm metadata never grants premium access to another role | PASS — `TestGetProblemAccessMatrix; TestGetProblemValidatesActorBeforeRepository; TestMetadataTrackCacheMatrix; TestPremiumAdmissionHasNoExecutionOrDurableEffects` |
| problem-catalog / Internal problem metadata visibility / Premium Run has no execution | PASS — `TestGetProblemAccessMatrix; TestGetProblemValidatesActorBeforeRepository; TestMetadataTrackCacheMatrix; TestPremiumAdmissionHasNoExecutionOrDurableEffects` |
| problem-catalog / Internal problem metadata visibility / Premium Submit has no durable effect | PASS — `TestGetProblemAccessMatrix; TestGetProblemValidatesActorBeforeRepository; TestMetadataTrackCacheMatrix; TestPremiumAdmissionHasNoExecutionOrDurableEffects` |
| problem-catalog / Internal problem metadata visibility / Verified role claims and invalidated credentials | PASS — `TestGetProblemAccessMatrix; TestGetProblemValidatesActorBeforeRepository; TestMetadataTrackCacheMatrix; TestPremiumAdmissionHasNoExecutionOrDurableEffects` |
| problem-catalog / Catalog ordering and totals / Results span pages | PASS — `TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Catalog ordering and totals / Page exceeds the matching results | PASS — `TestContentTrackPostgresAccessMatrix` |
| problem-catalog / Catalog ordering and totals / Equal creation times span pages | PASS — `TestContentTrackPostgresAccessMatrix` |

All 70 added/modified delta scenarios are mapped. Test groups include both new assertions and existing unchanged DSA regressions; mapping is not a claim of full entitlement or arbitrary imported-history sanitization.

## Fixture corrections retained as evidence

Early disposable tests failed on readiness probing the temporary initialization socket,
GORM's default Hidden fixture state and explicit-ID sequence setup. The readiness
probe now uses final TCP service readiness; fixtures explicitly set requested visibility
and allocate ordinary sequence IDs without granting extra sequence privileges. A test
protobuf import path typo was corrected. Website JSX/type and pagination-fixture
errors were corrected before the passing runs. No runtime guard, database CHECK,
authentication boundary or acceptance requirement was weakened to make tests pass.

## Final local gates

`GOTOOLCHAIN=go1.25.8 make test` PASS: Go tests/vet/race, benchmark checks, website typecheck, 627 tests in 25 files, production build, Compose, OpenSpec 12/12. `make test-db` separately PASS all four required suites without skips. Unit-module test invocations do not substitute for these explicit database runs.

Website `npm run lint` PASS with six existing warnings in unrelated files; tooling-format PASS. `python3 envoy/tests/integration.py` PASS 12 tests, with one optional old-gateway differential comparison skipped. Gateway generation/parity PASS. Formal OpenAPI/schema fixtures, generated protobuf `--check`, whitespace against authoritative base, affected doc links and 70-scenario/24-case mapping/scope audit PASS. New behavior is tested locally, not deployed; exact-head hosted CI is recorded in PR/final handoff.

Final decoder review found Go case folding/last-duplicate semantics could erase supplied track presence. Added TestTrackJSONCannotEraseClassificationThroughAliasesOrDuplicates and extended strict cache tests to reject aliases/duplicate mandatory members, preserving unknown optional cache fields. DTO/cache/metadata race tests, formal contracts, full make test and all four no-skip PostgreSQL suites were rerun after this correction and passed. This is strict input/cache validation within the approved fail-closed scope, not a new content capability.

## Gate 2 Round 1 correction evidence

G2-01: all three handlers now use one error-aware RawQuery validator before
binding or application calls. Regression cases include malformed escapes,
valid-plus-malformed duplicates in both orders, semicolon-invalid queries,
malformed keys/other filters, valid encoded identifiers and combined filters.
Existing authentication middleware and PostgreSQL DSA visibility assertions remain.

G2-02: the previous A20 citation established rollback refusal and DSA rejudge,
not the historical inventory gate; that claim is corrected above. The owning
Problem export includes soft-deleted rows; Submission exports every historical
identity/title-digest group. The offline verifier requires externally reviewed
provenance tied to exact snapshots. A disposable imported premium title attached
to a DSA Problem explicitly stops activation; unknown/missing provenance cannot
be inferred safe. Exports use SELECT-only credentials/read-only transactions;
verification preserves all rows. Synthetic test manifests attest only known
fixture seeds. No real inventory, managed drain/stop, activation or deployment has
been performed. Such evidence remains a separate release-owner prerequisite.
