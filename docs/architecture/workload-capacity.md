# Workload and capacity

[Launch assumptions and NFR-C01–C06](../product/nfr.md) give 2,000 registered users after month one, about 300 daily active users and up to 200 concurrent contestants. The following traffic mix is a planning model. One official submission generates one initial Judge job. Retries, rejudges, asset requests and internal calls add work.

## Demand model

| Interval | Assumed client behavior | External API requests/s | Official jobs/s | Custom runs/s |
|---|---|---:|---:|---:|
| Practice, daily mean | 300 users × (60 reads + 3 submissions + 2 runs) / 86,400 seconds | 0.226 | 0.0104 | 0.0069 |
| Practice, busy period | Illustrative 10× concentration of daily mean | 2.26 | 0.104 | 0.069 |
| Contest middle | 200 viewers poll every 5 s, plus 10 other reads/s | 52.5 | 2 | 0.5 |
| Contest first and last five minutes | Same reads, plus one custom run/s | 56 | 5 | 1 |

Totals include both write columns. With practice traffic continuing, plan for about 58.3 external requests/s at peak. Streams can replace repeated polling but add long-lived connections and reconnect bursts. A one-hour contest implies 9,000 official jobs and 2,100 interactive runs. Test start and finish separately because finalization adds reads and writes at the end.

## Supply and backlog

[M0-13 sizing](../evidence/m0-13-phase-a.md) places App on B4s_v2 (4 vCPU, 16 GiB) and Judge on B2ls_v2 (2 vCPU, 4 GiB). The [staging manifest](../../infra/kubernetes/gitops/staging/workloads.yaml) selects one Worker slot and executor parallelism one. [Local Run Code](../../services/submission/config/config.yaml) allows up to 16 concurrent requests with a 30 s deadline. Admission concurrency does not create execution slots.

For mean occupied slot time **s** seconds, arrival rate **λ** and **c** independent slots, demand is λs busy slots and ideal throughput is c/s. Include compilation and all cases. At an assumed one second per job and no competing runs, one slot serves one job/s. A five-minute peak adds (5 − 1) × 300 = **1,200 waiting jobs**. The two-job/s middle still grows the queue. With six mixed requests/s and equal service times, target at most 75% utilization for planning, giving ceil(6 / 0.75) = **8 slots**. At two seconds this doubles. These estimates assume enough CPU and memory per slot and cannot establish verdict p95.

- **Judge and Kafka.** Compare oldest pending outbox age, consumer lag, result lag and arrival versus completion rate. Proposed intervention when lag grows for two consecutive one-minute samples or estimated queue delay exceeds half the NFR-P03 budget. Throttle interactive admissions first, reserve official capacity and add isolated Judge nodes with sufficient partitions. Avoid acknowledging unfinished work. Drain time is backlog divided by positive spare throughput.
- **App and data.** Four cores share ingress, APIs, PostgreSQL, Redis, Kafka, MinIO and monitoring. Check burst credits, pool waits, WAL and disk latency, cache evictions, broker retention and object download misses before raising replicas. Bound connection pools in aggregate. A hot standings query or lock can dominate even at low average CPU. Verify reconnect and fan-out across replicas before scaling streams.
- **10× scenario.** At 2,000 contestants with unchanged cadence expect 400 polls/s, 100 other reads/s, 50 official jobs/s and 10 runs/s. That is 560 requests/s before practice. One slot would accumulate 14,700 official jobs in five minutes even without runs. At one second and 75% utilization the mixed estimate is 80 slots. Reduce redundant polling, partition work, separate stateful I/O from API replicas and verify deterministic scoring under retries. More workers on the same constrained host cannot deliver linear gains.

## Evidence boundary

[December 12 native S2 observations](../evidence/m0-14-native-gitops-acceptance.md) include one accepted submission chain and a 15-minute monitoring interval. Grafana peaked at 323.03 MiB working set and monitoring reached 1,263 active/head series. Private monitoring query p95 of 34.7 ms cannot predict learner API or verdict latency. [Observability](reliability-observability.md) describes the instruments. NFR-P01–P04, mixed-load fairness, doubling efficiency and the 10× breaking point still need representative load evidence. No new benchmark is implied.
