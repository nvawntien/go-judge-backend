# Executable test inventory

All names are actual source functions. Ordinary hosted test/race selects the48 unit groups;17 SQL groups and1 private TLS group remain separately gated. Compilation or skip is not SQL/private acceptance. P0-S01/S02 adds5 unit and2 SQL groups to the reviewed baseline.

| Source | Test | Selection |
| --- | --- | --- |
| `services/problem/internal/adapter/inbound/grpc/review_digest_private_test.go` | `TestReviewDigestPrivateServerConformance` | Private TLS fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerConfiguration` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerAuthentication` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerValidation` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerNativePrecision` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerExactMaximum` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerExclusiveCutoff` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerAdmission` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerDeadline` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerCancellation` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerBudgetExpires` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerFinalValidationCancellation` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerFinalValidationDeadline` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerPrivacy` | Hosted unit selection |
| `services/problem/internal/adapter/inbound/grpc/review_digest_test.go` | `TestReviewDigestServerRejectsInvalidEvidence` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestQueueFilteringSQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestAuthoritativeEmptySQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestSnapshotConsistencySQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestConcurrentCreationSQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestReplaySQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestNativePrecisionSQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestUncertainCommitSQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestBindingCommitUncertainSQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestStorageOutageSQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestAtomicitySQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestBindingConflictSQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestTombstoneSQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestRetentionDatabaseAuthoritySQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestPreparedEvictionCannotFabricateEvidenceSQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestImmutableEvidenceSQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestDatabaseClockDisagreementSQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_sql_test.go` | `TestReviewDigestStatementTimingSQL` | SQL fixture: prepared, opt-in, unexecuted |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestCoverageUnavailable` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestStorageUnavailable` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestStorageReplayPrecision` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestStorageBindingConflict` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestDatabaseClockDisagreement` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestStatementTiming` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestStorageCommitUncertain` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestStorageCutoffRace` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestStorageTombstone` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestStorageCancellation` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestStorageErrorsSanitized` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestBindingCommitUncertain` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestPostCommitCutoff` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestEvictionUsesTrustedDatabaseClock` | Hosted unit selection |
| `services/problem/internal/adapter/outbound/persistence/postgres/review_digest_test.go` | `TestReviewDigestEvictionAtCutoffAndCommitUncertainty` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestReplay` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestLostResponse` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestBindingConflict` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestAuthoritativeEmpty` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestApplicationCountBounds` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestCoverageUnavailable` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestStorageUnavailable` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestClockDisagreement` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestCutoffDuringStorage` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestApplicationValidation` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestApplicationCancellation` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestApplicationFinalValidationCancellation` | Hosted unit selection |
| `services/problem/internal/application/usecase/reviewdigest/get_waiting_review_counts_test.go` | `TestReviewDigestApplicationFailClosedConfiguration` | Hosted unit selection |
| `services/problem/internal/domain/reviewdigest/queue_test.go` | `TestReviewDigestQueueEligibility` | Hosted unit selection |
| `services/problem/internal/domain/reviewdigest/queue_test.go` | `TestReviewDigestQueueExclusions` | Hosted unit selection |
| `services/problem/internal/domain/reviewdigest/review_digest_test.go` | `TestReviewDigestValidation` | Hosted unit selection |
| `services/problem/internal/domain/reviewdigest/review_digest_test.go` | `TestReviewDigestWindow` | Hosted unit selection |
| `services/problem/internal/domain/reviewdigest/review_digest_test.go` | `TestReviewDigestCountBounds` | Hosted unit selection |
| `services/problem/internal/domain/reviewdigest/review_digest_test.go` | `TestReviewDigestNativePrecision` | Hosted unit selection |

## Approved dormant LCQ follow-up (separate from prior66 functions)

Eight new domain groups: `TestQuizRevisionImmutable`, `TestQuizRevisionValidation`, `TestQuizRevisionByteBoundaries`, `TestFrozenReviewInputBinding`, `TestReviewReservationCrossKindLimitAndUncertainty`, `TestReviewReservationBindingAndIsolation`, `TestReviewLifecycleTransitionTopology`, `TestReviewReservationCreationAndCorruption`.

Four new SQLmock adapter groups: `TestQuizRevisionWriterCallerOwnsTransaction`, `TestQuizRevisionWriterPartialFailureRequiresOwningRollback`, `TestQuizRevisionWriterValidationAndCancellation`, `TestQuizRevisionWriterFinalCancellation`. These prove parameter/transaction/error/cancellation behavior only, not actual database acceptance.

Candidate actual SQL acceptance is a separate rollback-only `contracts/00004_review_lifecycle_acceptance.sql` script, parsed but UNEXECUTED. Original17 PostgreSQL groups/private TLS fixture remain unexecuted. New source manifest: dormant-source-sha256.txt; original19-artifact correction manifest unchanged.


## Current Notification dependency selection

Source40e90f9e executes ordinary new producer/history/command/claim/decision/retention/queue-audit unit and SQLmock groups in the successful owning Go1.25.8 package checks. Actual opt-in TestReviewLifecycleSQLProducerConformance is prepared with seven parents/eleven leaves, including four composed category cases and actual relative Counts across precheck/Pending/claim/decision; it skips without its separate exact fixture opt-in and is NOT PostgreSQL acceptance. The unchanged seventeen snapshot SQL groups and limited TestReviewDigestPrivateServerConformance TLS identity/method fixture also remain unexecuted. Manifest/request identify exact test names, flags, scripts, expected negatives and remaining transport/security gates without claiming skipped cases PASS.
