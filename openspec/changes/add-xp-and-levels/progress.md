## Local verification

The isolated activity profile uses `scripts/learning-local.sh prepare-activity`, then `scripts/learning-local.sh start`. It enables Problem schema 13 and Learning schema 3, with Submission still on schema 4. The same Learning mTLS identity reads judged Contest attempts separately from practice. Use `python3 scripts/learning-seed.py` to classify the approved addition quiz. Run the website on loopback 3300 with NEXT_PUBLIC_API_BASE_URL=http://127.0.0.1:8380 and execute `node scripts/learning-browser.cjs` with Playwright available.

Chromium completed reading, a genuine Go acceptance and a correct Quiz answer. The private profile retained level 1, 12 XP and one active day on reload. PostgreSQL integration covered concurrent duplicate delivery, conflicting receipts, missing classification, restart, late evidence, forged Contest results, and shared first credit across Contest and practice. Two isolated read-only copies of the existing local demo verified 10 original Contest verdicts. No retained verdict was replayed into a managed service.

S2 remains on Learning schema 2. Owner classification coverage and limited runtime grants must precede any managed cutover. No new permissions have been applied.
