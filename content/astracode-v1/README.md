# AstraCode content 1.0 candidate 6

This candidate is incomplete. Production remains on hold. The [manifest](manifest.json) hashes raw files and canonical JSON records. [Source decisions](SOURCES.md) cover adaptations and external links. [Batches](batches.json) contains aggregate counts and private definition hashes. The 48 reserved tasks are excluded from both practice totals.

## Work queue and verified staging baseline, 2026-12-16

| Inventory | Authored | S2 published | Next gate |
|---|---:|---:|---|
| Tags | 77 | 77 | Preserve unrelated tags |
| DSA coding | 250 | 250 | Guest readback complete, 8,420 S2 Judge cases accepted |
| Beyond coding | 80 | 1 | 79 additional hidden drafts and testcase uploads verified, independent reviews pending |
| Reserved contest packs | 12 | 0 | Keep offline |
| DSA nodes | 52 | 0 | Confirm classified quizzes before any draft |
| Beyond nodes | 48 | 0 | OS 12, Networking 12, Architecture 10, LLD 14 |
| System design readings | 12 | 0 | Resolve dependencies and target representation |
| Quizzes | 200 | 0 | 200 revisions confirmed in Problem, three submitted for review |
| Design challenges | 24 | 0 | All 24 submitted, independent decisions required |
| Link attachments | 408 | – | 349 distinct destinations, 104 video IDs. All 112 nodes have at least one lecture link. Metadata checks do not establish playback |

- [x] Reconcile 62 existing tag definitions and 15 additions. Check 100 easy, 110 medium and 40 hard DSA definitions. Verify 378 solution and archive hashes and 12,400 testcase pairs including reserved tasks. Structural checks do not imply Judge acceptance.
- [x] Verify the initial 51 DSA and one OS staff exercise on S2, 1,479 cases accepted. Full primary catalog SHA-256 is `001aee5bcb343584350bcd71defacaec64404f6f0712d3aca84c2106a4f01e97`. Resolve all 52 DSA coding bindings including the existing FIFO component.
- [x] Verify initial [search and filters](https://staging.astracode.app/problems), [statement navigation](https://staging.astracode.app/problems/neighbor-ticket-pairs) and guest denial for the Premium exercise in Chromium.
- [x] Match all 378 unique exercises to local Judge receipts and 12,400 accepted testcases. Two exercises have receipts from two isolated fixtures. Count each exercise once.
- [x] Confirm Learning history recovery after #327 and #328. Both applications Healthy and Synced at 9c88ab1b. Original 52 history receipts reconciled.
- [ ] Reconcile every local and target Judge receipt. Await independent moderation for three quizzes and all 24 design proposals. Confirm quiz difficulty classification before binding. Never approve author submissions.
- [ ] Import complete approved paths, verify guest and learner access, XP, progress, grading, notifications and staff tools. Restore the same protected archive into a clean environment and verify repeat imports.
- [x] Upload candidate 4 to the owner-only private release repository and recover its 1,268 files. Verified SHA-256 `53b82c49cddc5da6dc8c7cdacb39e69c7a5bcd6bbe3c024d8194f0e787da68ea`.
- [ ] Transfer the final approved edition and verify recovery again. Keep production disabled.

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

## Restoring and continuing a candidate

Use a trusted checkout matching the candidate and the SHA-256 from the protected release record. Select a new destination under a private directory outside the checkout.

```sh
umask 077
python3 -B scripts/dsa/bundle.py "$ARCHIVE" --verify "$SHA256" --restore "$DESTINATION"
```

The command checks the archive and file hashes before extracting, then checks the curriculum, inventories and local Judge receipts before exposing `$DESTINATION/payload`. It executes no code from the archive. A failed check leaves the target untouched by the importer. The command refuses existing destinations. On resume, reuse the same payload and target ledger. Never restore over a live target or use a fresh ledger to retry an uncertain operation. Create a separate private profile directory under the payload for each authorized target, for example `$DESTINATION/payload/local`. Keep these directories out of the release inventory.

Run the importer from the reviewed checkout or copy the verified scripts/dsa and content/astracode-v1 trees to a separate clean runner. Keep the payload and per-target directories outside that runner. Run `python3 -B scripts/dsa/release_check.py PAYLOAD` to reconcile the restored catalog, private archives and redacted local receipts. The command never writes to a target.

Use the existing pack.py commands with the selected target and private directory. First reconcile tags and verify the plan. Import staff DSA batches separately. For the 79 new systems exercises, the first-party attribution **AstraCode Originals** identifies the origin of the material. These are original interview-style exercises. No external employer or hiring event is asserted. The initial OS exercise keeps its existing staff catalog identity.

1. Use `interview-plan --course os` and repeat with networking, architecture and lld. Check the batch hash and target capacity.
2. After review, `interview-submit --course os --reviewed-sha256 HASH --limit 1` creates a hidden draft and submits its reference through Problem. Each command submits at most three exercises. A retry keeps the same review command ID. Wait for the independent moderator.
3. Use `interview-confirm --course os` after the decision. Inbox references locate historical decisions. An operator may supply decision-pointers.json in the target directory mapping exact review IDs to decision IDs if Inbox is unavailable. Problem must confirm the decision, subject, public statement, tags and unchanged testcase version before the new target Judge run. This command cannot approve or publish.
4. Use `roadmap-plan --course COURSE` for dsa, os, networking, architecture, lld or system-design. DSA requires all 80 classified quizzes across its 52 nodes. All courses require the exact manifest hash because the importer adds reviewed lecture links to the original node resources. Design requires two published challenges per node. Paid quizzes use the Beyond entitlement. Missing practice, unclassified quizzes or unresolved moderation block saving. Use the previous and source digests from the reviewed plan with the corresponding draft and publication actions.

### Importing unpublished content

Use the same protected profile, ledger and verified payload as the publication commands. Check the target and capacity first. Use the SHA-256 of the raw programs.json file from the protected review record for quizzes. For interviews use the corresponding batch digest.

```sh
python3 -B scripts/dsa/pack.py quiz-drafts --target "$TARGET" --private "$PRIVATE" --limit 20 --reviewed-sha256 "$PROGRAMS_SHA"
python3 -B scripts/dsa/pack.py interview-drafts --target "$TARGET" --private "$PRIVATE" --course os --limit 20 --reviewed-sha256 "$OS_BATCH_SHA"
```

Repeat the quiz command until the ledger confirms all 200 saves. Run the interview command once per course with its matching digest and a limit covering that course. It creates hidden statements and uploads tests. It does not dispatch reference executions. If a draft write has an uncertain outcome, reconcile the exact ID and revision before resuming. Do not discard the ledger.

Use the existing quiz and interview submission steps when the author has capacity. Quiz and coding reviews share three slots per author. Drafts do not constitute review, publication or practice credit. Keep official difficulty classification, independent moderation and target Judge checks in place.
