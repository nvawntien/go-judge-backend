# Application architecture

AstraCode connects guided study, community content and competitive practice. The [Next.js client](../../website/) presents learner and staff views. The following diagram groups logical components by interaction. [Deployment](deployment.md) distinguishes runtime activation from source availability.

```mermaid
flowchart TB
  Users[Learners and staff] --> Web[Next.js]
  Web -->|HTTP and streams| Edge[Envoy]
  Edge --> Identity[Auth]
  Edge --> Catalog[Problem]
  Edge --> Submit[Submission]
  Edge --> Contest[Contest]
  Edge --> Features[Learning and Discussion]
  Edge --> Views[Notification and Analytics]
  Identity -->|Account mail| SMTP[SMTP provider]
  Submit -->|Eligibility RPC| Catalog
  Submit -->|Contest admission| Contest
  Submit -->|Official jobs| Bus[Kafka]
  Bus -->|Jobs| Worker[Judge Worker]
  Submit -->|Run Code RPC| Worker
  Worker -->|Metadata RPC| Catalog
  Worker --> Executor[go-judge]
  Worker -->|Results| Bus
  Bus -->|Verdicts| Submit
  Bus -->|Domain events| Consumers[Interested service consumers]
```

## Boundaries and communication

[ADR-0007](adr/0007-service-boundaries-and-data-ownership.md) separates domain authority from projections. In the [Go services](../../services/), Gin routes and inbound HTTP, gRPC or Kafka adapters translate messages. Application use cases coordinate domain rules and outbound ports. Persistence, broker and RPC adapters implement those ports. Composition roots wire concrete dependencies. Keep transaction scope in the owning service. See [Submission internals](../../services/submission/internal/) and the earlier [layer guide](../codebase/ARCHITECTURE.md).

Use [REST contracts](contracts/openapi/) for client operations, [protobuf](../../proto/) for immediate internal decisions and [events](contracts/events/) when a consumer can catch up independently. Synchronous checks preserve current authorization but couple availability. Durable events let judging and downstream effects outlive an HTTP request at the cost of lag, duplicates and ordering concerns.

## From sign-in to verdict

1. Auth verifies accounts, signs JWTs and refreshes eligible sessions. Envoy validates protected calls. Services apply [revocation, role and resource checks](security.md). Simulated [membership](../../openspec/specs/membership/spec.md) extends access in Auth. Problem rechecks track and publication before returning full content or authorizing practice.
2. Submission validates the language and source and calls Problem with a [bounded RPC](../../services/submission/internal/adapter/outbound/problem/grpc_client.go). An unavailable authority cannot grant access. For an official request it commits the submission, current attempt and outbox row together. The relay publishes committed [jobs](../../pkg/judge/) to Kafka. A crash after send can cause redelivery.
3. [Judge Worker](../../workers/judge/internal/) retrieves current judging metadata and private tests, compiles and executes in the sandbox, then publishes a sanitized result. [Result application](../../services/submission/internal/application/usecase/result/apply_judge_result.go) checks AttemptID before changing the current verdict. A rejudge starts another attempt. Duplicate or stale results cannot supersede it.
4. Clients can observe server-sent events (SSE) and reread persisted status after disconnect. Interactive Run Code uses [unary RPC](../../proto/judge/v1/run.proto) with caller cases and a bounded timeout. It shares execution resources but creates no official submission. See [call sequences](../codebase/FLOWS.md).

## Journeys across owners

| Journey | Authority, handoff and failure handling |
|---|---|
| Contest and ratings | Contest owns scheduling, registrations and [admission](../../proto/contest/v1/judging.proto). Problem checks statement access independently. Contest projects judged attempts into standings and freezes inputs for finalization. Retry against the same snapshot to avoid double rating. Later contradictions enter correction review. See [Contest flow](../codebase/FLOWS.md#contest-lifecycle-and-results). |
| Learning and quizzes | Problem evaluates quizzes. Learning owns roadmap progress, readings and prerequisites. Kafka wakes [practice replay](../../proto/learning/v1/practice.proto) from authoritative Problem and Submission histories. Durable receipts prevent repeated credit. Stop advancement on a gap or digest conflict. |
| Discussion and moderation | Authors submit content for review. Discussion owns posts, comments, likes and reports. Problem owns challenge publication. Reviewers decide changes or publication under [moderation rules](../../openspec/specs/content-moderation/spec.md). [System Design](../../openspec/changes/archive/2026-12-16-add-system-design-track/) uses human grading for private work. |
| Notification | Event receipts and per-recipient effects separate duplicate delivery from new work. The [HTTP router](../../services/notification/internal/adapter/inbound/http/router.go) exposes Inbox reads, read state and ticket-based SSE. Recover from stream loss by refreshing Inbox. [Core](../../openspec/changes/archive/2026-12-13-add-notifications-core/) and [realtime](../../openspec/changes/archive/2026-12-13-add-notification-realtime/) have distinct evidence. Event coverage, SMTP delivery and frontend activation need separate verification. |
| Analytics | Kafka activity feeds an owned projection. [Analytics](../../services/analytics/internal/application/service.go) bounds observation to three seconds and Admin monthly reports to two. Use [coverage rules](../../openspec/specs/kpi-analytics/spec.md) when inputs are missing. A partial history cannot prove zero activity. |

## Delivery limits

Retry transient publication failures from durable state. Preserve identifiers across retries and investigate poison records separately. [NFR-R01–R06](../product/nfr.md) require evidence beyond successful broker acknowledgments, particularly for replay and duplicate external effects. The [S2 submission trace](../evidence/m0-14-native-gitops-acceptance.md) verifies one journey. Neither a handler nor a merged feature establishes a live end-to-end deployment. AI Tutor (F-19), external model access and its evaluation remain outside this baseline.
