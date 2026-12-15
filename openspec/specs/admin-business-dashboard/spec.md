# admin-business-dashboard Specification

## Purpose
Allow administrators to evaluate usage and conversion with measured populations and explicit data coverage.

## Requirements

### Requirement: Monthly dashboard
The dashboard SHALL require administrator authorization at the gateway and owner, accept a UTC month, and display only aggregate metrics with source scope.

#### Scenario: Retained Auth data
- **WHEN** an administrator selects a current or past UTC month
- **THEN** the dashboard counts accounts created and first qualifying simulated checkouts within the elapsed interval and excludes grants, extensions, revocations and repeated purchases from conversions

#### Scenario: Insufficient authority
- **WHEN** a guest, learner or moderator requests the dashboard data
- **THEN** no aggregate is returned

### Requirement: Metric coverage
Every reported ratio SHALL identify its numerator and denominator and remain unavailable for an empty denominator or missing coverage.

#### Scenario: Empty interval
- **WHEN** a complete source has no activity
- **THEN** the dashboard displays zero counts and no invented rate

#### Scenario: Missing coverage
- **WHEN** a required source is missing or an interval is incomplete
- **THEN** the dashboard exposes the limitation and does not substitute a zero or a different population

### Requirement: Submission observations
The dashboard SHALL read one current row per logical submission including pending receipts, counting current accepted verdicts within the original receipt month and separating unclassified receipts from track totals.

#### Scenario: Replacement verdict
- **WHEN** a rejudge replaces a previous verdict
- **THEN** only the current verdict contributes and the receipt denominator is unchanged

### Requirement: Problem observations
The dashboard SHALL distinguish quiz attempts by immutable track and measure elapsed time between the actual pending transition and first final decision per review cycle in the UTC decision month.

#### Scenario: No reviewed content
- **WHEN** no final decision was recorded
- **THEN** the decision count is zero and mean review duration is unavailable

#### Scenario: Precheck failure
- **WHEN** a failed precheck has no authoritative broken classification
- **THEN** the failure count is distinct from moderator-confirmed broken cycles and no effectiveness ratio is inferred

### Requirement: Verification activity
Auth SHALL record successful email verification with its account activation transaction and count each first verification once.

#### Scenario: Concurrent verification
- **WHEN** two tokens race to activate the same inactive account
- **THEN** only one activation and one verification event commit, without overwriting unrelated account fields

#### Scenario: Publication failure
- **WHEN** durable recording of verification fails on the enabled profile
- **THEN** the activation rolls back and the account remains unverified

### Requirement: Activity projection
Analytics SHALL derive observed daily, weekly and monthly populations from committed domain activity under ADR-0007 using only its own database.

#### Scenario: Rejudge or replay
- **WHEN** a previously observed submission is judged again on a later day
- **THEN** activity remains attributed to the first submission receipt day without inflating practice volume

#### Scenario: Conflicting evidence
- **WHEN** an event identity reappears with incompatible ownership or activity evidence
- **THEN** no counters change and the consumer does not acknowledge the conflicting record

### Requirement: Observed signup cohorts and Premium conversion
Analytics SHALL report distinct monthly active users with their first retained Premium grant in that month. A grant includes a simulated purchase or administrator grant. Renewals and revocations do not count. Signup cohorts SHALL use Auth registration time, the seventh subsequent UTC calendar day for retention and the first 168 hours for Learning node completion. Count only windows closed by observation time. State the limits of retained evidence.

#### Scenario: Incomplete signup window
- **WHEN** an account registered in the selected month and day seven has not ended
- **THEN** exclude it from both the retention numerator and denominator, even if it returned early

#### Scenario: Replay or second grant
- **WHEN** an active account receives another grant after its first observed grant in a prior month
- **THEN** the account does not count as a new conversion this month

### Requirement: Committed public signups
Auth SHALL record a public signup and its registration fact atomically on the enabled profile, using the primary time and account ID alone.

#### Scenario: Registration cannot commit
- **WHEN** token reservation fails or durable registration recording fails
- **THEN** no signup is counted and no verification email is sent
