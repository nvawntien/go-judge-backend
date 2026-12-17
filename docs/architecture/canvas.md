# AstraCode Architecture Canvas

**M0-15 · 17 December 2026** · [Architecture index](README.md) · [Delivery plan](../product/delivery-plan.md)

Start with a learner submitting code. The platform must return a trustworthy verdict, protect hidden tests and let other features consume the result even when a service is temporarily offline.

| Concern | Architectural response | Evidence or basis |
|---|---|---|
| Business | Combine guided study, practice and competition in one [application](application.md). | [Product goals](../product/prd.md) |
| Users | Guests discover content, learners practise, moderators review and administrators manage [access](security.md). | [Roles and journeys](../product/frd.md) |
| Functions | [Workflows](application.md) connect judging, quizzes, roadmaps, contests, discussions and Inbox. | [Behavior specifications](../../openspec/specs/) |
| Quality | [Reliability](reliability-observability.md) depends on durable submission intent and attempt-aware verdicts (NFR-R01/R02). | [S2 trace](../evidence/m0-14-native-gitops-acceptance.md) |
| Workload | [Capacity model](workload-capacity.md) estimates demand for 300 daily users and 200 contestants. Peak throughput remains unverified. | [NFR-C01–C06](../product/nfr.md) |
| Application | [Components](application.md) use synchronous eligibility checks and asynchronous official judging. | [RPC](../../proto/) and [Judge messages](../../pkg/judge/) |
| Data | [Service-owned databases](data.md) separate authoritative rows from projections and private objects. | [Ownership decision](adr/0007-service-boundaries-and-data-ownership.md) |
| Cloud | [Deployment](deployment.md) splits App and Judge on Azure. S2 has dated GitOps evidence. S1 release remains separate and S3 is deferred. | [Staging operations](s2-operations.md) |
| Security | [Trust boundaries](security.md) protect Premium reads and isolate untrusted code. Privileged execution remains a risk. | [Executor decision](adr/0012-judge-executor-trust-boundary.md) |
| Cost | [FinOps](finops.md) models retained costs and 5× growth. Single nodes economize on compute at the expense of redundancy. | [Historical rates](../evidence/m0-13-phase-a.md) |

Source availability, desired deployment and observed operation are distinct. The linked S2 evidence covers specific versions. It does not certify production, disaster recovery, every feature or AI Tutor.
