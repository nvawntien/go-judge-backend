## ADDED Requirements

### Requirement: Current entitlement in credentials

The system SHALL include the account's current premium expiry in issued access and refresh credentials when present. Refresh SHALL obtain the entitlement from the authoritative account already loaded during refresh, rather than trusting the presented token's entitlement. Successful mock checkout SHALL return renewed credentials. Missing or invalid entitlement claims SHALL provide no premium access. Administrative grant and revoke SHALL take effect at the next refresh, bounded by the access-token lifetime; existing suspension and logout-all invalidation SHALL remain effective.

#### Scenario: Refresh after entitlement changes
- **WHEN** an account refreshes after an Admin grants or revokes premium
- **THEN** the new credentials reflect the current stored entitlement rather than the prior credential

#### Scenario: Checkout returns usable credentials
- **WHEN** an authenticated User successfully completes mock checkout
- **THEN** the response contains new credentials carrying the persisted premium expiry

#### Scenario: Invalid claim cannot unlock content
- **WHEN** entitlement propagation is absent, malformed or untrusted
- **THEN** it does not authorize premium access

### Requirement: Credential renewal preserves session revocation

Checkout and refresh SHALL retain the originating authenticated session's issuance epoch and SHALL recheck the existing revocation cutoff after signing renewed credentials. A completed logout-all or suspension racing renewal SHALL prevent credentials from being returned; an invalidation after the final check SHALL still invalidate the renewed credentials through their original epoch. A revocation-store outage SHALL fail closed. New login SHALL retain its existing fresh-session behavior.

#### Scenario: Logout-all races a blocked checkout or refresh
- **WHEN** logout-all invalidates the originating session while checkout or refresh is in progress
- **THEN** no usable renewed session escapes that invalidation, even if signing happens later

#### Scenario: Revocation store fails during renewal
- **WHEN** the final renewal revocation check cannot complete
- **THEN** credentials are not returned and retrying checkout with the same operation identity cannot grant another duration
