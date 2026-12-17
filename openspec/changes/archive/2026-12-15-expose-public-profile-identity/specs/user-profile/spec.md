## MODIFIED Requirements

### Requirement: Public profile fields
For a visible public profile,the system SHALL expose its canonical nonzero account UUID as id,the username,full name,recorded rating,join date,and any available avatar URL,bio,country,school,company,GitHub link,website link and LinkedIn link. It SHALL omit other private account fields such as email,role,activation/suspension state,credential information and private storage references. This public identifier SHALL NOT authenticate a caller,grant authorization or expand discovery. Existing rating reads SHALL retain their independent current Auth visibility checks.

#### Scenario: Read public information
- **WHEN** a visible profile with an email and an avatar is requested
- **THEN** its response includes the owning canonical nonzero id and public fields while omitting email and other private account fields

#### Scenario: Account cannot be publicly viewed
- **WHEN** the username is missing or its account is inactive,unverified,suspended or otherwise hidden by existing visibility rules
- **THEN** existing not-found semantics are preserved without returning an id or profile data

#### Scenario: Identity cannot be serialized safely
- **WHEN** an otherwise eligible source has no valid canonical nonzero account identity
- **THEN** the request fails with the existing sanitized internal error and no partial profile

#### Scenario: Identifier is reused after account visibility changes
- **WHEN** a client retains a successful profile id and later reads ratings after the account becomes ineligible
- **THEN** the rating endpoint independently checks current Auth visibility and the earlier profile response grants no ongoing access
