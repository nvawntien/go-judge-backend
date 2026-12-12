# P0-COUNTS-01 source verification

## Corrected Checkpoint A and concurrent Checkpoint B

- Corrected source: **c6dcaaee208629a2fed39407110ca59cad7508e1**, against reviewed d8e302faa83f4387e4f13c6ac4bd0197cef47c5b. Exact8 source/candidate paths are the SA1/SA2 assigned boundaries; the lead inspected the complete combined diff.
- Checkpoint B / actual tested combined head: **b981faf246677ae93a82c7d3b4b563a1ba40f465**; all19 implementation/native/candidate artifacts are identical to Checkpoint A. One source integration push carried both commits, with no intermediate subagent pushes/CI campaigns.
- Actual tested merge: **0d41d38c775d4091664ebc613863c51f8ffb5065**, base93dd209ebc9eef85680711887c3d43d8b678e8b8. [Selected sanitized checkout/commands/results](evidence/hosted-problem-corrections.txt) confirm the head/base and merge.
- [CI48290277433](https://github.com/nvawntien/astracode/actions/runs/48290277433) and [OpenSpec48290276736](https://github.com/nvawntien/astracode/actions/runs/48290276736) SUCCESS:19 successful checks/3 intentional conditional skips/0 failures. Go1.25.8 Problem test/vet/race and pkg checks PASS;48 ordinary unit groups selected. Problem adapter package4.018s/race5.047s, persistence0.017s/race1.092s, application0.003s/race1.012s; package times are not capacity benchmarks.
- Five new correction unit groups and two prepared SQL groups are enumerated in test-inventory.md. Current total66 functions =48 unit +17 actual PostgreSQL +1 private TLS. All SQL/private fixtures remain opt-in and unexecuted. Generic PostgreSQL CI is not their acceptance; runtime grant separation and actual database trigger behavior remain unaccepted until real SQL/grant execution.
- Permanent M1-06 `npm test`:206/206 PASS,0 skips/failures,1018.75032ms. Strict repository OpenSpec16/16 PASS; all19 source hashes, exact approved native/released migration hashes and whitespace/scope PASS. No local Go build/test or resource execution.
- Corrected unpromoted snapshot candidate SHA256 **97399e5bf680af28097edc9f8a29d296b182f64e56e9a9bf8670bf6599611c22**. Trusted DB retention, canonical terminal evidence/TRUNCATE and final context checks are author/hosted verified source, not installed migration, grants, private runtime or self-approval.
- Focused independent S01/S02 re-review requested at [PR114 comment7549423868](https://github.com/nvawntien/astracode/pull/114#issuecomment-7549423868), [Issue94 comment7549424503](https://github.com/nvawntien/astracode/issues/94#issuecomment-7549424503), [PR100 comment7549425229](https://github.com/nvawntien/astracode/pull/100#issuecomment-7549425229). No independent PASS inferred.
- LCQ-01 packet SHA256 **f616c77183c538031075ee3078ba98c854b50ce500b9c0eddfa93ca7ba2cbf50** at b981faf2 was delivered independently of source CI through [Issue94 comment7549314663](https://github.com/nvawntien/astracode/issues/94#issuecomment-7549314663) / [PR114 comment7549315501](https://github.com/nvawntien/astracode/pull/114#issuecomment-7549315501). It remains proposed, with no lifecycle Apply or external contract acceptance inferred.

## Historical pre-correction source evidence

The following retained evidence applies to the earlier source only; it is not substituted for S01/S02 correction verification.

Actual source tested: **fc487c0514f64347fb98955e0e586d3505df475f**. Base: **93dd209ebc9eef85680711887c3d43d8b678e8b8**. Actual hosted merge: **c4850c5f4d0802e533dc59d6e4589787a40de6ff**. The Problem checkout log explicitly confirms this merge of that head into that base; selected sanitized lines are retained in [hosted-problem-source.txt](evidence/hosted-problem-source.txt).

Authority is the actual Orchestrator's P0-COUNTS-01 bounded Apply decision for planning head c9768061, independent ChatGPT coordinator Gate1 PASS, with R01/R02. This report is author verification, not independent source acceptance or a formal GitHub review. At the historical evidence checkpoint d8e302fa, evidence/task/progress changes did not change the tested implementation artifacts. The later S01/S02 addendum intentionally supersedes affected source/candidate hashes and requires new verification.

## Executed checks

| Check | Actual result / source |
| --- | --- |
| Hosted Go1.25.8 Problem `go test ./...` | PASS; [job148231617625](https://github.com/nvawntien/astracode/actions/runs/48283340825/job/148231617625) |
| Hosted Problem `go vet ./...` | PASS; same job |
| Hosted Problem `go test -race ./...` | PASS; same job |
| Hosted pkg/generated-interface compilation, tests/vet/race | PASS; [job148231617705](https://github.com/nvawntien/astracode/actions/runs/48283340825/job/148231617705) |
| Complete source-head CI | SUCCESS; [CI48283340825](https://github.com/nvawntien/astracode/actions/runs/48283340825); 19 successful checks including OpenSpec, 3 intentional conditional skips, 0 failures/pending |
| Hosted strict OpenSpec | PASS; [OpenSpec48283340772](https://github.com/nvawntien/astracode/actions/runs/48283340772) |
| Local permanent M1-06 event contracts | `npm ci --ignore-scripts` then `npm test` in events/checks: 206/206 PASS, 0 skips/failures, 1027.723ms; contract/test inputs unchanged from base |
| Local strict OpenSpec | `openspec validate --all --strict --no-interactive`: 16 passed/0 failed |
| Source/native/candidate integrity | `sha256sum -c .../source-sha256.txt`: all 19 entries PASS |
| Whitespace/scope | Staged and base-to-source `git diff --check` PASS; only approved namespaced source/native/module-test-dependency/change-folder paths changed |
| Released migrations | 00001 `af5a27fa4937f70bfe3e991f3ede5146211575e4a19f2fa494d130c6e32e9edf`; 00002 `bd85a98f68abbf40dd8c5dfe52c18d155b803ba591ff7c66dc89e1241aef5ae2`; unchanged, no active schema version changes |

The 43 new ordinary unit functions are enumerated in [test-inventory.md](test-inventory.md). Hosted package results include adapter 2.031s/race3.048s, persistence 0.028s/race1.116s, use case0.006s/race1.016s and domain0.004s/race1.016s. These are whole-package times, not isolated-test benchmark or runtime capacity evidence. No source-head test failures required a check waiver. Earlier source-check runs superseded by normal pushes are not substituted for the final source head.

## Explicitly not executed or accepted

- Fifteen actual PostgreSQL groups compile in the ordinary suite but skip unless `ASTRACODE_REVIEW_DIGEST_SQL=1` plus the exact isolated loopback fixture is supplied. No such fixture was executed. Existing generic PostgreSQL CI success is not acceptance of these new groups.
- `TestReviewDigestPrivateServerConformance` compiles but skips unless its separate explicit opt-in is set. Its real TLS-over-bufconn fixture is prepared, not executed or accepted as remote security evidence.
- Controlled fixture queue/clock tables demonstrate how the real SQL persistence, MVCC barriers, timestamp boundaries and commit-then-error proxy will be tested. They do not represent authoritative Problem/Quiz lifecycle coverage or production clock conformance.
- Local `make test-quick`/`make test`, Go builds/tests and all resource fixtures were intentionally not run under Codex1's shared-host priority. No Docker/PostgreSQL/Kafka/SMTP/browser/benchmark/cloud resource, runner change, migration execution/promotion, listener/network activation, managed operation, merge or deployment occurred.
- Complete authoritative lifecycle/Quiz persistence is absent. The production constructor still refuses coverage. Real counts availability, reserved capacity, SQL/transport integration, independent source acceptance and lifecycle completion remain NO.

## Handoff and review

[handoff.md](handoff.md) provides concrete consumer instructions and gates; [lifecycle-quiz-scope.md](lifecycle-quiz-scope.md) is the proposed minimum business follow-up, not authorized implementation. Immutable source fc487c05 is sent through existing Issue94/PR100 coordination with a request for focused independent coordinator source review. Member3 retains B04/B05 and no checkbox/evidence was changed on their behalf. The subsequent evidence checkpoint records those exact coordination URLs in progress.md.

## Campaign dormant LCQ source checkpoint

Actual Orchestrator D03/D05/D07/D08 and dormant D09 authority: PR114 comment7592075248; verbatim decision in design.md. Planning1ad6fbca; domain d6a73360 plus6db22213; candidate fc6977f0 integrated as f4f16452. Eight new ordinary domain test groups are prepared for existing hosted Go1.25.8 checks; no local Go execution. No success-capable application or queue source introduced.

Partial storage verification and exact hashes: contracts/00004_review_lifecycle_verification.md. Static PostgreSQL syntax/PLpgSQL parsing PASS; actual acceptance SQL script prepared but UNEXECUTED. Source hash shape checks do not establish actual frozen bytes. Legacy insert-time owner matching is not a complete writer-cutover proof.

Actual independent Codex10 focused P0-S01/S02 review PASS: https://github.com/nvawntien/astracode/pull/114#issuecomment-7592142958. Scope is c6dcaaee correction against d8e302fa only. This supersedes the prior pending focused Codex verdict, preserving required cross-tool/human approval and actual SQL/grant/private-security/capacity/integration gates. Counts remain UNAVAILABLE.

Dormant follow-up source adds caller-owned Quiz writer `b8988486` with internal port and four SQLmock test groups. Task6.7 is a local owning persistence boundary; no external authority contract or active composition. All9 dormant source/candidate hashes are in dormant-source-sha256.txt. Initial6ff4171e hosted Problem checks succeeded; later writer/NUL changes require the final hosted source run and remain uncredited until it passes. Original19-artifact source manifest is unchanged.

## Final dormant-source hosted verification

Exact tested head **b1f31afba9c675d4b94f7138e8e38ca31af86801**, actual tested merge **dd3c899c0f2e5d961b4b75db6060ca9ab1fedde8**, base **9b3c1f7c8d50c3232a1ebafde2b6aee426d8beb6**. [CI48589267356](https://github.com/nvawntien/astracode/actions/runs/48589267356) and [OpenSpec48589267369](https://github.com/nvawntien/astracode/actions/runs/48589267369) SUCCESS:19successful checks/3conditional skips/0failures.

[Problem job149304454844](https://github.com/nvawntien/astracode/actions/runs/48589267356/job/149304454844) checkout and log independently confirm exact head/base/merge and Go1.25.8 `go test ./...`, `go vet ./...`, `go test -race ./...` all PASS. New domain package unit0.003s/race1.011s; persistence package0.012s/race1.076s, all uncached. Twelve new ordinary test groups are selected in these packages, including deterministic final-write cancellation. Selected sanitized evidence: evidence/hosted-lifecycle-source.txt. Other module, frontend and image checks also PASS; generic PostgreSQL suite is not this new schema's or17 opt-in groups' acceptance.

Strict local repository OpenSpec16/16, whitespace,9 dormant-source hashes and19 preserved correction hashes PASS. New dormant-slice review/handoff request PR114:7592352557 is source-level only. Task accounting18/21;6.3–6.5 remain open. Original SQL/private fixtures and candidate actual SQL/grants remain UNEXECUTED; local make quick/full and Go/resource execution remain held. Counts UNAVAILABLE. This evidence-only receipt changes none of the tested implementation artifacts.


## Notification-only dependency continuation

Actual tested source40e90f9efd9ed4ac227a22025a919c122caa3865; actual merge8d35fd328af84f8448ec2ed8bc1b27a24dc66040 into9b3c1f7c8d50c3232a1ebafde2b6aee426d8beb6. CI48600192071/OpenSpec48600188952 SUCCESS19checks/3conditional skips. Owning Problem job149343915936 confirms Go1.25.8 unit/vet/race: postgres0.046s/race1.454s, producer0.008s/race1.021s, historical handler0.005s/race1.014s, detail domain0.002s/race1.010s, lifecycle domain0.003s/race1.012s. Selected immutable checkout/commands/results: evidence/hosted-notification-dependencies.txt; package times are not measurements of runtime capacity.

Scoped independent Codex6 acceptance: P1 producer/detail1005b79b PR1147593466884; original dormantb1 PR1147593550788; decision category correction6ef8953d PR1147593858352. Failed823a build redeclaration and14c5 unused-import runs remain historical failures, corrected3ef7b226/1005b79b; no old failure was relabeled PASS. Category finding7593565052 required both SQL null-safe equality and separate nullable witnesses; matching/null-null positive, category drift/absence/spurious negative rollback tests execute in ordinary hosted tests. Actual composed PostgreSQL cases are prepared, not executed.

notification-acceptance-manifest.json pins83 critical source/test/candidate/module/released-migration inputs at40e90f9e. All hashes, exact shared core tree, original19 and dormant9 manifests, strict OpenSpec16/16 and whitespace were checked. The acceptance packet describes one proposed capped hosted operation through the existing shared controller/verifier; no operator/resource approval or invocation exists. Its two peer findings were corrected without weakening tests: exact per-case expected SQLSTATE/messages and honest TLS identity/method coverage; transport admission/cancellation remain unaccepted. No local Go/make or resource execution; no public Counts constructor wiring, route/migration promotion, production/staging/archive/merge operation.
