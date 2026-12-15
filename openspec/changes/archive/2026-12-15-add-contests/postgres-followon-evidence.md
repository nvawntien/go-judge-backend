# Exact-source Contest follow-on PostgreSQL evidence

Task1.4 verification; no Task2.1 SQL acceptance is implied.

- Actual user resource answer: “Authorize this exact one-shot campaign.” [Recorded decision](https://github.com/nvawntien/astracode/pull/116#issuecomment-7592485108), resolving exact request7592052068. This one-shot grant is consumed.
- Actual source: `a6f7bc36bfc265e570c65ac8f8d69c9eabd772f8`. Controller: `5e35a9a092c491ab369bc67ea41556e96bed49c3`, creation-only branch `campaign/contest-sql-a6f7bc36-once`, workflow `.github/workflows/contest-sql-campaign-a6f7bc36.yml` SHA256 `dd804fe2ee3baeaf45c810e0a59bb6d511cdd721480b4b631b2ff2cee944516d`.
- [Actual run48590628041 attempt1/job149309207077](https://github.com/nvawntien/astracode/actions/runs/48590628041/job/149309207077); [full log API](https://api.github.com/repos/nvawntien/astracode/actions/runs/48590628041/logs). SUCCESS; recipe elapsed26seconds/exit0; job48seconds. No rerun. Go1.25.8, PostgreSQL15.6 image resolved to `sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec`, network=none, TCP disabled, dedicated non-superuser fixture role/private Unix socket.
- All five approved SHA256 checks matched. GitHub incorrectly labels the two `authority_*_test.go: OK` checksum output lines as error annotations because of its log-matching heuristic; all checksum commands, steps and the job succeeded. No test failure is hidden.

| Frozen input | SHA256 |
| --- | --- |
| candidate/schema.sql | 7ca8d0b43e5eeea16f056dc76c30d38e291d0dd54aa35ee92f6e5ba49969cd87 |
| candidate/verify.sh | 1d1eb1e3289e94f54b4dbde4a4913c80d373b08cc9f7a179c169fd62471062ae |
| candidate/campaign.md | fe00abde3c9f45608cac48713d020f63f5f46ba8459e67fdb9d7c8650fdec64e |
| internal/adapter/outbound/postgres/authority_sql_test.go | a08d02d2a44ecaa9c4322783402c82a181b1d3ecf862b939ff91609d8085ea99 |
| internal/adapter/outbound/postgres/authority_cutoff_sql_test.go | dbbe43a871e321ac9a9424113e7337c6d5105fc333857f7969f3f893e8a34e79 |

All paths above are under services/contest. Actual non-skipped PASS results:

- TestAuthorityPostgreSQLLockWaitCrossingStart (4.06s): real advisory waiter observed before start; lock held through database cutoff; post-lock ContestStarted denial.
- TestAuthorityPostgreSQLRepeatedRollbackAndRecovery (0.06s): two grant rollbacks and two outcome rollbacks preserve absence/unchanged durable grant, then same binding/evidence commits.
- TestAuthorityPostgreSQLRecoversGrantOutcomeAndSeal (0.05s).
- TestAuthorityPostgreSQLRaceOrders (0.44s): reschedule, seal, competing-attempt and predecessor-outcome, each reverse=false and reverse=true (eight subtests).
- TestAuthorityPostgreSQLPredecessorChainR01 (0.20s): deferred, absent, cycle and foreign (four subtests).

Independent preflight and postflight each report processes=0, containers=0, scratch_paths=0. Recipe separately reports disposable container and socket cleanup verified. All5suites/12subtests PASS, no SKIP or FAIL. Original accepted a474532d run48301057515 remains preserved; it was neither replayed nor relabeled.

Codex10 independent source PASS7592214420 applies to the added170-line test file. Actual hosted source48587755688 compiled/listed both new groups against identical Contest subtreef7d4dcf4; final db6587aa hosted CI/Contest/OpenSpec all passed. Compilation-evidence reconciliation is PR1167592420907; no extra peer or cross-tool verdict is fabricated.

This establishes the remaining Task1.4 composed SQL evidence. It does not establish physical execution/commit cutoff, production role safeguards, Task2.1 scheduler/outbox owning SQL, native private security, managed readiness, staging, protected merge, archive or activation.
