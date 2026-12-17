# Orchestrator approvals and review boundaries

Source: explicit Orchestrator instructions in this session, dated 2026-12-06, following supplied independent
Round 3 PASS at M1-06 `a7743a5890d01892a3545b0502ff5743448e1ff8` and M1-11
`46297e3d612da09ef9c940496803cfd1230f85de`. Those hosted heads had 19 successful checks and three intentional
skips each. This records supplied human decisions; it does not fabricate a GitHub review or another owner's
sign-off. The agent has not independently approved its own work.

| Decision | Approved policy / ownership | Remaining gate |
|---|---|---|
| D01 | Restricted background Notification → Contest authorization; durable linearization against schedule changes; immutable reminder/revision/recipient/channel/attempt/expiry binding; legitimate old-schedule attempt may complete within its original bound | Detailed ADR-0014 protocol independent review, then M2-01/M1-10 native contract and runtime acceptance; no bare lookup/cache/token-only implementation |
| D02 | Normal 30-minute reminders plus eligible late-registration/new-revision catch-up before applicable start; same logical uniqueness/kind; no new obsolete authorization or deadline extension | M2-01 scheduling and M1-10 delivery acceptance; existing authorized attempt governed by D01 |
| D03 | Shared generic SMTP transport; independent Auth/Notification adapters/policies/templates/credentials; no automatic indeterminate resend; durable transient non-acceptance required for retry; missed reminder accepted to avoid duplicate application attempts | ADR-0009 accepted by explicit Orchestrator governance; owner implementation/security/quota/capacity/readiness reviews remain mandatory; managed email disabled |
| D04 | Problem-owned authenticated moderation detail API; Notification stores IDs/categories; frontend reads Problem; ownership/staff/history/visibility/fail-closed checks; no Notification detail RPC | M1-07/M1-10 endpoint/native contract and runtime acceptance |
| D05 | Auth owns registration/verification publication, using reviewed M1-13 shared outbox | Separately authorize proposed Auth work item and plan integration in [handoffs](handoffs.md); no Auth producer implementation here |
| D06 | M3-04 owns unresolved KPI sources, denominators, cohorts, history, calendars and classification | Close all [audit](analytics.md) limitations before complete KPI coverage; no Analytics implementation/dependency invented here |

## Gate 1 and contract-only Apply

Independent finalized-head review PASSED M1-06 `81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d` and M1-11
`1988d5ef113dcf08e78a5cb3d79ba100c857b587`, with 19 successful hosted checks and three intentional skips each.
The Orchestrator then explicitly approved **M1-06 Gate 1 at the exact reviewed SHA** and authorized execution
of all 14 contract-only Apply tasks. This supplied human approval supersedes the earlier hold; it is not
agent self-approval or a fabricated GitHub reviewer record. All 14 tasks are reverified with actual evidence
under that authorization and are complete at the contract boundary.

Contract-only completion preserves 14 event types, six ordering cohorts, D01–D06, the approved mapping and
archive-compatible permanent suite. It does not require ADR-0014 protocol acceptance or downstream runtime
completion. ADR-0014 remains Proposed pending focused independent review; its acceptance and implementation
are separate gates. Accepted ADR-0009 and its historical review pin remain unchanged on PR #90.

No production runtime Apply, merge, actual archive, deployment, managed-email activation or owner readiness
sign-off is authorized or implied. Both PRs remain draft pending final independent review of their completion
checkpoints. Auth, Notification and deployment owner implementation/activation gates remain mandatory.


## Final completion and protocol acceptance addendum

Independent completion review PASSED PR #88 `84fa257a57c6fb5f43282e8748e8b41ffb4d9135` (14/14 contract tasks)
and PR #90 `2cb33618b5a1bf4525b73594eedd188c8372708c` (ADR0014-R01/R02), with 19 successful checks and three
intentional skips each. The Orchestrator explicitly accepts the reviewed ADR-0014 protocol and bounds.
The [Accepted ADR-0014 metadata checkpoint](https://github.com/nvawntien/astracode/blob/8a498df41da02349cfa61ba90c94d7f974146737/docs/architecture/adr/0014-contest-reminder-authorization.md)
is `8a498df41da02349cfa61ba90c94d7f974146737`. Earlier Proposed/review-pending status statements above are
historical records, superseded by this supplied human acceptance; their original wording remains intact.

ADR-0009 remains Accepted and unchanged. M1-06 contract-only completion is accepted; all 14 types/six cohorts
and completed evidence remain preserved. Protocol acceptance does not authorize production Apply or replace
M1-10/M2-01 physical fencing, exclusive deadline, durable authorization, channel recovery, security, capacity
and owner-readiness proof. Both PRs remain draft until final merge authorization and formal GitHub review.
No merge/archive/deploy/provisioning/managed-email activation is authorized. Any M1-06 staging substitution
requires separate explicit approval; no general documentation-only exception has been silently applied.
