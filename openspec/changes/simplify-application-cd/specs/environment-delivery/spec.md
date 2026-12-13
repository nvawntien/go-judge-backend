## ADDED Requirements

### Requirement: Final-sprint S2 on-demand operation
S2 SHALL permit authorized operators to start and deallocate the existing VMs through Azure Portal at any time, with no fixed hours, minimum off-time, scheduled shutdown requirement, maximum session duration, per-session startup approval or ordinary-operation emergency timer. Continuous operation SHALL be permitted subject to available Azure credits and budget. This requirement SHALL supersede conflicting S2 timing and session admission clauses of ED-02, ED-04, ED-05, ED-06, ED-08 and ED-10; their security, data protection and migration safety clauses SHALL remain applicable.

#### Scenario: Ordinary S2 start
- **WHEN** an authorized operator needs staging at any time
- **THEN** startup and deployment are not blocked by old session windows, off-time, expiry or shutdown schedules
- **AND** retained storage, secrets, RBAC, sandbox limits, budget alerts and cost monitoring remain enforced

#### Scenario: Restart with retained state
- **WHEN** S2 starts after deallocation
- **THEN** K3s and application CD reconcile the latest desired state after verifying retained data and migration safety without a session-specific release recovery ceremony

#### Scenario: Public HTTPS without source maintenance
- **WHEN** a team member connects to S2 public HTTPS
- **THEN** S2 App accepts TCP443 without an IP allowlist, tester-session lease or mandatory client certificate, using the existing hostname and TLS certificate
- **AND** Argo requires authentication and RBAC with anonymous access disabled and secure admin credentials, application authorization remains enforced, and management, backends, Judge and unrelated environments retain their restrictions

### Requirement: Native application GitOps delivery
GitHub Actions SHALL retain essential CI and immutable image publication. Argo CD SHALL automatically deploy staging from develop and require manual production Sync from main, with automatic pruning disabled initially. The existing feature-branch, PR-to-develop, CI, staging, release-tag, main and production sequence SHALL remain. Production SHALL reuse the exact images verified on staging without rebuilding. Git revert and Sync SHALL provide compatible rollback retaining schema versions. These clauses SHALL supersede conflicting custom delivery/session-approval requirements in ED-03, ED-04, ED-06, ED-07 and ED-09.

#### Scenario: Publish and update staging
- **WHEN** a develop revision passes required CI and all its immutable images publish successfully
- **THEN** desired state advances to that version and staging reconciles automatically without CI guest execution or Kubernetes credentials
- **AND** a stale publication cannot overwrite a newer selected version and manifest updates cannot cause recursive image builds

#### Scenario: Promote tested release
- **WHEN** a release verified on staging is tagged and promoted to main through existing protections
- **THEN** production manual Sync selects those exact image identities without rebuilding

#### Scenario: Controller cutover and rollback
- **WHEN** Argo assumes application ownership or an operator reverts a compatible release in Git
- **THEN** obsolete direct deployment does not compete with Argo and the desired release can be synchronized while preserving data

#### Scenario: Dashboard operations
- **WHEN** an authorized team member opens the dashboard
- **THEN** authenticated secure access provides deployment status, health, events and logs through a simple normal operating path

#### Scenario: Activate an accepted private feature upstream
- **WHEN** S2's accepted Notification backend is actually Ready with its owning schema, verified TLS and scoped Redis access
- **THEN** the existing publication and Argo path may select the accepted Inbox/ticket/SSE gateway profile for S2 with dedicated read-only CA/client credentials, exact approved templates and bounded private connectivity
- **AND** default/S3 profiles and unavailable consumers remain disabled, native Sync starts the backend before its gateway, and frontend opt-in follows actual gateway readiness

### Requirement: Defer dedicated Azure testing
S3 dedicated Azure Testing SHALL remain deferred until all features are complete, production is successfully deployed and benchmark/evaluation begins. Existing S3 definitions and evidence SHALL be preserved, and ordinary software testing SHALL continue. S3 acceptance SHALL not block staging or production delivery.

#### Scenario: Final sprint deployment
- **WHEN** the team implements or deploys features before production completion
- **THEN** S3 is neither started nor provisioned and no S3 load, stress or benchmark campaign runs
- **AND** existing unit and integration tests continue normally

### Requirement: Native S2 monitoring operation
S2 monitoring SHALL reuse its existing images, resource/retention limits, static retained PVCs and verified telemetry filesystem. Native init SHALL verify the bound filesystem identity before monitoring starts; missing or different storage SHALL fail closed. The Grafana HTTPS subpath SHALL require native authenticated login and role controls, with anonymous access/signup disabled, private data sources and session revocation. Historical source-IP/session-grant prerequisites SHALL not gate ordinary S2 monitoring. Existing offline M0-14 evidence SHALL remain accepted; runtime acceptance SHALL require real observations.

#### Scenario: Activate and observe retained monitoring
- **WHEN** the reviewed native monitoring snapshot is published and its private storage/login bindings are prepared
- **THEN** Argo reconciles the four original components with exact approved Pod/init specifications and verified retained storage
- **AND** Task6.2 remains open until real central App/Judge logs, a submission/attempt chain, HTTP/RPC metrics, both dashboards/Explore in an authenticated browser, access revocation and at least15measured minutes are verified

### Requirement: Owning migration and optional-feature failure isolation
Native GitOps SHALL inspect selected owning schema history and compatibility under existing locks before quiescence, SHALL stop only workloads dependent on an actual owning schema upgrade, and SHALL retain fences and failure evidence on uncertainty. Unchanged schemas SHALL avoid unnecessary quiescence. Website and core gateway SHALL NOT be quiesced for Notification-only migration. Core and optional Notification readiness SHALL reconcile independently through existing Argo CD conventions, with immutable verified artifacts, finite operation budgets and no competing permanent controllers. Optional-service failure SHALL fail its own routes closed without holding unrelated core availability. Managed grant reconciliation SHALL retain private effect/position guards, approved function execution and accepted least privilege across retries and restart.

#### Scenario: Notification migration or startup fails
- **WHEN** Notification migration, startup or managed grant validation fails
- **THEN** core Website/gateway continue reconciling and serving unrelated routes while Notification remains unavailable without a bypass

#### Scenario: Unchanged core schemas
- **WHEN** a verified publication changes only optional Notification and core owning schema versions are unchanged
- **THEN** core database locks/compatibility are checked without globally scaling down Website/gateway or core business workloads

#### Scenario: Obsolete operation blocks corrected desired state
- **WHEN** a previous sync cannot converge and a corrected verified source is available
- **THEN** supported bounded Argo operation termination/recovery can select the schema-compatible correction and restore automatic self-heal without database downgrade or permanent manual drift
