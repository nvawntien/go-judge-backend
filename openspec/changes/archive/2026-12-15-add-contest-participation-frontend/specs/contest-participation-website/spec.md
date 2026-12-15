## Purpose
Keep registered participants informed about statement availability, official submissions and recovery boundaries.

## ADDED Requirements
### Requirement: Authoritative Contest workspace
The website SHALL expose selected Contest problems through the owning authenticated statement route only after current registration and authoritative start access, preserving exact identities and safe rendered content.
#### Scenario: Statement access denied
- **WHEN** current registration, selection or statement authority is unavailable or denied
- **THEN** the website hides privileged content and offers honest recovery without a practice endpoint fallback
### Requirement: Official submission lifecycle
The website SHALL submit paired Contest/operation UUIDs with exact numeric Problem IDs, freeze the original payload across uncertain retries and display only server-owned receipt-bound verdicts.
#### Scenario: Uncertain official submission
- **WHEN** an official Submit response is uncertain
- **THEN** an explicit retry retains the same operation and exact payload, even after Contest end, without automatically replaying the mutation
#### Scenario: Exact large identity
- **WHEN** a Problem or Submission ID exceeds JavaScript safe integer range
- **THEN** the client preserves its canonical int64 decimal value in paths and unquoted numeric wire fields
### Requirement: Existing editor and scoped privacy
The website SHALL reuse the existing editor, language preferences and account-scoped drafts, retire stale account/route responses and provide responsive keyboard-accessible loading, error and verdict states.
#### Scenario: Account change
- **WHEN** the verified account or route changes during a request
- **THEN** its old private statement, source response and verdict cannot update the new workspace
