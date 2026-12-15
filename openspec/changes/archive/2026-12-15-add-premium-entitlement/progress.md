# progress.md — add-premium-entitlement

## Verified state
- Branch feature/membership-business-flow, stacked on PR125 d611bafc (runtime d57c90bc); develope0cca3ab synchronized; API merge conflict resolved by preserving accepted coordinator (24f060e7). PR125 hosted19success/3conditional skips; formal review/merge not inferred.
- Baseline Go1.25.8 make test-quick PASS. After develop sync, make test PASS: Go tests/vet/race, existing benchmark module tests/syntax, website723tests/31files/typecheck/build25pages, Compose and26strict OpenSpec items.
- Final make test-db PASS: five PostgreSQL15.6 suites, zero skipped suites, plus12inventory cases. Membership verifies eight-way retry/parallel renewals/revoke replay/rollback/audit immutability; migrations verify existing-account preservation/repeat up/guarded down.
- Formal OpenAPI0.7.2 PASS:5operations/6request-schema assertions; frontend tooling format/scoped ESLint and whitespace PASS. Gateway owner patch now includes its existing-suite count update and a new premium-header test; isolated actual Envoy/Traefik PASS for55routes, cookie/Bearer, duplicate spoof sanitation and direct/managed development/production paths (3groups, including the existing verified-expiry transport).
- Tasks1.1/1.2/2.1 complete; full Membership/content activation is not complete.

## Last session
- Real Codex1 decision7623878427 allocates Auth00002 and confirms shared policy; real Codex9 handoff7623888761 grants disjoint User/JWT/public-router ownership and renewal agreement. Official coordination is issue124.
- Added Auth00002/premium_until/atomic append-only audit, row-locked30day renewal/admin revoke/confirmed mock checkout, per-actor retry IDs and targeted persistence. Applied SQL unchanged; AuthVersion2, Problem2, Submission1.
- Registered five Auth handlers through pinned Wire0.7.0 generation; current entitlement in login/refresh/checkout credentials plus strict shared optional context parser. Role/visibility/session rules remain independent.
- Added own Membership/admin UI, exact-expiry display, confirmation/retry/session retirement and navigation. Reused the accepted cookie coordinator unchanged; admitted checkout finishes despite UI retirement. Captured actor assertions reject account switches before writes; own status responses bind the captured user.80focused frontend tests include real AuthProvider composition.
- Independent source review found one P1 session-renewal race; corrected with original session iat plus post-signing Redis cutoff recheck in checkout AND refresh. Real-JWT temporal/outage tests PASS; focused independent source re-review found no remaining findings. No formal GitHub approval claimed.
- Local EDQUOT interrupted test setup; removed only own generated .next artifacts, restored the interrupted test file, scanned changed files and reran723tests PASS. Initial fixture setup failures: local SQL checkout read modes and sparse staged gateway fixture's missing lifecycle import. Normalized local read modes and restored the existing read-only fixture source mount; no applied SQL/policy changed. Corrected DB/gateway tests PASS; owned containers cleaned up.

## Broken or unverified
- Gateway routes/verified header propagation are NOT active in this branch. Exact generation-checked four-source/test-file gateway patch is handed to Codex2; no repository gateway/production config was changed. Do not treat the context field as trusted content authority until gateway integration passes.
- Task2.2 remains open for gateway integration;3.1/3.2 remain open for complete content/teaser enforcement and end-to-end UI rollout. Problem DSA-only CHECK/all premium guards remain active; Problem00008 reservation is unused.
- No new event producer, notification/pilot/roadmap delivery, hosted current-business-head acceptance, staging, deployment, protected merge, release or archive claimed.

## Next action
- Publish/review the independently scoped Membership business PR; Codex2 integrates/tests gateway patch, Codex1 coordinates merge after PR125; supply verified immutable propagation to Codex8/7.
- Begin independent Learning under its own change/worktree; reuse Codex7 Quiz contracte9c75187 and ADR0007 Learning ownership. Never add duplicate Auth/Quiz/Problem sources.

## Notes for reviewer
- Logs: /tmp/codex4-membership-foundation-full.log, /tmp/codex4-membership-gateway-foundation.log, /tmp/codex4-membership-foundation-db.log, /tmp/codex4-membership-revocation.log, /tmp/codex4-membership-auth-race-final.log, /tmp/codex4-membership-frontend-format.log, /tmp/codex4-membership-eslint.log.
- Handoff/API/OpenAPI are in contracts/; no new env vars/process/flag; Auth00002 must migrate before starting schema2 Auth. Gateway patch is a reviewable owner dependency, not an executed rollout.

## Local checkout and renewal

The combined Learning and Contest gateway now selects the existing Membership routes. A fresh verified synthetic learner purchased and renewed through Auth in Chromium at 390 px. Two receipts survived reload with expiry advancing 30 days. Both requests contained only request_id, expected_actor_id and confirm. The PostgreSQL membership suite checked concurrent checkout, stable receipt identity, account isolation, grant, revoke and replay. The website membership suites passed 25 cases. Managed rollout and full premium content coverage remain open.

### Verified credential propagation and Learning access

The earlier gateway handoff is integrated. The local Learning profile exercised Auth cookies through Envoy with private Learning endpoints. The synthetic scenario in scripts/learning-membership.py verifies guest and free teaser boundaries, forged headers, staff and paid reads, denied reading mutations, refreshed grants and revocations, idempotent checkout, replay after revoke and logout-all. The signed claim, middleware, TrackAccess, Auth issuance and Learning use-case tests cover malformed claims and exact expiry. The website suppresses inaccessible recommendations while preserving progress. Problem, Quiz, Submission and managed acceptance remain open.

### Premium practice on local owner databases

Use a fresh worktree with `scripts/learning-local.sh prepare-premium`, then
`scripts/learning-local.sh start`. The separate Compose project serves Envoy on
loopback 8280 and MailHog on 8225. Start the website on loopback 3200 with
`NEXT_PUBLIC_API_BASE_URL=http://127.0.0.1:8280`. Run `python3 scripts/learning-seed.py`,
`python3 scripts/premium-practice.py` and `node scripts/learning-browser.cjs premium`
with Playwright available. The local Quiz uses synthetic eligibility evidence.
The learner uses actual checkout, protected reads, practice, Judge and Quiz
events. Chromium verified both credits and persisted progress. API checks cover
spoofed headers, duplicate answers and post-refresh revocation. The explicit
`PREMIUM_PRACTICE_ENABLED=true` profile selects versions 12 and 4 only with
Practice History TLS. Managed v5 retains versions 10 and 3.

### S2 Premium practice integration

Protected v6 publication 49460472376 from #274 at 3d98e79e was selected by #277 at 70f9cbec. Both Argo applications were held after checking all six primaries, clear fences, ready Practice History mappings, and empty practice and report queues. The migration hook quiesced Problem and Submission, upgraded Problem 10 → 12 and Submission 3 → 4, and verified the target with Learning unchanged at 2.

Both applications returned to Healthy and Synced with automatic self-healing restored and pruning disabled. Nine application images matched the receipt, all six primary identities matched and migration fences were clear. Practice and pending delivery report counts were zero. Four synthetic S2 roadmaps each retained a correct Quiz answer and an accepted Go submission. Revocation followed by refresh blocked protected read, answer, ticket, run and submit access even with spoofed headers. Mobile Chromium verified four teasers without practice links. Two simulated admin terms restored the synthetic account to 60 days from the check, preserving all three receipts. Desktop Chromium verified all four completed roadmaps and their practice links. This acceptance covers v6. Company filtering in #275 is a separate Beyond change.
