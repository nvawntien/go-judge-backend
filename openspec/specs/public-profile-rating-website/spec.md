# public-profile-rating-website Specification

## Purpose
Display Contest ratings for verified public identities while isolating account and route changes.

## Requirements

### Requirement: Authoritative public profile rating identity
The website SHALL use only canonical nonzero profile.id from a successful owning Auth profile response for existing Contest rating/current/history reads. Those reads SHALL retain independent current visibility checks; missing or unavailable identity/service SHALL never become a guessed identity, legacy rating or unrated1500 fallback.
#### Scenario: Eligible public profile
- **WHEN** Auth returns an eligible profile with canonical id
- **THEN** the existing ProfileRatings view shows the owning authoritative rating and paginated history for that exact id
#### Scenario: Missing identity or unavailable rating
- **WHEN** a legacy/invalid profile id or unavailable rating service is encountered
- **THEN** the page reports unavailable without invoking a guessed identity or using profile.rating

### Requirement: Profile retirement isolation
The website SHALL hide previous profile/rating data while route/account/credential authority retires and SHALL reject old responses before displaying a renewed profile.
#### Scenario: Profile or account changes during reads
- **WHEN** the profile route or current verified account changes before an older read settles
- **THEN** old identity, rating and statistics cannot populate the new profile view
