# CONTEST-P0-01 bounded early source request

**Decision requested:** independent Gate 1 review of this planning checkpoint and a separate Orchestrator early Apply decision for tasks 1.1–1.5. The planned base is `93dd209ebc9eef85680711887c3d43d8b678e8b8`. Please record each decision against the exact planning commit in the draft PR.

The canonical M2-01 prerequisites M1-03 and M1-10 remain unchanged. The requested exception permits Contest-only source preparation ahead of their formal lifecycle completion so Notification can review immutable server behavior independently of native transport. It confers no authority for full M2-01 Apply or activation.

| Included under the requested exception | Authority boundary |
| --- | --- |
| Contest-owned identity, schedule, recoverable pending confirmation, immutable revisions, registration and eligibility, reminder identity | Typed Problem evidence boundary with deterministic doubles. No actual Problem integration or invented confirmed schedule. Prepare registration with a required transaction-bound publication seam. Keep runtime registration disabled until the concrete publication path and dependencies are approved. |
| ADR0014 domain/application operations and Contest-owned PostgreSQL implementation | Candidate SQL and executable deterministic/SQL test source only. No active migration, expected schema version change or execution against PostgreSQL. |
| Exact-source hosted verification and focused independent review | Use approved existing checks. If the new source requires a temporary module or hosted check enrollment, coordinate that shared surface and obtain its applicable authority before editing it. Treat absent check coverage explicitly. |
| Immutable source handoff to PR110 and Issue94 as accepted dependencies land | Report the exact commit, typed behavior and actual test evidence. SQL source, hosted results, live compatibility and operational acceptance are separate claims. |

The requested exception excludes scheduler/producer binding, native mapping adoption, server activation, module and CI registration, certificate provisioning, live migrations, resource execution, protected merges, deployment, ranking and all other owners’ source. Scheduler/producer integration requires follow-on Apply and coordination with Codex2 on the shared relay pin. Native decisions remain with the existing [PR110 packet](https://github.com/nvawntien/astracode/pull/110#issuecomment-7524083371), including E01 and the immutable start binding mapping. The dependency record remains [Issue94](https://github.com/nvawntien/astracode/issues/94).

After approval, the coordinator will pin the common transaction and domain contracts before delegating disjoint files. Phase 2 tests will keep source and fixture authority separate. The shared-host restriction continues until Codex1 releases it and the applicable execution authorization exists.
