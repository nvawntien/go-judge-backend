# Draft workload and capacity model

Status: **Draft workload model; planning assumptions approved by the Orchestrator**. These remain hypotheses,
not production measurements or M0-15 completion. Normal repository review and merge are still required.
Original draft base: develop `a395294d89933c96354ab38512609b1d08178a39`; synchronized with reviewed develop
`eff1bd491e5ac03d76248430652f09997cba9dbc` (M1-03, PR #87). Product targets remain in
[NFR](../product/nfr.md); this document derives workloads and a measurement method. Approval/merge of this PR is
required before other workstreams treat the revised NFR-C01 as the repository requirement. Existing evidence and
accepted architectural decisions remain unchanged.

## 1. Launch users and behaviour hypotheses

Preserve 2,000 registered users, approximately 300 DAU, up to 200 concurrent weekly contest participants,
a 90-minute contest and four DSA problems. Concurrency is a count of people/connections, not a request rate.
DAU does not imply all 300 people continuously submit. Rates describe aggregate arrivals; use distinct authenticated
participants, per-user pacing, eligibility and pending limits, realistic languages/testcase sizes and think time.
No change to access checks, rate limits, pending limits or sandbox limits is proposed.

For planning, 200 contestants make approximately seven official attempts each: e.g. four first attempts plus
three fixes/resubmissions on average, with unequal participation/solve distributions. This is not a claim that all
participants solve all problems, that an accepted verdict is required per problem, or that each participant has
seven simultaneous pending attempts. Instrument actual attempts, active users and timing later to revise the model.

| Contest phase | Duration | Official contest arrival rate | Expected count |
|---|---|---|---|
| First five minutes | 300s | 0.1/s | 30 |
| Following 80 minutes | 4,800s | 0.25/s | 1,200 |
| Final five minutes excluding the short burst | 290s | 0.5/s | 145 |
| One burst within the final window | 10s | 2/s, replacing 0.5/s arrivals | 20 |
| Total | 5,400s | Mean 0.258333…/s | 1,395 |

Derivation: `300×0.1 + 4800×0.25 + (300−10)×0.5 + 10×2 = 1395`;
`1395/200 = 6.975` attempts/participant. The burst adds 15 arrivals over the replaced baseline, not another 20
on top. Its exact location must be recorded; include a boundary-focused run near closing admission without moving
accepted work outside authoritative admission semantics. The replaced profile implied
`600×5 + 4800×2 = 12600` attempts, or 63 per contestant, without a behaviour justification.

Arrival counts are expected/planned counts, not exact per-second user quotas. A reproducible seeded schedule can
realize these counts with jitter and unequal user distribution; separately report scheduled, attempted, admitted,
rejected, ambiguous and dropped arrivals. A load generator limited by pending caps or capacity must not silently
substitute a lighter closed-loop test. Record those limitations and distinguish legitimate business rejection
from server failure. Never retry an ambiguous submission POST blindly.

## 2. Background practice and custom runs — proposed assumptions

These hypotheses need owner review and usage telemetry. They are deliberately separate from official contest
arrivals and do not derive demand from benchmark maxima. The daily examples are illustrative behaviour models,
not additional guaranteed product KPIs. They do not change PRD's combined practice/quiz KPI.

| Work | Assumption / derivation | Proposed aggregate arrival profile |
|---|---|---|
| Practice official submissions, ordinary day | Half of 300 DAU code; 150 people × 4 attempts = 600/day over 8 active hours (0.02083/s) | Approximately 0.02/s active-hours baseline |
| Practice official submissions during contest | Remaining ~100 active non-contest users × ~2 attempts over 90 minutes gives 0.0370/s | Round to 0.04/s throughout contest: 216 practice submissions; separate optional 0.1/s for 60s practice spike sensitivity run |
| Custom runs, ordinary day | 150 coding DAU × 6 runs = 900/day over 8 active hours (0.03125/s) | Approximately 0.03/s active-hours baseline |
| Custom runs during contest | ~6 runs/contestant plus ~180 background runs across the window, with late concentration | 0.1/s first 5m, 0.25/s next 80m, 0.5/s final 5m; one 1/s, 10s burst replacing final baseline: 1,385 runs total |

At 1×, aggregate official arrivals are contest + practice: 0.14/s early, 0.29/s middle, 0.54/s sustained final
and 2.04/s during the contest burst (without the optional practice spike). Align the custom burst in the adverse
mixed-load case for NFR-C06. The optional practice spike is an explicitly labelled sensitivity variant, not a
hidden addition to the canonical count. Background practice remains independent of Contest availability.

Custom runs currently use the synchronous Submission → Judge gRPC path and do not create official submissions,
judge-job outbox obligations or Kafka results. They still consume compilation/executor/CPU/memory/RPC capacity.
Measure their resource cost and contention separately, including current configured concurrency/admission limits;
no new queue or scheduling architecture is prescribed here. See [execution flows](../codebase/FLOWS.md).

## 3. Registration, reads and live connections

| Operation | Explicit planning assumption | 1× model |
|---|---|---|
| Account signup | PRD's ~300 verified registrations/week is not 300 logins/s; prepare test identities before measurement | Ordinary signup is low-volume; test Auth abuse/rate limits separately without weakening them |
| Contest registration | 200 registrations in a permitted 10-minute registration window; 20 in one 10s spike, 180 over remaining 590s | 0.3051/s outside spike; 2/s during spike; total 200. This does not choose the product registration cutoff |
| Catalog/problem/contest reads | Approximately 20 reads × 300 DAU over 8h gives 0.2083/s; round daytime baseline | 0.25 reads/s ordinary; budget 2 reads/s contest steady background |
| Contest start/preload | 200 participants × 6 page/API reads (contest/catalog plus four problems) over 60s | 20 additional reads/s for 60s; combined with 2/s background gives 22/s |
| Leaderboard polling alternative | 200 participants every 10s plus 50 spectators every 15s | 23.333… requests/s; randomize phases, bound response size and test synchronized polling as a separate adverse variant |
| Leaderboard SSE alternative | Same 250 viewers, one connection each, not 250 requests/s | 250 concurrent connections; ticket + stream setup gives 500 requests over 30s (~16.67/s); 10% reconnect over 10s gives 5 setup requests/s |

Polling and SSE are alternative primary scenarios; do not add both full populations without labelling a mixed
rollout sensitivity case. Existing Submission verdict SSE and future Contest leaderboard SSE are separate
connection populations/contracts. Record both if clients open both, including their tickets and reconnects.
For leaderboard fanout, measure events, bytes, connections, buffering and slow-client disconnection separately.
Illustratively, a 5s coalescing cadence across 250 viewers yields 50 frames/s; immediate fanout for 0.54 verdicts/s
would yield up to 135 deliveries/s before batching. These are alternative estimates, not a new M2-02 contract.
Payload size, coalescing, snapshots/deltas and spectator limits await contract engineering. Keep NFR-P04 unchanged.

Start/read bursts are independent of low early submission arrivals. Cache-hit assumptions must be reported and
cold-cache reads tested separately. All polling/SSE paths retain authentication, entitlement, ownership and
visibility checks. The four contest problems are shared hot keys; include unrelated practice keys and skew.

## 4. Publication and recovery demand

A submission is not a publication. The existing official path creates one judge-job outbox obligation per accepted
attempt and a later Worker-produced Kafka result (currently outside the shared outbox). Custom runs create neither.
Rejudge attempts, duplicate delivery, failed sends and domain facts add work separately. Accepted ADR-0005/0007
identity, dual-publication, ordering and consumer-effect idempotency rules remain unchanged.

For an owning relay, use `λ_new = λ_official × (j + e×r×d) + Σ(λ_other_fact × r_fact × d_fact)`:
`j=1` existing judge-job obligation, `e` additional facts per submission/terminal attempt, `r` required
representations and `d` destinations. Only count facts actually produced in that owning database; other services
have separate streams/stores/relays. M1-06 owns real schemas/mappings/inventory. `e=1`, `r=1 or 2`, `d=1` below
are synthetic sizing examples, not an approved event inventory. Publication demand may lag HTTP acceptance.

| 1× phase | Official contest + practice | Existing job obligations/s | Example jobs + one single-version fact/s | Example jobs + one dual-version fact/s |
|---|---|---|---|---|
| Middle | 0.29/s | 0.29 | 0.58 | 0.87 |
| Sustained final | 0.54/s | 0.54 | 1.08 | 1.62 |
| Short burst | 2.04/s | 2.04 | 4.08 | 6.12 |

Total contest-window official requests are `1395+216=1611`; the synthetic dual-version example creates 4,833 new
outbox obligations, plus approximately 1,611 result messages separately, before retries/other producers. These
are counts under assumptions, not observed broker throughput. Representations share a fact identity but have
independent publication identities/status. Retries preserve immutable bytes and can duplicate broker delivery.

Measure actual send invocations, durable dispatch reservations, known failed sends, unresolved uncertainty and
recovery resends separately; an attempt reservation is not proof that Kafka accepted anything. Estimate retry
amplification from measured outcomes, not a permanent fixed multiplier. Outage backlog is committed new work plus
unresolved earlier work; restoration traffic competes with new arrivals. A theoretical 2-publication/s scheduler
ceiling is above 0.54 official submissions/s, but may or may not cover aggregate publications/recovery. It is
neither measured capacity nor a reason to retain avoidable scheduler sleeps.

## 5. Launch, headroom and stress experiments

Scale offered workload with durations fixed. Synthetic extra actors/connections at higher multipliers are capacity
experiments, not a change to the 200-participant launch scope or a prediction of DAU. Keep data shape, problem mix,
authentication and resource configuration explicit; scale official, practice, custom, reads and connections by the
same factor in a mixed experiment, with separate component-isolation experiments for diagnosis.

| Family | Contest middle/s | Contest sustained final/s | Contest 10s burst/s | Contest total | Purpose |
|---|---|---|---|---|---|
| 1× | 0.25 | 0.5 | 2 | 1,395 | Representative launch acceptance under NFR-C01 |
| 2× | 0.5 | 1 | 4 | 2,790 | Headroom evaluation; report latency, backlog and resource margin |
| 5× | 1.25 | 2.5 | 10 | 6,975 | Intermediate stress and bottleneck evidence |
| 10× | 2.5 | 5 | 20 | 13,950 | NFR-C05 scalability analysis, then bounded stress to breaking point |

The first-five-minute rate also scales (0.1, 0.2, 0.5, 1/s). Sustained 5 contest submissions/s is the **10× stress**
final phase, not normal launch demand. NFR-C01 latency/error/no-loss acceptance applies at 1×. Evaluate 2× margin
without inventing a new release threshold; 5×/10× may expose saturation and must report it honestly. C05 still
requires analysis and a stress test to the breaking point with a separately approved resource/traffic budget.
For C02, an underloaded 1× arrival stream cannot prove a 1.6× capacity increase: compare one/two worker settings
under equal representative job mix with sufficient offered backlog/rate sweep to expose throughput. Keep C02's
existing target unchanged and label the capacity run separately from 1× latency acceptance. Preserve C06 by
including the custom profile with official work; isolate its contribution only in an additional diagnostic run.

## 6. Headroom, drain and sizing method

Use the constrained App VM budget in [ADR-0004](adr/0004-azure-topology-and-subscription-layout.md) (2 vCPU / 8GiB
planning shape shared by control plane, services, data stores and telemetry); verify actual configured quotas,
CPU credits, memory, disk/IOPS, PIDs, FDs, networks and competing containers for each experiment. Judge capacity
requires compile, testcase distribution/cache, official/custom concurrency and sandbox resources separately.
Lower demand does not justify weaker ownership, deadlines, security or recovery guarantees.

1. Record offered arrival schedule/counts, per-user constraints, accepted/rejected/dropped requests and test-client
   qualification. Run warm/cold variants; match the NFR-P03 eligible problem limits. Preserve phase timestamps.
2. Measure sustainable completion `μ` in the same units as demand `λ`, by component and end to end. A request,
   publication, verdict, testcase execution, SSE connection and delivered frame are different units.
3. Require stable queues and correct counts throughout the observation window and bounded recovery; a brief
   fast intake followed by growing lag is not sustainable capacity. Headroom is `μ/λ`, alongside CPU/memory/IO
   margin and tail latency, not a claim based on idle CPU alone. Avoid universal utilization percentages.
4. During a constant interval, estimate backlog change `ΔB≈max(0, λ−μ)×duration`; with a restored sustainable
   rate above new demand, `drain≈B/(μ−λ_new)`. Integrate changing phases rather than multiplying peak by 90m.
   Example only: the 6.12 publication/s synthetic burst against assumed μ=2 adds ~41.2 publications in 10s;
   continuing at λ_new=1.62 would take ~108.4s to drain. Neither rate is a measurement. Per-stream barriers,
   retries and late verdicts can lengthen this; reconcile every accepted attempt and required publication.
5. Size from measured per-operation CPU/service time, memory high-water marks, connection/process startup,
   durable storage growth and worst bounded concurrency, with idle baseline and safe recovery margin. Four
   process helpers cost at most four concurrent children but restart per publication in the current candidate;
   measure healthy broker handshakes/startup/cleanup and parent overhead before choosing capacity or packaging.
   A persistent supervised alternative needs separate review and equal cancellation/reaping guarantees.
6. Repeat each rate/configuration, report variance and the tested stable/saturating interval. Retest after a
   bottleneck fix. Do not project multi-node scaling as demonstrated capacity or silently raise resource limits.

NFR-P01–P05, A03, R01/R02 and all security/availability/integrity targets retain their values. A03 is final-verdict
completeness across the whole path, not outbox age. R01 reconciles accepted attempts through outage/restart; R02
still fences stale/duplicate results per AttemptID. Lower arrival demand does not permit dropping accepted work,
including verdicts after contest admission closes. Pending standings/rating finalization remains independent.

## 7. Existing methodology and retained evidence

Reviewed [Judge methodology](../../tools/benchmark/judge/METHODOLOGY.md),
[Judge reporting rules](../../tools/benchmark/judge/README.md#capacity-evidence-reports) and
[API benchmark scope](../../tools/benchmark/api/README.md). Sustained comparisons require repeated configurations,
actual arrival/accepted/completion timestamps, queue/drain coverage and explicit missing collectors. Client-limited
runs are not server saturation; right-censored E2E tails describe observed samples only. Compile overhead,
compile-excluded Judge Core, pipeline terminal throughput and client E2E remain separate measures.

The methodology retains interpretation of the historical v0.1.8/v0.1.9 1K burst artifacts: approximately 1.043
terminal completions/s is a censored pipeline observation, not Judge Core or sustainable end-to-end capacity.
One trace's compile/testcase/CPU timings are not population capacity. The 100K modes are identity cardinalities,
not 100K requests/s; realistic ticket/SSE coverage and admission-only scope have different denominators. No result
or archive is edited/relabelled in this PR. Raw historical benchmark result sets are not versioned in this develop
checkout; their methodology descriptions do not independently establish a new capacity number.

Committed M0-14 `load-execution.json` at `0a3ca4429c68e9a7ca66409125f09b90502879e2` was inspected through Git:
it records synthetic fixture/executable/probe/metric evidence, not the proposed 90-minute mixed contest profile.
Its original claim remains scoped to its fixture. Native evidence/resource acceptance remains with its owner.
A successful outbox unit or database recovery test likewise proves that protocol, not full Contest NFR acceptance.

For retained evidence, append a new comparison manifest later: exact tested SHA/environment, original workload,
evidence hash/location, demonstrated scope, limitations and whether it covers each revised 1× scenario. Existing
accepted evidence stays valid for its original scope; new workload coverage requires new evidence or an explicitly
reviewed justified mapping. Do not silently invalidate it or declare the revised workload passed retroactively.

## 8. Active changes and milestone handoffs

| Owner/change | Required review or future acceptance effect |
|---|---|
| M0-14 PR #84 | Preserve metric identities/freshness/native evidence and owner scope; label fixture traffic separately; no new demand/capacity claim from this product draft |
| M1-13 PR #89 | Scheduler right-sizing must use publication demand, avoid batch barriers and sleeps; maintain reliable bounded lifecycle. Isolated evidence remains valid; this unmerged draft is sensitivity input only |
| M1-06 PR #88 | Owner supplies real event inventory, producer/destination/representation multiplicities and lane mappings for publication estimates; no schema changes here |
| M1-03 PR #87 / M1-04 | Preserve access checks and transitional premium protection in reads/submissions; add mixed-track access paths to later workload fixtures only within authorized scope |
| M1-11 PR #90 / M1-10 | Email delivery/backoff is separate from core journeys; account for actual delivered notification facts/recipient work when present, without exposing addresses or taking over contracts |
| M0-15 | This is one draft input only; full workload/capacity, deployment/cost/security/application/data/canvas work and approval remain open |
| M2-01 / M2-02 / M2-03 | Admission boundary and late-verdict reconciliation, 200-participant visibility/authorization, polling/SSE, staged standings/rating finalization; retain settled ranking and no-freeze rules |
| M2-06 | Demonstrate worker scaling under a representative saturated job mix, not underloaded 1× arrivals; retain C02 target and official/custom isolation |
| M2-07 | New reproducible 90-minute 1× mixed profile, 2× headroom, 5× stress, 10× C05 analysis/breaking-point budget; phase/burst/recovery latency, errors, accepted-attempt and publication reconciliation |

The Orchestrator has approved the planning hypotheses and experiment distinction in this draft. Remaining
decisions: assign owners/budgets for measurements, review optional sensitivity cases as experiments, select
leaderboard fanout/connection contracts and approve any subsequent NFR revision. No delivery-plan edges, accepted ADRs, existing specifications or member proposals are changed here.
