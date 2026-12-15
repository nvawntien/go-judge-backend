# contest-rating-website Specification

## Purpose
Show authoritative Contest rating status, current ratings and immutable history.

## Requirements

### Requirement: Authoritative Contest rating state
The results page SHALL distinguish loading, pending, applied (including empty pools) and unavailable rating state independent of finalized standings. It SHALL preserve exact decimal revisions, join by canonical user ID, preserve public standings order and show server-provided old/new ratings with signed delta without calculating ratings.
#### Scenario: Finalized but rating pending
- **WHEN** final standings exist but the owning rating response is pending
- **THEN** rating remains explicitly pending, never inferred applied

### Requirement: Visible current rating and history
The website SHALL show server-authorized current rating and paginated immutable history using verified canonical identity. Missing/hidden service responses SHALL not become a default rating. Account/route retirement SHALL hide old data and reject old replies; signed-in reads SHALL use existing scoped credentials.
#### Scenario: Hidden or unavailable profile
- **WHEN** the owner denies visibility or the service is unavailable
- **THEN** prior rating/history is removed and unavailable/hidden state is shown without invented1500
