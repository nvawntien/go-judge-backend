# M0-14 acceptance rebaseline

Owner direction: practical usable baseline, preserving existing security and external contracts. Historical checkpoint: 5/8 at `879fb9709239bc73878303628a3423593c9cca04`; no task checkbox changes. Original 30-minute criteria remain recoverable in Git at this commit, design.md:139 and tasks.md:30. No native run is active; previous owner window was released after independent cleanup.

| Class | Requirement and evidence | Gap / smallest remaining verification |
| --- | --- | --- |
| Essential | Structured logging, correlation and private metrics implemented; Phase C and actual synthetic native collector queries passed. | Actual S2 application activity and end-to-end correlation remain unverified. |
| Essential | Both Grafana dashboards, Explore and access denials passed on disposable native fixture. | Verify actual revocation through an available route within the existing two-second guarantee; do not treat 404/502 as denial. |
| Essential | 4 GiB isolation, retention, mount gates and release readers implemented; retained-before captured. | Actual retained restart and same-data retrieval; normal shutdown/cleanup and core independence. |
| Essential | Existing resource limits and sample/cardinality guards retained; actual sample-limit recovery passed. | Observe normal representative operation, OOM/restarts, storage and useful queries; report actual duration and no capacity inference. |
| Contract | Dedicated mTLS, source restrictions, expiring separate grant, Grafana authentication, private backends, two-second revocation and release/epoch binding. | Remain mandatory; any proposed change to these guarantees needs explicit owner approval. |
| Contract | Exact v1/v2 publisher/readers, protected merge/publication order, S2 window, off-time and M0-13 follow-ups. | Remain separately gated; no live authorization implied. |
| Hardening | 30-minute continuous synthetic characterization: peak working set <=80% component limit, mean CPU below limit, no OOM/restart/eviction, filesystem <80% of 4 GiB, series <=6000, dashboard/Explore p95 <=5s; actual samples and gap criteria in prior design and fixture. | DEFERRED / NOT VERIFIED. Risk: sustained headroom and latency unknown. Trigger before increased staging load, capacity commitments or production use; depends on isolated host window, stable source and retained baseline. |
| Hardening | Exhaustive overload, rotation/backpressure, cross-process clock assurance beyond two-second security proof, retirement/recovery permutations and long synthetic orchestration. | Additional campaigns DEFERRED / NOT VERIFIED; preserve existing safeguards/tests and actual results. Trigger recurring loss, lifecycle incidents or scaling; depends on approved workload and resource window. |

Actual historical native 14-phase subset, collector loss observations, failed retirement proof and independent cleanup are recorded in `docs/evidence/m0-14-native-completion.md`. Synthetic activity does not prove real application traffic. The previously accepted five-mode and Phase C evidence remain scoped to their original inputs. No additional fixture is authorized by this edit.

Development contributors may use the source-pinned logging/request context and private metrics packages at the checkpoint above, subject to independent integration and exact release compatibility. Development readiness does not imply merge, staging or formal acceptance. M1-13 Task 2.6 handoff remains withheld pending its own corrected review; no dashboard semantics are adopted here.

The former same-fixture 16-phase gate belongs to the deferred full 30-minute measurement; do not represent historical receipts as a new fixture. Essential revocation and retained-data evidence must be actual and bound to the relevant run. Owner authorization for any new resource-sensitive execution remains necessary. Task 6.1 and the separate S2 Task 6.2 stay open, with independent Gate 2 review required.
