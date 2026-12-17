# Independent Gate 1 Round 1 — author correction record

Verdict supplied by independent reviewer: REQUEST_CHANGES (focused correction).
Reviewed HEAD: `fa50cfc38e298f638c69a8bf04c8a0b2690bcb02`.
Develop baseline remains `eff1bd491e5ac03d76248430652f09997cba9dbc`.
M1-03 PR #87 remains approved/merged; this record concerns only draft PR #92.
Core architecture retained; the author dispositions below are not self-approval.

| Finding | Author disposition / concrete planning correction | Evidence and limits |
|---|---|---|
| G1-01 P1 independent approval binding | D1 and private contracts now separate external APPROVE body from issuer PASS. New unedited designated-reviewer GitHub comment approves full fresh challenge/operation/environment/source/release/config/session/node/DB/schema/fence/final-snapshot/provenance tuple. Existing authenticated root operator checks source/identity, installer/requester independence and fresh source status; issuer checks the entire live expected binding. Same manifest/reference/bytes cannot authorize a later challenge. | Formal independent-input/output shapes and negative examples executed; actual reviewer-source authentication/equality/replay checks remain planned. Trusted root boundary stated, no fabricated identity or approval. |
| G1-02 P1 continuous quiescence | D2 explicitly withdraws old assumption about coordinator return. Hold existing owner sessions/locks and defer allow_runtime/finish through first signed serving permit; existing operator authority durably freezes service LOGIN, verifies old sessions and sealed Job exit, holds actual owning table locks while separate read-only exports and final review run, and gates all operator write paths. Live keeper/SQL-session/lock/role checks replace file-hash inference. Failure retains NOLOGIN/recovery; no automatic restore. | Source confirms existing bootstrap requires bound-cluster superuser authority and coordinator currently releases sessions. Actual installed authority/continuous failure tests NOT VERIFIED: mandatory Apply prerequisite. If missing authority or any uncontained writer, STOP/escalate before unsafe implementation; no new grant/fencer data access. |
| G1-03 P2 process/lifecycle binding | D3/schema add container/start, main PID/start ticks and PID namespace to Pod/image/config/operation/node binding. Activation deadline applies to running activation; verified phase uses unchanged session/observation/short-renewal authority. Same-Pod replacement requires fresh process/capability check; no expired activation replay or arbitrary session extension. | Both activation/runtime shapes validated; same-Pod/PID-reuse, expired activation, successful runtime after ten minutes and session-loss outcomes mapped as planned tests, not claimed PASS. |
| G1-04 P2 fallback and timing | D6 requires exact version-2 candidate/fallback/package/experiment checks. Initial activation uses only independently reviewed existing C→C forward anchor via reviewed_forward_rollback; it is not a rollback drill. Real A/B rollback needs actual reviewed equal-schema/package receipts and verified prior A. Old ProblemVersion 1 is forbidden. Current operation remains 600s; ready audit/backup/images/ACL/reviewers beforehand, final approval after locked exports, STOP/recover on budget exhaustion. | Source activation_record.py and coordinator admission constraints inspected. No successor receipt/policy entry claimed created; actual exact source/digest approvals and timing are operational prerequisites. No deadline, recovery or schema downgrade bypass. |
| G1-05 P2 effective Redis | D4 specifies loader Secret then controlled same-image Recreate with same PVC/AOF/credentials, orderly exit/readiness, actual process/ACL binding and authenticated active allow/deny plus owner sentinel persistence. No runtime admin, flush or credential rotation. Stale old rules, failed reload/apply, wrong credentials or changed process stops. | Source shows startup --aclfile and TCP-only readiness; renderer/Secret is insufficient. Planned real Redis and live behavioral tests mapped; no reload or effective-live PASS claimed. |

## Gate sequencing and windows

Tasks remain 0/10: seven pre-merge implementation/readiness tasks 1.1–3.2 and three
post-merge operational tasks 4.1–4.3. Gate 2 reviews implementation without requiring
a deployment that needs Gate 2. Operations/install/publication require separate
approved exact-source/native/operator prerequisites afterward. No circular all_done
requirement is used to claim deployment complete before review.

Approved scheduled windows and shutdown ends are unchanged. The Orchestrator's
subsequent early-start exception applies only if scheduling is the sole blocker;
this correction does not exercise it. Gate 1 still pending. No startup, privileged
install, publication, dispatch, database mutation, apply, merge, deployment or
archive occurred. All source/contract checks are planning evidence only.

## Coordination

Refreshed #84 `7ba7b59d0beeb17f35566aa36f1f989bc14ab618`,
#88 `81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d`,
#89 `f2b46a3a524d3dc0a07118cf31277d36c70ad352` (advanced from the reviewer's
8e13b47 checkpoint; baseline reconciliation imports merged M1-03, isolated shared
outbox remains separate). Preserve M0-14 correlation, M1-13 ownership/schema/outbox,
M1-03 containment and M1-04 no-gap handoff. No member artifact import/worktree edit.

## Executed correction checks

- `GOTOOLCHAIN=go1.25.8 make test-quick`: PASS on unchanged runtime baseline.
- Strict change/all OpenSpec, both formal JSON schemas and 33 shape assertions,
  scenario mapping, preserved headings, ten unchecked tasks and whitespace/scope:
  PASS: 13 strict items, both schemas/33 shapes and all 27 scenario mappings;
  ten tasks unchecked, all 15 prior headings retained, planning-only scope and
  whitespace PASS. Results recorded in progress.md.
- Seven example vectors are deliberately schema-valid with future contextual
  denial/continuation expectations; no runtime/live authority result is claimed.
- Exact corrected HEAD/hosted CI will be recorded in PR discussion, not invented
  here or attributed to the earlier reviewed SHA. Request independent Round 2.
