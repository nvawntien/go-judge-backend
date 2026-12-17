# P0 executable verification plan

The required-group mapping below is now implemented; test-inventory.md supplies the exact 59 source function names and verification-results.md records actual outcomes. Hosted unit verification and private-server/SQL acceptance remain separate. The SQL/private groups are compiled but unexecuted.

| Required group | Executable test mapping | Evidence boundary |
| --- | --- | --- |
| 1. Both kinds, correct states | `TestReviewDigestQueueEligibility` | Domain predicates for Problem/Quiz; production queue still unavailable until actual lifecycle authority |
| 2. Deleted/Draft/precheck/decided exclusions | `TestReviewDigestQueueExclusions` | Include superseded/current-cycle and ineligible cases, not just a status string |
| 3. Authoritative empty | `TestReviewDigestAuthoritativeEmpty` | Explicit complete coverage required; double/fixture success is not baseline authority |
| 4. Missing Quiz/storage outage | `TestReviewDigestCoverageUnavailable`, `TestReviewDigestStorageUnavailable` | Actual baseline repository must never return successful zero |
| 5. Consistent concurrent transitions | `TestReviewDigestSnapshotConsistencySQL` | Real PostgreSQL separate connections/barriers; one observed queue version for both aggregates |
| 6. Same-request concurrency | `TestReviewDigestConcurrentCreationSQL` | Real PostgreSQL; one binding/snapshot despite competing creators |
| 7. Replay after queue changes | `TestReviewDigestReplay`, `TestReviewDigestReplaySQL` | Stable identity/counts/all time fields; no recount |
| 8. Lost reply/uncertain commit | `TestReviewDigestLostResponse`, `TestReviewDigestUncertainCommitSQL`, `TestReviewDigestAtomicitySQL` | Real primary outcome recovery; committed/rolled-back/blocked outcomes explicitly distinguished |
| 9. Changed binding/day | `TestReviewDigestBindingConflict`, `TestReviewDigestBindingConflictSQL` | Caller/purpose/native due/date; global request identity across days |
| 10. Cutoff/tombstones | `TestReviewDigestWindow`, `TestReviewDigestTombstoneSQL` | Inclusive09:00/exclusive09:15, historical refusal, terminal eviction and no new-day recreation |
| 11. Exact maximum/overflow | `TestReviewDigestCountBounds` | 9007199254740991 exact; either count above bound fails; no huge queue fixture |
| 12. Native precision/stable UUID | `TestReviewDigestNativePrecision`, `TestReviewDigestNativePrecisionSQL` | Submicrosecond round trip, exact response times and canonical nonzero snapshot UUID |
| 13. Invalid UUID/time/access | `TestReviewDigestValidation`, `TestReviewDigestServerAuthentication` | Nil/out-of-range seconds/nanos; zero/noncanonical UUID; no metadata identity bypass |
| 14. Admission/cancel/deadline | `TestReviewDigestServerAdmission`, `TestReviewDigestServerCancellation`, `TestReviewDigestServerDeadline`, `TestReviewDigestServerBudgetExpires` | Saturation releases permits; all repository steps get context; earlier deadlines and maximum2s; no late success |
| 15. Privacy | `TestReviewDigestServerPrivacy`, `TestReviewDigestStorageErrorsSanitized` | Inject sensitive error text and metadata; assert only bounded statuses/telemetry |

SQLmock tests must verify real SQL transaction and rollback paths, binding/evidence scan errors, row-lock ordering and context propagation. They do not satisfy any `SQL` acceptance row. Actual SQL source is opt-in and must explicitly skip when no authorized fixture exists; record that skip, never count it as PASS acceptance.

Prepare private conformance separately as `TestReviewDigestPrivateServerConformance`: real TLS handshakes with trusted/correct Notification, wrong identity, untrusted/expired certificate, missing client cert and method ACL denial; no public/gateway route or existing listener registration. Source compile and direct-call adapter tests do not establish transport conformance or real remote integration. No fixture/listener is executed on the shared host under its current hold.

Allowed local checks: `openspec validate add-community-submission-lifecycle --strict`, `openspec validate --all --strict --no-interactive`, `git diff --check`, exact source/hash inventory, released migration preservation and namespaced scope review. Standard `make test-quick`/`make test` are intentionally skipped because they run prohibited local builds/Compose.

Hosted after authorized source: Go1.25.8 Problem `go test ./...`, `go vet ./...`, `go test -race ./...`; pkg generated-interface compilation through existing CI; permanent M1-06 checks through their existing Node test command; strict OpenSpec and existing CI gates. No runner/workflow changes are authorized. Record exact head and tested merge/base, URLs and outcomes. A proposal-only hosted run verifies repository compatibility, not nonexistent new test source.

P0-S01/S02 correction selection adds `TestReviewDigestEvictionUsesTrustedDatabaseClock`, `TestReviewDigestEvictionAtCutoffAndCommitUncertainty`, `TestReviewDigestApplicationFinalValidationCancellation`, `TestReviewDigestServerFinalValidationCancellation` and `TestReviewDigestServerFinalValidationDeadline` to hosted units. Prepared SQL adds `TestReviewDigestRetentionDatabaseAuthoritySQL` and `TestReviewDigestPreparedEvictionCannotFabricateEvidenceSQL`, plus DELETE/TRUNCATE negatives in existing groups. Real SQL retention authority is actual `pg_catalog.clock_timestamp()`, never the controlled observation fixture clock; SQLmock query/policy verification does not substitute for those gated tests. Exact runtime DELETE/TRUNCATE privilege separation is a separate promotion acceptance gate.
