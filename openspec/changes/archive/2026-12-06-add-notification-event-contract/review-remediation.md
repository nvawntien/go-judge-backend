# Independent review remediation checkpoint

Gate 1 remains OPEN. No self-approval; 0/14 implementation tasks complete.

| Finding | Disposition and review evidence |
|---|---|
| G1-01 | Contract revised: separate standings-finalized; combined finished retained with revision/input/application identity. See semantic handoff §Contest lifecycle and both schemas. Correction/rerating remains a separate product decision. |
| G1-02 | Contract revised: monotonic attempt revision, trusted admission versus receipt/completion, replacement and authoritative recovery dependency. Synthetic duplicate/stale/rejudge/late/replay/unknown tests; no runtime revision implementation claimed. |
| G1-03 | Identity/window revised and fixtures added. BLOCKED for delivery activation: schedule-validity mechanism and late-registration/reschedule catch-up policy need Orchestrator selection from documented alternatives. |
| G1-04 | KPI mapping supplied; track and actual Pending fact added. Incomplete denominators, broken pre-check classification, cohort/calendar policy and Auth publication owner remain explicit limitations/decisions. No Analytics implemented. |
| G1-05 | Consumer routing enforced; raw bytes and lossless signed-int64 range verified. Unknown optional fields remain compatible; producer allowlists/correlation retained. Synthetic tests do not prove durable effects. |
| G1-06 | Owner-controlled moderation read proposal, accepted ADR baseline and M1-13 handoff reconciled. Auth registration/verification remain Auth-owned but implementation task assignment requires Orchestrator. No Notification → Problem details RPC added. |

Inventory: 12 → 14 event types; added contest.standings-finalized and problem.review-pending.
Draft schemas changed before first release; no deployed v1 upgrade asserted.
Baseline: PR #88 692b939829afabf0bf9dc53f8c6893378d4b3e6c; develop a395294d89933c96354ab38512609b1d08178a39.
Both assigned worktrees were clean and had no post-reviewed commits. Fetch origin succeeded; GitHub resolves
legacy remote go-judge-system to nvawntien/astracode. No remote URL or branch replacement performed.

Verification commands (run in M1-06 worktree):

- `npm --prefix docs/architecture/contracts/events/checks ci --ignore-scripts`: passed, locked 6 packages, zero audit vulnerabilities.
- `npm --prefix docs/architecture/contracts/events/checks test`: passed, 133 tests including all registry schemas/examples and new positive/negative cases.
- `openspec validate add-notification-event-contract --strict --no-interactive`: passed.
- `openspec validate --all --strict --no-interactive`: passed, 12 items; existing long-requirement informational notices.
- `make test-quick`: passed on clean baseline.
- Local Markdown target check: 7 contract/planning Markdown files, 22 relative targets, zero missing. External links not fetched; accepted ADR/source evidence read via committed Git objects.
- `git diff --check`: passed.
- `git diff --name-only 692b939 -- pkg services workers website proto envoy .github`: empty; no runtime, judge, gateway or CI edits.

The standalone Harness Engineering document is absent; applicable harness instructions are AGENTS.md,
openspec/config.yaml, docs/process/workflow.md and scripts/verify.sh. progress.md was absent at baseline.
The broader planned integration-events.md is absent. Neither absence is hidden by creating unrelated docs.
- `make test`: passed full Go tests/vet/race, benchmark/JWK checks, website typecheck/tests/build, Compose configuration and strict OpenSpec. Existing website ESLint warnings remain; no check was weakened.
- `GOTOOLCHAIN=go1.25.8 make test`: PASS. The initial ambient run used Go 1.27 and warned; this rerun used the required version. Existing website lint warnings remain.
- Final compatibility follow-up: exact numeric identity guards do not constrain unknown optional numeric fields; two additional raw fixtures cover wide integers/exponents. Final suite: 133 PASS.

## Round 2 remediation — independent Round 3 review required

Reviewed starting head: `96e409ff830a18c458d83cb2e083fc866089b17d`; PR #90 starting head:
`b37d8133f92baa7598efd740fbf071f4fe92d6ef`. Both clean, matching upstream and hosted draft heads; no
post-reviewed commits to reconcile. Fetched develop remains a395294. Accepted Round 1 corrections retained.

| Finding | Technical disposition | Evidence / actual runtime owner |
|---|---|---|
| G1-07 | Corrected type-derived lane description; every one of 14 routes now has aggregate kind/cohort expectations. Content review types share content-review; Contest types share contest-lifecycle. | semantics.md cohort table and registry fixture; committed M1-13 `db21357d0f661e6ba4d6a6668a0a5498c3f4f111` contracts/relay.md §§64–85. Concrete registry, mapping migration and cross-type barriers remain M1-13-owned. |
| G1-08 | Range-check only revisions declared by selected schema. Unknown optional revision strings, objects, numeric strings and wide raw integers remain opaque; producer rejects undeclared fields. | Controlled-outcome regression tests; no suffix-based conversion of arbitrary payload fields. |
| G1-09 | Retain original numeric tokens, including fractions rounding to safe integers. Selected numeric identities require canonical positive decimal token and exact 1..9223372036854775807 range. | Fractional/rounding/exponent/overflow/malformed cases; unknown numeric fields unconstrained; unsupported types skip payload rules after raw-size/envelope checks. |
| G1-10 | Restricted both track enums to dsa/beyond-leetcode; contest judged requires DSA and paired contest/admission fields. | Latest committed M1-03 `33b259473cc7d07b012842de92417b44fe25190f` contracts plus accepted ADR-0007 §4/§4.1. No standalone M1-04 contract found in fetched refs; runtime readiness not claimed. |
| G1-11 | Equal revision/equal AttemptID/conflicting verdict requires reconciliation in either order, including corrupted same-ID redelivery. All 14 types now appear in primary design inventory. | Synthetic projection tests and registry/design-table equality test. Task handoffs distinguish M1-06 contract verification from M2-01/M2-03 and other owners' durable runtime acceptance. |

Approval recommendations remain unapproved. Semantic decision record retains alternatives and requires a
supplemental architecture decision for any new Notification → Contest dependency. It describes a durable
race-safe authorization linearization point, reschedule ordering, stale senders and uncertain replies; a bare
validity read or expiring token alone is insufficient. Catch-up, SMTP uncertainty, moderation details, Auth
follow-up and M3-04 KPI handoffs still require their identified reviews. No accepted ADR or M1-13 artifact edited.

Commands/results in M1-06 worktree:

- Baseline `GOTOOLCHAIN=go1.25.8 make test-quick`: PASS; locked baseline contract suite: 133 PASS.
- `npm --prefix docs/architecture/contracts/events/checks ci --ignore-scripts`: PASS, locked dependencies, zero audit vulnerabilities.
- `npm --prefix docs/architecture/contracts/events/checks test`: PASS, 185 tests. Every registry/schema/example plus new compatibility, lexical, track, cohort and conflict fixtures validated.
- `openspec validate add-notification-event-contract --strict --no-interactive`: PASS.
- `openspec validate --all --strict --no-interactive`: PASS, 12 items; existing long-requirement informational notices.
- `GOTOOLCHAIN=go1.25.8 make test`: PASS, including Go tests/vet/race, website 24 files/620 tests/build, Compose and strict OpenSpec. Existing website lint warnings remain.
- `python /tmp/check-r2-docs.py 96e409f`: local Markdown targets/heading anchors checked; zero errors. The temporary checker reads changed Markdown links against existing relative files/headings; external links not fetched.
- `git diff --check` and reviewed-head changed-file allowlist checks: PASS; no legacy judge/runtime, protobuf, migrations, gateway, deployment or shared CI changes.

No failed or skipped local verification commands in this round. Synthetic tests do not establish durable runtime
correctness. Exact pushed-head hosted results and independent Round 3 review requests are recorded on PR #88.
