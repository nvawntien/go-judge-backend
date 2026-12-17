Addresses: NFR-O01, NFR-O02 (partial), NFR-S08 | Follows: ADR-0004, ADR-0011, ADR-0012, ADR-0013

## Why

Archived M0-13 establishes protected staging delivery, but the current Go logs lack consistent structured operation correlation and staging has no centralized log or basic metrics view. M0-14 gives one implementation owner a lightweight way to follow a synthetic submission through its persisted verdict and diagnose service health within the existing two-node footprint.

## What Changes

- Extend Zap and existing context, middleware, response and gRPC packages with a documented log schema, safe diagnostics, correct completion/recovery ordering, bounded volume, and synchronous correlation.
- Carry optional `correlation_id` through durable legacy judge job/result JSON and retries, with deterministic historical-attempt fallback. Proposed **NON-BREAKING**, subject to the compatibility matrix in `contracts/`.
- Instrument basic traffic, latency, failures, in-flight work, process resources, judge execution/verdicts and read-only backlog observations with bounded Prometheus labels. Record health and freshness explicitly.
- Deploy one Alloy, VictoriaLogs, Prometheus and Grafana instance on App through existing immutable release and Kustomize controls. Collect App and Judge workload logs through scoped Kubernetes API reads. Provision two dashboards and authenticated operator browser access through a dedicated, separately approved Traefik HTTPS route with operator-only mTLS and expiring session authorization. Grafana and its datasources remain private ClusterIP services.
- Validate resource limits, three-day retention and a provisional 4 GiB telemetry allocation with enforced filesystem isolation. Keep acceptance open until actual protected S2 evidence exists.

### Scope and exclusions

NFR-O01 covers Envoy, Auth, Problem, Submission and Judge Worker correlation. NFR-O02 is partial, covering the instrumentation and dashboards listed in the design. Comprehensive per-service saturation, Pod resource history, SLOs, tracing, alerting, KPIs and full workload capacity remain future milestones.

Scope excludes production, Azure provisioning/startup, pipeline enable flags during Propose, extra VMs/disks/paid services, HA, autoscaling, Operator stacks, Tempo/Jaeger, OpenTelemetry infrastructure, Elasticsearch/OpenSearch, full backup/DR, M1-13 relay reliability changes and M0-15 architecture generation. Existing M0-13 failures and deferred experiments retain their own acceptance obligations.

## Capabilities

### New Capabilities

- `observability`: safe structured diagnostics, synchronous and durable correlation, basic metrics, private centralized querying, resource containment and evidence-backed staging acceptance.

### Modified Capabilities

None. Canonical `environment-delivery` owns immutable delivery, isolation, migration fencing and operating windows. This change integrates monitoring under those requirements. Canonical judging, submission, code-run and realtime-updates retain business semantics.

## Impact

Affected implementation areas are `pkg/logger`, `pkg/requestctx`, `pkg/middleware`, `pkg/response`, `pkg/grpc`, `pkg/judge`, service and Worker composition, judge Kafka adapters, Submission outbox and result boundaries, Envoy generation, `infra/kubernetes`, retained-storage setup, release inventory verification, a separately reviewed protected-main compatibility transition and operational documentation. Reuse Zap, Sarama, shared gRPC options, existing health probes and release controls. Add Prometheus client instrumentation and the four owner-selected monitoring components.

No SQL migration is anticipated because the outbox already persists serialized JSON. No proto change is anticipated. Contract drafts cover additive legacy fields, transport correlation and private metrics. ADR-0005 remains Proposed and is a convention reference, with its known HTTP mapping discrepancy recorded in the design. A new ADR is unnecessary for this reversible baseline within the accepted topology and security decisions.

Dependency is archived `azure-walking-skeleton`, merged develop baseline `8c377b0492ccf9b50d42ae322aea54d886661eaa`. Gate 1 is a draft planning PR. Apply requires Gate 1 approval and a new apply request. The pre-merge implementation checkpoint completes seven offline tasks out of eight. The separately reviewed compatible protected-main publisher/control-plane transition precedes implementation merge and canonical v2 publication. Protected host-reader installation precedes exact v2 deployment. Task 6.2 then requires actual S2 evidence including interactive dashboards and Explore. Independent reviews, operational approvals and archive remain distinct gates. The new operator ingress exposure requires explicit Gate 1 acceptance and later operational authorization.

Task 5.1 review checkpoint: native testing exposed a pinned-Traefik incompatibility in the original operator certificate forwarding setting. The owner authorized preparation of a focused review-only compatibility correction. See `review-task5-operator-compatibility.md`; this is not design approval, live enablement or completion of Task 5.1. The six work packages, eight tasks, 14 requirements and 43 scenarios remain unchanged.

### Rebaseline decision — December 2026

Retain the essential logging, private metrics, authenticated Grafana, exact release compatibility, isolation, safe lifecycle and actual staging acceptance. Defer the original 30-minute offline quantitative capacity characterization and additional advanced stress permutations to `harden-observability-reliability-and-capacity`; they remain DEFERRED / NOT VERIFIED. Existing successful and failed evidence remains valid in its original scope. The two-second operator revocation guarantee and real denial through an available route remain mandatory. The original 5/8 checkpoint and remaining task history are preserved; no task is completed by this revision. See `rebaseline.md` for evidence and remaining gaps.
