## ADDED Requirements

### Requirement: NC-05 Independent durable email outcomes

The system SHALL persist independent in-app and email histories. Email retries SHALL require reliable durable transient non-acceptance, remaining eligibility/budgets and a fresh permitted attempt. Relay acceptance and indeterminate acceptance SHALL prohibit automatic resend. Lost acceptance evidence, stale workers and restart SHALL not create a duplicate external attempt. Relay handoff SHALL not imply mailbox receipt.

#### Scenario: Accepted DATA with cleanup failure
- **WHEN** the relay accepts DATA and QUIT fails
- **THEN** the delivery remains relay accepted and no automatic resend occurs

#### Scenario: Lost final reply or abandoned launch
- **WHEN** final DATA acceptance is uncertain or a possibly started attempt has no conclusive persisted outcome
- **THEN** email becomes visibly indeterminate with no automatic resend, while in-app recovery remains independent

#### Scenario: Known transient versus permanent non-acceptance
- **WHEN** durable evidence establishes a transient or permanent non-acceptance
- **THEN** only transient evidence can lead to a bounded fresh attempt after all current checks; permanent evidence closes it

### Requirement: NC-07 Restricted current recipient lookup

The system SHALL resolve the current eligible email recipient from Auth only on the background delivery path using encrypted certificate-verified authenticated service identity and method authorization. Only active, verified, nonsuspended recipients SHALL yield a transient delivery address. Missing/ineligible recipients SHALL be indistinguishable and skipped; temporary unavailability SHALL defer within bounds, independently of in-app effects.

#### Scenario: Eligible current recipient
- **WHEN** an authorized background sender resolves an eligible recipient immediately before a permitted attempt
- **THEN** the current address is used in memory only and is resolved afresh for any safe retry

#### Scenario: Untrusted caller or ineligible account
- **WHEN** an unauthorized service requests a lookup or the recipient is missing/inactive/unverified/suspended
- **THEN** no address is disclosed and no email is started

#### Scenario: Lookup outage
- **WHEN** Auth lookup times out or is unavailable
- **THEN** bounded deferred email work does not suppress in-app delivery or core journeys
