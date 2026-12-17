# progress.md — add-notifications-core

## Verified state
- Codex1 branch codex1/foundation-f02 continues authoritative PR95d8d60130; accepted candidate/source reviews preserved. F02 owning SQL/source correction accepted9/9; managed binding/lifecycle remain open.
- Promoted00003 source79833d00 is byte-identical to accepted candidate SHA25613cdd52ee4df55e3a561dfd5c5a3f33d29303bef9b230f43f3f0f4cfc018dabd; SchemaVersion3. Frozen00001/00002 hashes unchanged; Coordination00004/Delivery00005 reserved.
- Baseline d8d60130 Go1.25.8 make test-quick PASS. Full source52b1250e GOTOOLCHAIN=go1.25.8 NODE_OPTIONS=--no-experimental-webstorage make test PASS, including668frontend/build and strict23/23.

## Last session
- User explicitly authorized necessary focused local PostgreSQL execution; used existing supervisor, local pinned15.6 image, official Goose3.30.0, one bounded tmpfs container at a time. No Azure/S3/benchmarks/new runner.
- Source4b1de7fb baseline SQL PASS: TestFoundationEffectTargetBaselineAmbiguityReproduction commits BOTH ambiguity orders; candidate Up rejects23514, complete pg_dump schema/data/ledger unchanged.
- Source4b1de7fb repair SQL PASS: TestFoundationEffectTargetInsertCandidate, TestFoundationEffectTargetInsertConcurrencyCandidate (12histories), TestFoundationEffectTargetGuardPermissionsCandidate. Down refused atomically; repeated Up no-op.
- Source66b91f65 TestEffectTargetGuardStartupACL PASS18cases including PUBLIC/table/column/group/predefined-role/helper ownership/definer/search_path negatives.
- Source52b1250e promoted Foundation SQL PASS: TestFoundationSchemaInvariants, TestFoundationInvariantBindings, TestFoundationEffectOrigins and TestFoundationVersionMismatch against4.
- One intermediate promoted-source run79833d00 failed only legacy harness hardcoded mismatch3; corrected to expected+1 and reran changed fixture. Failed receipt retained; no failure relabeled PASS.
- All5invocations independently removed their containers and verified absence; baseline6.626628s. Fixture roles exclude private guard; startup rejects effective guard privileges/missing evidence.
- Active independent scoped review caught missing ACL enrollment/group; corrected in eb6b782d/66b91f65 and actual SQL passed. Final promotion source52b1250e active independent review PASS; unchanged candidate review not reopened.

## Broken or unverified
- Focused release/schema correction b466bdc0 reuses adf3700f unchanged: release/policy30PASS, exact-schema smoke/recovery10PASS; only4code/test files, no F02/migration/SQL changes. Codex2 disposition requested in Issue94 comment7624730757; final ChatGPT merge PASS pending.
- Codex2 explicitly allocated ONLY guard-revoke hunk (Issue94 comment7624212143); implemented db6e41d0. Actual TestManagedRuntimeRoleSQL PASS13subcases; sixth fixture cleaned/absence verified. Release/smoke binding adf3700f stays Codex2-owned.
- Managed schema3 profile/catalog/release adoption and target-head CI remain pending; source promotion/local SQL are not managed/deployment/staging acceptance. F-READY remains null.
- Required eligible formal/cross-tool/last-push protected review and normal merge/staging/archive/postmerge remain separate; no self-approval or deployment.

## Next action
- Publish reviewed repair/promotion and actual SQL results on existing PR95; send verified guard-revoke commit to Codex2 for selective managed adoption.
- Integrate minimum existing Inbox/Realtime source in separate worktree from authoritative PR11251f4da9e; preserve Codex3 source/contract/security and frontend builder flag.
- Selectively adopt Digest eb97e4f6 only after Foundation/Coordination/Member3 dependencies, never whole inherited PR126. Codex7 continues Community/Quiz independently.

## Notes for reviewer
- Existing source/task acceptance stays historical; no consumed hosted campaign replay or old-grant transfer. Detailed actual local receipts remain under /tmp/codex1-f02-{baseline,repair,startup,promoted,promoted-fixed}-*.

## 2026-12-13 — Foundation staging and lifecycle

PR95 merged at `e0cca3ab9e8d2e6b22a9a7ee52f835714a724e0a` after the [designated review](https://github.com/nvawntien/astracode/pull/95#issuecomment-7625023759) and [hosted CI](https://github.com/nvawntien/astracode/actions/runs/48811818114). The central ledger adopts the retained Foundation receipts from `fedca729`. All nine source tasks were already complete.

The [first trial](https://github.com/nvawntien/astracode/pull/220#issuecomment-7668346466) did not establish acceptance. The disabled Pod started twice before observation. Its deleted container log was unavailable. The [corrected operator](https://github.com/nvawntien/astracode/pull/220#issuecomment-7668367585) bound the Ready container identity and restart count before and after each snapshot. Both grants are consumed. PR220 must never merge.

The [S2 receipt](https://github.com/nvawntien/astracode/pull/220#issuecomment-7668410085) records the canonical digest, reviewed profile, three matching snapshots covering 11 tables at schema 4, clean shutdown and automatic replacement. Restoration completed at 71 seconds on `e7251dd4de8e2449e227b84a070fa10a2509c35a`. All 33 Core samples passed. Both Applications recovered with automation enabled, pruning disabled, unchanged histories and Kafka offsets. Authenticated Inbox, unread count and SSE matched after restoration. No delivery, activation or populated Inbox claim follows from this smoke.

Archive baseline `make test-quick` passed with 40 strict checks. The change declares `skip_specs: true` and has no delta specs. Archive placement and F-READY publication require separate postmerge evidence.
