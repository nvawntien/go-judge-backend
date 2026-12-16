# AstraCode content 1.0 candidate 3

This is a partial catalog for the application revision pinned in [manifest.json](manifest.json). Production remains on hold. The manifest hashes files as raw bytes and individual JSON records with the canonical encoding in [pack.py](../../scripts/dsa/pack.py). Content is first-party unless marked as an external link. The linked sites retain their respective rights. We distribute no copies of their exercises, lectures or datasets.

## Staging on 2026-12-16

| Inventory | Authored or selected | Validated | Judge AC | Independent review | S2 imported | S2 published |
|---|---:|---:|---:|---|---:|---:|
| Tags | 77 | 77 | n/a | Taxonomy reconciliation | 77 | 77 |
| DSA exercises | 12 | 12 | 12 | 12 | 12 | 12 |
| Operating Systems exercises | 1 | 1 | 1 | 1 | 1 | 1 |
| DSA nodes | 52 | 52 | n/a | Source reviewed | 0 | 0 |
| Quiz drafts | 13 | 13 structural | n/a | 3 awaiting moderation | 3 | 0 |
| Design challenges | 1 | 1 | n/a | Source reviewed, moderation pending | 1 | 0 |

- [x] Check 62 unchanged seed definitions and 15 additions. Preserve unrelated tags.
- [x] Match 13 staff catalog exercises against real Judge results locally and on staging. The reviewed full catalog SHA-256 is `ed91ceb4a069ddf360f46d2259ba7c89fa7f044f9146e86693e7477fd72b6d55`. Two draft archives were revised and rechecked after independent review. S2 passed 390 of 390 cases. Repeating the plan and receipt check found the initial ten items unchanged.
- [x] Verify [search and filters](https://staging.astracode.app/problems), [statement navigation](https://staging.astracode.app/problems/neighbor-ticket-pairs) and guest denial for the Premium exercise in Chromium.
- [x] Resolve thirteen DSA activities on S2 by slug. Covered nodes are contracts, growth, invariant, arrays, strings, prefix, sets, maps, ends, window, stack, unique and queue. Quiet Gallery Walk applies sliding windows to a variable-length interval. The edition assigns it to unique. Queue uses the existing FIFO component.
- [ ] Keep the entire DSA roadmap absent on S2 until all 52 nodes have verified practice. The other 39 are unbound. No partial draft, placeholder IDs or preview routes. Existing node content and requirements are immutable even in a draft.
- [ ] Obtain independent in-app decisions for growth, prefix, maps and The Overnight Exhibit. Confirm quiz classification with the Problem owner before credit-bearing use. The OS reading awaits approved practice. Complete the other systems topics, design path and assessments.
- [ ] Reach 250 public DSA exercises, 80 systems exercises, 24 designs, 200 quizzes, 300 attachments and 12 separate reserved contest sets. This candidate contains 148 attachments to 106 distinct URLs including 15 YouTube lecture IDs. Metadata checks do not prove playback or captions. No new contest sets are included.
- [ ] Verify learner progress, XP, grading and notifications on the published paths.

## Operator handoff

Keep the protected bundle outside Git in an owner-only directory. The local candidate is under `~/.local/share/astracode/content-v1/candidate-3`. Its SHA256SUMS digest is `3e88b366154e72c33747b12cf799df0cc72733f6817e9d1d7d7a4be65024a39c`. A durable protected release upload and production approval are pending. The bundle excludes target profiles, receipts and learner state. Check the digest and run `sha256sum -c SHA256SUMS` inside a private working copy. Use the packaged files directly. Run authoring generators only in a disposable separate copy.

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
