# AstraCode architecture

**Start with the [Architecture Canvas](canvas.md)** for the grader's guide to M0-15. The seven v1 documents describe the December 17 source snapshot and identify where evidence remains incomplete.

| Document | Status | Use it to understand |
|---|---|---|
| [Canvas](canvas.md) | v1 | Product goals, users, trade-offs and evidence |
| [Application](application.md) | v1 | Components, service ownership and synchronous and asynchronous journeys |
| [Data](data.md) | v1 | Relationships, consistency, private objects, migration and recovery |
| [Deployment](deployment.md) | v1 | Local and Azure topology, GitOps, promotion and rollback |
| [Security](security.md) | v1 draft | Trust boundaries, controls and residual risk |
| [Workload and capacity](workload-capacity.md) | v1 estimate | Practice demand, contest peaks, backlog and 10× sensitivity |
| [FinOps](finops.md) | v1 estimate | Subscription responsibilities, unit costs and 5× sensitivity |

## Supporting documents

- [Architecture decisions](adr/) record trade-offs under the [ADR process](../process/workflow.md#10-adrs). [ADR-0017](adr/0017-s2-on-demand-and-application-gitops.md) supersedes historical S2 time restrictions.
- [S2 operations](s2-operations.md) and the [S1 release guide](s1-release.md) cover environment procedures. [Reliability and observability](reliability-observability.md) complements the [native monitoring evidence](../evidence/m0-14-native-gitops-acceptance.md).
- [Contracts](contracts/README.md) index interface conventions. [Notification planning](notification/program.md) provides historical context. [ADR-0015](adr/0015-notification-moderator-directory.md) records the accepted directory decision.
- [Codebase notes](../codebase/) describe individual implementation paths. Check current source for later additions. Separate integration-event and AI architecture views remain outside M0-15.

Update affected views when ownership, deployment or assumptions change. Keep [targets](../product/nfr.md), [behavior](../../openspec/specs/) and [observations](../evidence/) in their respective sources.
