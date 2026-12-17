## ADDED Requirements

### Requirement: Bound staging account mail

Auth SHALL isolate its SMTP settings by environment and enforce a shared staging budget for verification, resend and reset. It SHALL retain TLS hostname checks and keep credentials, tokens and recipients out of diagnostics.

#### Scenario: Authorized staging dispatch
- **WHEN** S2 attempts an admitted account mail
- **THEN** the sender name is AstraCode Staging and the subject starts with [STAGING]

#### Scenario: Budget unavailable
- **WHEN** staging admission is exhausted or unavailable
- **THEN** no SMTP attempt starts and public responses preserve account privacy

#### Scenario: Production dispatch
- **WHEN** S1 sends account mail
- **THEN** it uses its own secret and the AstraCode name without a staging prefix
