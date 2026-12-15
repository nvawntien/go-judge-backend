## Local verification

The isolated activity profile uses `scripts/learning-local.sh prepare-activity`, then `scripts/learning-local.sh start`. It enables Problem schema 13 and Learning schema 3, with Submission still on schema 4. The same Learning mTLS identity reads judged Contest attempts separately from practice. Use `python3 scripts/learning-seed.py` to classify the approved addition quiz. Run the website on loopback 3300 with NEXT_PUBLIC_API_BASE_URL=http://127.0.0.1:8380 and execute `node scripts/learning-browser.cjs` with Playwright available.

Chromium completed reading, a genuine Go acceptance and a correct Quiz answer. The private profile retained level 1, 12 XP and one active day on reload. PostgreSQL integration covered concurrent duplicate delivery, conflicting receipts, missing classification, restart, late evidence, forged Contest results, and shared first credit across Contest and practice. Two isolated read-only copies of the existing local demo verified 10 original Contest verdicts. No retained verdict was replayed into a managed service.

## Staging acceptance on 2026-12-15

PR #279, protected publication #280 (run 49468579579) and selection #282 passed CI. Both Argo applications reached Healthy and Synced at 414062b3 with self-heal restored and prune disabled. All nine runtime digests matched. Six primary identities and schema versions were verified with no open fences. Problem 13 and Learning 3 use the scoped grants and all five pilot Quiz classifications were checked against owner revisions.

Owner history reconciled to five correct Quiz attempts, five accepted Practice History solves, 45 judged Contest admissions and 42 accepted Contest solves. These produced 97 receipts. Chromium verified the synthetic profile at 60 XP, level 1 and one active day after reload. A new correct answer followed by a retry of its attempt identifier raised the total to 98 receipts, matching the owners. First awards stayed at 52, total XP at 480 and learner-day rows at 46. Counts cover authenticated owner history only. No legacy attempts were reconstructed from unverified data.
