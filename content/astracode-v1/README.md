# AstraCode content 1.0 candidate 4

This candidate is incomplete. Production remains on hold. The [manifest](manifest.json) hashes raw files and canonical JSON records. [Source decisions](SOURCES.md) cover adaptations and external links. [Batches](batches.json) contains aggregate counts and private definition hashes. The 48 reserved tasks are excluded from both practice totals.

## Work queue and verified staging baseline, 2026-12-16

| Inventory | Authored | S2 published | Next gate |
|---|---:|---:|---|
| Tags | 77 | 77 | Preserve unrelated tags |
| DSA coding | 250 | 51 | Finish local Judge verification, then bounded staging batches |
| Beyond coding | 80 | 1 | Eligible author and interview moderation where applicable |
| Reserved contest packs | 12 | 0 | Keep offline |
| DSA nodes | 52 | 0 | Confirm classified quizzes before any draft |
| Beyond nodes | 48 | 0 | Four courses with 12 readings each |
| System design readings | 12 | 0 | Resolve dependencies and target representation |
| Quizzes | 200 | 0 | Three submitted, independent decisions required |
| Design challenges | 24 | 0 | One submitted, independent decisions required |
| Link attachments | 329 | – | 270 distinct destinations, 25 video IDs. Metadata checks do not establish playback |

- [x] Reconcile 62 existing tag definitions and 15 additions. Check 100 easy, 110 medium and 40 hard DSA definitions. Verify 378 solution and archive hashes and 12,400 testcase pairs including reserved tasks. Structural checks do not imply Judge acceptance.
- [x] Verify 51 DSA and one OS staff exercise on S2, 1,479 cases accepted. Full primary catalog SHA-256 is `001aee5bcb343584350bcd71defacaec64404f6f0712d3aca84c2106a4f01e97`. Resolve all 52 DSA coding bindings including the existing FIFO component.
- [x] Verify initial [search and filters](https://staging.astracode.app/problems), [statement navigation](https://staging.astracode.app/problems/neighbor-ticket-pairs) and guest denial for the Premium exercise in Chromium.
- [ ] Confirm Learning history recovery and both applications healthy before further staging imports.
- [ ] Reconcile every local and target Judge receipt. Keep three quiz proposals and The Overnight Exhibit pending independent moderation. Confirm quiz difficulty classification before binding. Never approve author submissions.
- [ ] Import complete approved paths, verify guest and learner access, XP, progress, grading, notifications and staff tools. Restore the same protected archive into a clean environment and verify repeat imports.
- [ ] Transfer to approved private durable storage and verify by digest. Keep production disabled.

## Operator handoff

Keep all protected files outside the public checkout. Build in a private directory with an explicit reviewed file allowlist using `python3 -B scripts/dsa/bundle.py ARCHIVE --inventory INVENTORY`. Check the independently recorded digest with `python3 -B scripts/dsa/bundle.py ARCHIVE --verify SHA256` before extraction into a new private directory. Exclude target credentials, raw ledgers and learner data. Use packaged bytes directly. Regenerate only in a disposable copy.

For supplemental DSA practice, supply `--batch NAME` from batches.json. Validate the full batch before selecting a subset. Use its exact rows SHA-256 for publication after review. Reserved and Beyond batches are rejected by this staff import path.

Place each environment's own private profile.json inside a separate mode 0700 subdirectory of the working copy. It supplies target, origin and login for authorized staff. Never copy credentials or ledgers between environments. Use Python 3 with requests. From repository root, set TARGET to local or staging and PRIVATE to that profile directory.

```sh
python3 -B scripts/dsa/manifest.py
python3 -B scripts/dsa/pack.py validate --target "$TARGET" --private "$PRIVATE"
python3 -B scripts/dsa/pack.py plan --target "$TARGET" --private "$PRIVATE"
python3 -B scripts/dsa/pack.py roadmap-plan --target "$TARGET" --private "$PRIVATE"
```

Before writes, verify TLS, health, storage, idle Judge capacity and workload limits. Back up the protected ledger. Use the same CLI with tags in bounded batches, then drafts. Pass --only with the exact exercise slugs for the batch. The default limit is ten. Check authoritative catalog metadata before any promotion. Never run ordinary hidden submissions on a runtime with Learning activity consumers. A hidden AC can block activity processing when the catalog cannot resolve its difficulty. Hidden verification is restricted to the isolated local pre-activity fixture. Keep interview exercises in their separate reference and moderation workflow.

For reviewed staff exercises only, publish-staff requires the exact full catalog digest via --reviewed-sha256. For new staging DSA records without prior receipts, --verified-local points to an isolated local profile under the same parent. The importer rechecks its Judge evidence, matches definitions and package hashes, publishes one exercise at a time and verifies a fresh target verdict. Local IDs never count as target receipts. On failure, stop publication and reconcile visibility through the owner API. Repeated judge reads the saved attempt when present. Preserve pending mutations for authoritative reconciliation instead of replaying ambiguous writes.

Use quizzes and design for proposals only. Never promote an authoring ID to a learner activity. After full coverage, compare roadmap-plan with the reviewed definition before roadmap-draft and roadmap-publish. Preserve prior versions, attempts and progress on conflicts. Production requires separate authorization, a protected artifact transfer, target support and fresh target verification.
