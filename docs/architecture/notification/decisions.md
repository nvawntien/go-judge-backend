# Gate 1 decision and coordination log

The explicit final Orchestrator direction now approves decomposition/allocation, digest product direction, durable polling/SSE, client-first sequencing and narrow GOV-01. Owner-specific and implementation/readiness gates remain pending; historical proposal alternatives below do not undo that decision. See [decision record](decision-record.md). This packet
does not approve itself, change the delivery plan, assign named members or waive runtime readiness.

| ID | Recommendation and alternatives | Approval / scope |
|---|---|---|
| D10-01 execution decomposition | Seven single-owner functional changes, foundation first, feature PRs to develop, final integration last. Single integration branch is the alternative but requires explicit workflow size/topology exception | Orchestrator now directs seven functional single-owner changes plus the separate SMTP prerequisite and independent develop PRs; their actual scopes still require Gate 1 before Apply. SMTP extraction is a separate small refactor prerequisite under workflow §4, not silently bundled into feature work. See contributors.md |
| D10-02 digest recovery window | Recommend 09:00 inclusive to 09:15 exclusive, same local day, no historical daily catch-up; alternatively skip missed run until next day. Freeze first successful nonzero snapshot and recipient population for retries | Orchestrator explicitly approves the [09:00,09:15) product direction; authoritative eligibility/queue/native semantics still require owner confirmation. Confirm queue definition, Moderator/Admin recipient roles and snapshot/restart semantics with Problem/Auth at Gate 1 |
| D10-03 private contracts | Auth email lookup + moderator-ID directory, Problem count snapshot and Contest authorization fields as drafted. Auth/Problem/Contest owners review their server contracts; M1-10 owns Notification clients and Auth integration scope | Accepted ADR-0007 already authorizes count/email lookups; ADR-0014 authorizes Contest protocol. Moderator directory is a new restricted background query requiring explicit architecture/owning approval under Proposed ADR-0015. No new core-journey or moderation-detail dependency |
| D10-04 realtime mechanism | Durable per-user version with bounded DB polling and latest-only SSE invalidation. Alternative Redis wakeup may optimize later but is not correctness authority | Orchestrator approves durable polling/SSE direction; C04/P05 measurement and implementation review remain required at Apply; no change to existing Submission SSE |
| D10-05 milestone dependency interpretation | Publish M1-10 contract/F-READY client checkpoint so M2-01 starts server/scheduler work; joint live acceptance follows, managed execution remains off meanwhile | Orchestrator explicitly approves this sequencing; do not require full M2-01 runtime before M2-01 may begin, or claim mock evidence is real integration |
| D10-06 physical/commit deadlines | Candidate bounded subprocess controller and exclusive in-app transaction barrier; preserve 30s/2s/5s/three-call Accepted ADR bounds. No relaxed deadline or DB-fence-only substitute | M1-10/M2-01 must prove stale-worker, clock, cleanup and durable commit cutoff behavior before execution. If feasibility proof fails, keep channel flags off and escalate; no new architecture accepted in this packet |
| D10-07 rollout/retention | No automatic effect-history purge, managed email off, digest/contest separately gated pending owners; feature flags externalized with startup validation | Readiness/retention owners approve policy/capacity before activation/deletion. No vendor, quota allocation, cloud resource or deployment selected |

## Existing accepted decisions retained

D01: Contest serializes immutable per-attempt grants with schedule/registration; an authorized old revision may
complete only within its original bound. D02: normal/catch-up share logical uniqueness and exclusive start cutoff.
D03: shared generic SMTP, separate policies/credentials; no auto-resend after indeterminate acceptance, even if
that misses a reminder; in-app is independent. D04: authenticated frontend → Problem for authorized historical
moderation details, never Notification → Problem detail RPC. D05: Auth account publication is a separate owning
follow-up requiring reviewed M1-13. D06: KPI completeness remains M3-04. These are not reopened.

## Review gates

This checkpoint requests Foundation-only Gate 1 using the shared contract/member packet; it is not runtime authorization for any child. The program is now repartitioned into eight actual single-owner proposals with exclusive delta ownership. Each still needs its own Gate 1 before Apply. Apply remains unauthorized. GOV-01 is explicitly approved only for the bounded M1-10 staging/dependency timing, not a generic exemption.

Exact directory/counts-r2 owning contract approvals are now supplied; see the registry/ADR0015 acceptance.
Auth-email, Problem historical-detail and Contest contracts remain independently gated. Actual private
listener/certificate/identity/capacity, frontend integration and server readiness remain unproven; contract
design approval does not assert those runtime results. Missing agreement blocks only the affected boundary.

## Focused Gate 1 governance

ADR-0015 is Accepted with independent ChatGPT review and explicit Orchestrator human acceptance. Exact
r2 native owner approvals/generated clients are recorded; B04 Apply and remote security gates remain.
F01–F09, A, C and B01/B02 do not depend on a running digest server.
The original program is now repartitioned; there is no pending decision to invent child IDs or duplicate deltas.
GOV-01 in program.md is approved only for M1-10 joint staging/dependency timing; it is not a general staging exemption. Canonical delivery plan/workflow remain unchanged; this explicit program-level interpretation is recorded in decision-record.md.

Digest [09:00,09:15), no historic backlog, eligible nonsuspended Moderator/Admin, Pending+claimed-undecided,
zero/no notice, frozen complete snapshots, advisory-lock plus durable uniqueness and explicit commit/cutoff
recovery product direction and exact r2 owner definitions are approved; actual source/server/managed proof remains gated. Auth's role-refresh policy stays unchanged; directory current-role selection
must not be confused with request authorization from an already valid role claim.
