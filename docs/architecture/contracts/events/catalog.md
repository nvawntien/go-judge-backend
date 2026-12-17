# Domain event inventory

NON-BREAKING initial domain contracts; 14 event types and six semantic ordering cohorts.
Independent finalized-head review passed at `81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d`; the Orchestrator approved Gate 1 and all 14 contract-only tasks are reverified complete. D01–D06 are approved; ADR-0014 remains Proposed for focused independent review, separately from contract completion.
This permanent catalog is the inventory used by the contract suite, independent of active OpenSpec paths.

## Event inventory

| Producer / later change | Type | Subject / key | Trigger and consumers |
|---|---|---|---|
| Problem · M1-07/M1-08 | `astracode.problem.content-submitted.v1` | Content item | Content submission is recorded for review. Analytics. |
| Problem · M1-07/M1-08 | `astracode.problem.pre-check-completed.v1` | Content item | An automated pre-check outcome is recorded. Analytics for all outcomes. Notification for `failed`. |
| Problem · M1-07/M1-08 | `astracode.problem.review-pending.v1` | Content item | Successful pre-check commits the actual Pending transition. Analytics for review duration. |
| Problem · M1-07/M1-08 | `astracode.problem.moderation-decided.v1` | Content item | Review decision commits. Notification and Analytics. |
| Problem · M1-08 | `astracode.quiz.answered.v1` | Quiz attempt | Answer outcome commits. Learning and Analytics. |
| Submission · M2-01 | `astracode.submission.judged.v1` | Submission | A terminal verdict commits for the current attempt. Contest, Learning and Analytics. |
| Contest · M2-01 | `astracode.contest.registered.v1` | Contest | Registration commits. Analytics. |
| Contest · M2-01 | `astracode.contest.starting-soon.v1` | Contest | Normal 30-minute or eligible catch-up reminder recorded once per revision/recipient/kind. Notification. |
| Contest · M2-01 | `astracode.contest.standings-finalized.v1` | Contest | Reconciled standings revision and immutable rating input commit. M2-03 rating and Analytics. |
| Contest · M2-03 | `astracode.contest.finished.v1` | Contest | Final standings and ratings are recorded. Analytics. |
| Learning · M2-04 | `astracode.learning.node-completed.v1` | Roadmap node | Node completion recorded for one user. Analytics. |
| Auth · D05 publication follow-up | `astracode.auth.user-registered.v1` | User | Account creation commits. Analytics. |
| Auth · D05 publication follow-up | `astracode.auth.user-verified.v1` | User | Account verification commits. Analytics. |
| Auth · M1-04 | `astracode.auth.entitlement-changed.v1` | User | Premium is granted, extended or revoked. Analytics and later Notification. |
| Auth · M4-12 | `astracode.auth.premium-notice.v1` | User | One scheduled reminder from 72 hours before expiry until expiry (exclusive), or natural expiry. Revalidate the current term. |
| Auth · F-12 | `astracode.auth.user-followed.v1` | User | A new follower edge committed. Notification Inbox for the target. |

See the [registry](registry.json) for payload schemas, producer source/topic, key and aggregate/cohort metadata;
[examples](examples.json) for all types; [semantics](semantics.md) for transaction, revision and lifecycle rules;
[handoffs](handoffs.md) for prerequisites and runtime acceptance; [KPI audit](analytics.md) for coverage limits.
The Kafka key is the UTF-8 subject, with exact numeric identity rules in the [verification guide](README.md).
Concrete representation lanes and delivery recovery remain M1-13-owned. No runtime implementation is implied.
