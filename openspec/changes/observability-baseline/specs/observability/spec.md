## Purpose

Provide safe operation correlation, centralized diagnostics and basic health and metrics visibility for AstraCode staging within its existing protected infrastructure.

> Current S2 override: ADR-0017 supersedes operating windows, source-IP/client-certificate
> ingress grants, session-start/expiry and guest-launch/shutdown prerequisites in
> OB-11/OB-13 and their historical scenarios below. Ordinary S2 uses native Grafana
> authentication/roles/session revocation and native Argo lifecycle; none of those
> superseded grants gates startup or deployment. All unrelated security, storage,
> isolation and actual-acceptance requirements remain. S3 is deferred until features
> and production are complete. Historical evidence is preserved.

## ADDED Requirements

### Requirement: OB-01 Consistent application records

Managed Go services SHALL emit single-line structured records containing UTC time, severity, stable service, verified environment and release identity, event and safe message. Applicable records SHALL carry operation correlation and typed diagnostic fields.

#### Scenario: Managed and local output

- **WHEN** each managed Go service handles a synthetic operation and a developer runs its local console mode
- **THEN** managed output parses as one JSON object per line with the common schema, and local output is readable without ANSI sequences embedded in structured values

#### Scenario: Identity is unavailable

- **WHEN** a development process lacks verified deployment or build identity
- **THEN** its identity is explicitly unknown or local and never presented as a verified staging release

### Requirement: OB-02 Complete request outcomes

The system SHALL record one completion for each ordinary application request, including rejection and recovered panic, using the actual committed status, classified application outcome, route template, duration and response size. Telemetry SHALL preserve existing response behavior.

#### Scenario: Ordinary completion matrix

- **WHEN** success, authentication rejection, authorization rejection, validation failure, throttling, unmatched route and application failure are exercised
- **THEN** each request yields one completion with duration, actual status and appropriate severity, with a bounded unmatched-route value and no raw path

#### Scenario: Recovered panic before response

- **WHEN** a handler panics before committing its response
- **THEN** recovery returns the existing internal-failure response and the completion record observes the recovered failure and elapsed duration

#### Scenario: Recovered panic after response

- **WHEN** a handler panics after committing response headers
- **THEN** the completion reports the committed status and a panic outcome without claiming a different status reached the client

#### Scenario: Application failure with client HTTP status

- **WHEN** an existing internal application error maps to a client HTTP status
- **THEN** the diagnostic record identifies the platform failure and actual HTTP status while the public response semantics remain intact

### Requirement: OB-03 Stream and probe observations

Long-lived streams SHALL have connection lifecycle, duration and classified termination observations separate from ordinary request latency. Successful routine probes SHALL be suppressed in logs and probe failures SHALL remain visible at bounded frequency.

#### Scenario: Stream termination

- **WHEN** a stream completes, is cancelled, fails a write, or closes during service shutdown
- **THEN** one connection completion records the applicable outcome and duration without per-message logs, and ordinary request latency excludes the stream lifetime

#### Scenario: Probe failure burst

- **WHEN** successful probes are followed by repeated failing probes
- **THEN** successes produce no routine access logs, failures produce bounded diagnostic records with suppressed counts, and health observations retain failure visibility

### Requirement: OB-04 Synchronous correlation

The gateway and Go transports SHALL propagate one validated operation correlation through synchronous calls. Invalid, absent or ambiguous external metadata SHALL be replaced safely. Correlation SHALL confer no authentication, authorization or idempotency authority.

#### Scenario: Gateway ingress

- **WHEN** a client sends missing, valid, malformed, oversized or duplicate correlation headers through managed ingress
- **THEN** the trusted edge supplies one normalized identifier and gateway and downstream records agree on that identifier

#### Scenario: RPC propagation

- **WHEN** a correlated operation makes unary or supported streaming service calls with existing metadata, deadlines and cancellation
- **THEN** client and server observations retain correlation and unrelated metadata, report final RPC outcome and duration, and preserve cancellation and authentication

#### Scenario: Internal metadata edge cases

- **WHEN** a local HTTP or internal RPC request has missing, malformed or duplicate correlation metadata
- **THEN** one safe identifier is selected for the operation and diagnostic parsing grants no trusted user identity

#### Scenario: Interactive Run Code

- **WHEN** a user invokes a custom run
- **THEN** Submission, Worker and downstream RPC observations share its operation correlation without creating an official judging attempt

### Requirement: OB-05 Durable attempt correlation

Official judging SHALL preserve correlation through durable enqueue, relay restart, broker delivery, retries, execution, result publication and verdict persistence. Submission identity, attempt identity and diagnostic correlation SHALL retain their distinct meanings.

#### Scenario: Submission through persisted verdict

- **WHEN** a synthetic submission is accepted and judged
- **THEN** an operator can query gateway, synchronous dependency, committed enqueue, relay, Worker and persisted-verdict records with the same correlation and correct submission and attempt identities

#### Scenario: Restart and retry

- **WHEN** the relay restarts after durable enqueue or a consumer retries a message
- **THEN** the original correlation survives and duplicate delivery retains existing attempt fencing and idempotency behavior

#### Scenario: Historical attempt

- **WHEN** a historical job or result lacks usable correlation and carries a valid attempt identity
- **THEN** all attempt-scoped stages derive the same deterministic diagnostic correlation from that attempt and explicitly record the fallback source, including after serialization or reconstruction of the synthesized value

#### Scenario: Rejudge

- **WHEN** a moderator or administrator rejudges a terminal submission
- **THEN** the submission identity stays the same while the new attempt has the new operation correlation and stale results retain existing fencing

#### Scenario: Propagated historical fallback provenance

- **WHEN** a historical attempt's synthesized correlation is serialized into a result, propagated across retry, or reconstructed after restart
- **THEN** attempt-scoped diagnostics retain the same correlation and legacy-attempt provenance even when the correlation field is now populated

### Requirement: OB-06 Compatible diagnostic metadata

Additive message correlation SHALL support historical messages and mixed-version producers and consumers. Malformed diagnostic metadata SHALL preserve existing business validation and processing semantics.

#### Scenario: Mixed versions

- **WHEN** old and new producers exchange judge jobs and results with old and new consumers
- **THEN** historical fields and outcomes remain compatible, new consumers apply documented fallback, and old consumers tolerate additive metadata

#### Scenario: Invalid metadata and dead letters

- **WHEN** a message has unusable correlation or is sent to dead-letter handling
- **THEN** safe diagnostics retain validated attempt fallback or available broker coordinates without logging payloads or altering retry and offset semantics

### Requirement: OB-07 Truthful durable events

Successful business diagnostics SHALL follow the corresponding successful operation or transaction. Broker acknowledgement and durable outbox publication status SHALL be distinguishable. Skipped stale or duplicate results SHALL never appear as newly persisted verdicts.

#### Scenario: Enqueue rollback

- **WHEN** submission creation or rejudge rolls back
- **THEN** no successful creation or rejudge diagnostic is emitted

#### Scenario: Broker acknowledgement with status failure

- **WHEN** publication is broker-acknowledged but its durable status update fails
- **THEN** records distinguish broker acceptance from the failed status update and retain the existing redelivery behavior

#### Scenario: Verdict application

- **WHEN** a current result commits, a transaction fails, or an old or duplicate result is ignored
- **THEN** only an actual committed transition produces a persisted-verdict success record

### Requirement: OB-08 Safe bounded diagnostics

Telemetry SHALL exclude credentials, personal identity by default, bodies, submitted code, private testcase data, arbitrary execution output, raw broker payloads and uncontrolled errors or panic values. Records and repetitive diagnostics SHALL have enforced size and rate bounds.

#### Scenario: Sensitive sentinel matrix

- **WHEN** sensitive synthetic sentinels appear in requests, dependency errors, panic values, broker payloads and execution output
- **THEN** application and collected records contain only allowlisted safe classifications and contain none of those sentinels

#### Scenario: Oversize and repetitive failures

- **WHEN** a dependency repeats a failure or supplies oversized details
- **THEN** records stay within the documented byte limit and repetitive diagnostics obey the documented rate limit with suppression visibility

#### Scenario: User-code outcomes

- **WHEN** judging returns Wrong Answer, Time Limit Exceeded, Compilation Error or Runtime Error caused by user code
- **THEN** the verdict is observable as a normal judge outcome without automatically counting it as a platform error

### Requirement: OB-09 Basic metrics

Private service metrics SHALL expose bounded-dimension traffic, duration, classified failures, in-flight work and process resources, plus judge throughput, execution duration and verdict distribution. Metrics collection failures SHALL leave application processing operational.

#### Scenario: Service and judge measurements

- **WHEN** known synthetic HTTP, RPC and judging workloads execute
- **THEN** traffic, latency, failures, in-flight work and judge measurements match those operations and counters identify their observation boundary

#### Scenario: Cardinality and process boundaries

- **WHEN** many distinct correlation, user, submission, attempt and raw-path values are exercised
- **THEN** metric labels remain bounded and process measurements remain distinguishable from Pod and VM observations

#### Scenario: Metrics outage

- **WHEN** scraping or metrics storage becomes unavailable
- **THEN** application requests and judging continue and dashboards expose missing observations

### Requirement: OB-10 Backlog and freshness

Operators SHALL see read-only outbox backlog and broker consumer lag observations with source and freshness. Missing, stale or unavailable values SHALL be displayed as unknown.

#### Scenario: Read-only backlog

- **WHEN** pending outbox records and unconsumed broker records are introduced
- **THEN** observations report the relevant counts or age using only the owning service and allowed consumer groups without mutating offsets or application data

#### Scenario: Observation fails

- **WHEN** broker offsets, owning persistence or resource observations are unavailable or stale
- **THEN** the affected values become unknown with last successful observation time instead of measured zero

### Requirement: OB-11 Private centralized visibility

Authorized operators SHALL interactively use both operational dashboards and centralized log exploration through separately authorized HTTPS access. Ordinary tester access SHALL confer no operator access. Visualization and storage services SHALL retain private backend connectivity, with narrow read-only collection permissions and bounded dimensions.

#### Scenario: Cross-node querying

- **WHEN** a synthetic operation produces required App and Judge logs
- **THEN** central queries can filter by environment, service, severity, event, correlation, submission and attempt without partitioning streams by high-cardinality identifiers

#### Scenario: Operator views

- **WHEN** an authorized operator opens System Overview, Judging Overview and centralized log exploration
- **THEN** the operator signs in in a browser, changes time and service filters on both dashboards and uses exploration to locate the synthetic operation across App and Judge

#### Scenario: Access denial

- **WHEN** an external client or collection identity attempts unauthorized access
- **THEN** direct monitoring-port access, anonymous visualization, ordinary tester access to operator views, secret reads, workload mutation and executor management are refused

#### Scenario: Operator session expires

- **WHEN** an operator browser retains a valid visualization session after its separate operating-window grant expires, is revoked, or becomes unverifiable
- **THEN** new dashboard and exploration requests are denied, existing bounded requests close within the approved cutoff margin, and ordinary tester authorization cannot reopen operator access

### Requirement: OB-12 Contained resource and storage use

Telemetry SHALL have explicit CPU, memory, retention and enforced storage bounds on existing App capacity. Telemetry exhaustion SHALL preserve storage reserved for application persistence.

#### Scenario: Retention and filesystem pressure

- **WHEN** telemetry reaches its configured retention or hard storage boundary
- **THEN** telemetry is expired, refused or dropped within its allocation while application storage and persistence remain available

#### Scenario: Placement and resource verification

- **WHEN** the baseline is rendered and exercised under representative staging activity
- **THEN** one instance per component remains on App within reviewed limits, active series and normal-operation CPU/memory/disk and query observations are recorded alongside configured limits, with no observed OOM or restart loop and without claiming sustained capacity

#### Scenario: Telemetry mount is unavailable

- **WHEN** telemetry storage is absent, mismatched, unmounted or bound to the wrong storage location
- **THEN** telemetry writes and activation remain closed without a fallback storage destination, while core application startup remains independent of telemetry storage

#### Scenario: Retained setup is retried

- **WHEN** telemetry setup repeats against existing retained data or resumes after incomplete initialization
- **THEN** verified existing data is reused, ambiguous state requires reconciliation, and retained data is preserved without destructive reinitialization

### Requirement: OB-13 Failure and lifecycle independence

Monitoring SHALL operate under existing immutable release, admission and lifecycle controls. Its unavailability SHALL leave application readiness, schema verification and clean-drain decisions independent of telemetry.

#### Scenario: Collector reconnect

- **WHEN** collection loses connectivity or restarts
- **THEN** collection retries with bounded resources and any observed gaps or duplicates are documented without claiming lossless delivery

#### Scenario: Protected restart and shutdown

- **WHEN** a failed monitoring deployment, authorized retained restart or scheduled shutdown occurs
- **THEN** release identity and configuration remain verified, existing workload gates and shutdown controls apply, and telemetry cannot prevent core application readiness or clean-drain evaluation

#### Scenario: Release format transition

- **WHEN** an expanded monitoring release is published or selected for staging activation
- **THEN** compatible protected publisher and control-plane readers precede publication, compatible host readers precede deployment, and exact image, plugin, configuration and receipt verification plus compatible historical rollback remain enforced

### Requirement: OB-14 Staging acceptance evidence

Baseline acceptance SHALL require actual protected staging evidence for centralized logs, end-to-end correlation, basic metrics, both dashboards, measured resource and disk use, core readiness and retained lifecycle behavior.

#### Scenario: Offline handoff

- **WHEN** offline verification and implementation review finish
- **THEN** the seven offline tasks have evidence and the eighth task stays open for actual staging acceptance, while Gate 2 approval, merge and publication remain separately recorded gates

#### Scenario: Canonical acceptance

- **WHEN** the implementation has merged, its canonical release is published, and separate staging authorizations are granted
- **THEN** the accepted record binds the deployed release to actual centralized logs, end-to-end correlation, metrics, authenticated dashboard and exploration browser use, resource/storage footprint and readiness, preserves independent approval requirements and keeps failed or missing acceptance open
