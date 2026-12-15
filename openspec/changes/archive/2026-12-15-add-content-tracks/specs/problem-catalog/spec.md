Approved at Gate 1 Round 3 (cc6b785); implementation evidence is recorded in acceptance.md. Canonical specs remain unchanged until separately authorized archive.

## ADDED Requirements

### Requirement: Required problem track

Every coding problem SHALL have exactly one track, either `dsa` or `beyond-leetcode`. Existing problems SHALL become DSA while preserving identity, author, visibility, content, tags, limits and private Testcase packages. Allowed problem representations and internal metadata SHALL identify track. Missing or unsupported stored tracks SHALL never be interpreted as DSA.

#### Scenario: Existing catalog is preserved
- **WHEN** the track distinction is introduced for an existing Published or Hidden problem, including a soft-deleted record
- **THEN** its track becomes `dsa` with existing identity, content and visibility preserved

#### Scenario: Supported and unsupported input
- **WHEN** a caller supplies `dsa` or `beyond-leetcode`, or supplies empty text, null, whitespace, `DSA`, `system-design` or another unknown track
- **THEN** only the two exact supported values pass track validation and no invalid value is defaulted or broadened

#### Scenario: Missing or unsupported stored classification
- **WHEN** a problem has a missing or unsupported stored track
- **THEN** it cannot authorize access by treating the problem as DSA

### Requirement: Track-aware authoring and selection

Creation SHALL default to DSA when track is omitted. The stored track SHALL be immutable. The service SHALL validate supplied track syntax independently of target state, authorize the stored classification, ownership and visibility before comparing tracks, preserve omitted or repeated classifications and reject conflicting values atomically. Only staff SHALL manage Beyond LeetCode problems and packages. Premium membership grants practice access only. Catalogs SHALL accept one exact optional track restriction, reject repeated or multi-valued restrictions and retain the catalog’s default visibility when omitted.

#### Scenario: Legacy authoring remains DSA
- **WHEN** an authenticated User creates an otherwise valid problem without a track
- **THEN** it becomes a Hidden DSA problem owned by that caller

#### Scenario: Staff prepares a premium draft
- **WHEN** a Moderator or Admin attempts to create a Beyond LeetCode draft or publish a synthetic one
- **THEN** valid creation produces a Hidden draft and authorized publication checks the attached tags

#### Scenario: User cannot manage premium drafts
- **WHEN** a User tries to manage a Beyond LeetCode problem or Testcase package, including one they authored as staff
- **THEN** the operation is denied without disclosing content or modifying state

#### Scenario: Track update preserves classification
- **WHEN** an otherwise authorized DSA editor omits track, repeats its value, or supplies a different supported track during an update
- **THEN** only after existing authorization, ownership and visibility checks, omission or repetition preserves track and permits other valid edits, while a different supported value reports conflict and rejects the complete update

#### Scenario: Unauthorized updates never disclose track equality
- **WHEN** a User updates a Beyond LeetCode problem with omitted track, the same supported track or a different supported track
- **THEN** every valid request is forbidden without a track-conflict outcome or any mutation

#### Scenario: DSA ownership denial precedes track conflict
- **WHEN** a User attempts to update another author's DSA problem or their own Published DSA problem with omitted, identical or conflicting supported track
- **THEN** existing authorization and visibility checks forbid each request without a track-conflict outcome or any mutation

#### Scenario: Invalid update track is independent of target state
- **WHEN** an authenticated supported-role caller supplies null, malformed, unknown or reserved-but-unsupported track in an update targeting DSA or Beyond LeetCode
- **THEN** input is rejected as invalid without comparing against stored track

#### Scenario: Omitted track filter respects visibility
- **WHEN** a Guest, User, Moderator or Admin omits track from an otherwise authorized catalog request
- **THEN** results and totals include only that catalog's eligible tracks and visibility states

#### Scenario: Supported premium filter is not authorization
- **WHEN** a Guest or free User filters the public catalog by `beyond-leetcode`
- **THEN** only published teaser rows count towards the total and tag predicates reveal no matches

#### Scenario: Repeated track restrictions are rejected
- **WHEN** a caller supplies multiple track restrictions, even identical ones, or a comma-separated list
- **THEN** the request is rejected rather than silently selecting a value

## MODIFIED Requirements

### Requirement: Public problem visibility

Public discovery SHALL return Published DSA problems by default. An explicit Beyond LeetCode filter SHALL allow only published teaser identity, title, slug, track and difficulty. Public detail SHALL exclude Beyond LeetCode. Hidden and deleted problems SHALL remain excluded even for staff and authors.

#### Scenario: Guest reads a Published problem
- **WHEN** a Guest requests the public catalog or the statement of an existing Published DSA problem
- **THEN** the problem is available without signing in or presenting Premium entitlement

#### Scenario: Hidden or deleted problem is requested publicly
- **WHEN** any caller requests a Hidden, deleted, or nonexistent problem through public discovery
- **THEN** it is absent from listing results and an individual read reports problem not found

#### Scenario: Beyond LeetCode cannot escape through public discovery
- **WHEN** a caller lists or reads a published Beyond LeetCode problem publicly
- **THEN** discovery requires the explicit track filter and individual reads report problem not found

### Requirement: Combined catalog filters

The catalog SHALL apply all supplied track, difficulty, search, and tag restrictions together within the caller's eligible problem set. Its matching total SHALL use those same restrictions.

#### Scenario: All restrictions must match
- **WHEN** a caller requests track `dsa`, `hard` difficulty, searches for `path`, and filters by an active `graph` tag
- **THEN** each result satisfies all four restrictions and the total counts only that intersection

#### Scenario: Track and visibility precede pagination
- **WHEN** 25 DSA problems and 30 Beyond LeetCode drafts match the same difficulty, literal search and tag and a Guest requests page 2 of size 20 with track `dsa`
- **THEN** exactly the final 5 DSA problems are returned with total 25, without holes or premium information

### Requirement: Public problem identity and metadata

Each public DSA item and detail SHALL include numeric identity, slug, title, track, difficulty, creation time and the public statement. Premium summaries SHALL omit statement content, author data and testcase material.

#### Scenario: Listing includes problem content
- **WHEN** an existing Published problem appears in a catalog page and is then read individually
- **THEN** both results include its identity and metadata together with its statement, tags, and configured limits

### Requirement: Own-catalog visibility

Own-catalog reads SHALL require an authenticated User, Moderator, or Admin and restrict results to that caller's authored, nondeleted problems, including Published and Hidden DSA problems. Beyond LeetCode problems SHALL be eligible only for Moderator or Admin callers even if a User authored one while previously staff. Returned items SHALL include author identity and indicate Hidden state when true. Own-catalog tag filtering SHALL also accept inactive nondeleted tags.

#### Scenario: Contributor reads their own catalog
- **WHEN** a User, Moderator, or Admin requests their own catalog
- **THEN** it contains only their own nondeleted problems, whether Published or Hidden, restricted to eligible tracks for their current role, with no other author's problems

#### Scenario: Own catalog filters by an inactive tag
- **WHEN** an eligible caller filters their catalog by an attached inactive nondeleted tag
- **THEN** their matching problems remain eligible

#### Scenario: Guest requests an own catalog
- **WHEN** a caller requests an own-catalog read without an authenticated identity
- **THEN** access is denied

#### Scenario: Base User requests an own catalog
- **WHEN** an authenticated User who has authored no problems requests their catalog
- **THEN** the system returns an empty catalog

#### Scenario: Former staff author loses access
- **WHEN** a current User authored a Beyond LeetCode draft while previously staff and requests their own catalog
- **THEN** that draft is absent from results and totals

### Requirement: Staff-catalog visibility

The staff catalog SHALL require an authenticated Moderator or Admin and include nondeleted problems across authors, including Published and Hidden problems in both supported tracks. Each item SHALL report track; unsupported stored tracks SHALL never be returned as eligible items. Returned items SHALL include author identity and indicate Hidden state when true. Staff tag filtering SHALL accept inactive nondeleted tags.

#### Scenario: Staff reads across authors and visibility states
- **WHEN** a Moderator or Admin requests the staff catalog, optionally filtering by an inactive tag
- **THEN** matching Published and Hidden nondeleted problems from any author are eligible

#### Scenario: Lower role requests staff listing
- **WHEN** a User requests the staff catalog
- **THEN** access is forbidden

### Requirement: Privileged individual problem visibility

Privileged individual reads SHALL require an authenticated User, Moderator, or Admin. Users SHALL be restricted to their own problems; Moderator and Admin SHALL be allowed to read across authors. Both Published and Hidden nondeleted DSA problems SHALL be eligible. Beyond LeetCode problems SHALL require Moderator or Admin role even for an author; a User SHALL receive problem not found. Unsupported stored tracks SHALL report problem not found. Allowed reads SHALL return track, author, visibility, creation, and update information.

#### Scenario: Owner or staff reads a Hidden problem
- **WHEN** a User reads their own Hidden DSA problem, or a Moderator or Admin reads any author's Hidden problem
- **THEN** the read succeeds and includes the problem's author and visibility information

#### Scenario: User reads their own Published problem
- **WHEN** a User requests their own Published DSA problem through privileged individual reads
- **THEN** the read succeeds and includes the problem's author and visibility information

#### Scenario: Contributor reads another author's problem
- **WHEN** a User requests another author's DSA problem through privileged individual reads
- **THEN** access is forbidden even if the problem is Published

#### Scenario: Deleted problem is read by staff
- **WHEN** an Admin requests a deleted or nonexistent problem
- **THEN** the read reports problem not found

#### Scenario: Premium draft author loses staff role
- **WHEN** a current User requests their own Beyond LeetCode problem through privileged reads
- **THEN** the result is problem not found even if the synthetic fixture identifies the caller as its former staff author


#### Scenario: Premium owner and non-owner visibility is uniform
- **WHEN** a User with verified User credentials requests privileged detail for a Beyond LeetCode fixture as owner or non-owner, in Hidden or mistakenly Published state
- **THEN** each combination reports problem not found without identity, title or content

### Requirement: Internal problem metadata visibility

Internal metadata SHALL require positive problem identity and authenticated actor identity with a supported User, Moderator or Admin role. Published DSA access SHALL retain its existing behavior. Hidden access SHALL additionally require the author or staff. Beyond LeetCode SHALL require a valid explicit entitlement field and full TrackAccess on every lookup including cache hits. Unsupported tracks SHALL never grant admission. Allowed metadata SHALL identify track. Disallowed problems SHALL be reported as not found.

#### Scenario: Hidden metadata respects actor visibility
- **WHEN** a Hidden DSA problem's metadata is requested by its User author, a Moderator, or an Admin
- **THEN** its identity, title, slug, track, and configured limits are returned without statement or Testcase package content

#### Scenario: Base User cannot access Hidden metadata
- **WHEN** a User requests metadata for another author's Hidden problem
- **THEN** the result is problem not found

#### Scenario: Internal caller omits or supplies invalid identity information
- **WHEN** the problem identity is not positive, actor identity or role is missing, or the role is unsupported
- **THEN** the request is rejected as invalid input, unauthenticated, or forbidden respectively

#### Scenario: Internal caller has the retired role
- **WHEN** a caller with the retired Contributor role requests metadata for a problem they own
- **THEN** access is forbidden

#### Scenario: Warm metadata never grants premium access to another role
- **WHEN** a free User requests admission metadata after authorized staff or a Premium learner has read the exercise
- **THEN** the User receives problem not found and no cached data grants access


#### Scenario: Denied Premium Run
- **WHEN** a caller lacking visibility or entitlement requests Run for a Beyond LeetCode exercise
- **THEN** the request is denied as problem not found and no Judge execution is invoked

#### Scenario: Denied Premium Submit
- **WHEN** a caller lacking visibility or entitlement submits to a Beyond LeetCode exercise
- **THEN** the request is denied as problem not found and no Submission, Attempt, Outbox entry or stream event is created

#### Scenario: Verified role claims and invalidated credentials
- **WHEN** former staff presents valid User credentials, eligible old staff credentials, or credentials invalidated by an existing session mechanism
- **THEN** the verified role governs inspection, invalidated credentials are rejected and practice still requires visibility and current TrackAccess

### Requirement: Catalog ordering and totals

Catalog results SHALL be ordered by creation time from newest to oldest, breaking equal creation times by descending problem identity, and include the requested page, page size, and total number matching the same visibility and filters before pagination. A page with no matching items SHALL contain an empty collection.

#### Scenario: Results span pages
- **WHEN** 25 problems match a catalog request with default pagination
- **THEN** the first page contains the newest 20 matching problems and reports a total of 25

#### Scenario: Page exceeds the matching results
- **WHEN** a caller requests a page beyond all matching problems
- **THEN** the item collection is empty and the matching total is still reported

#### Scenario: Equal creation times span pages
- **WHEN** matching eligible problems have identical creation times and span consecutive pages
- **THEN** descending problem identity breaks the tie without duplicates or gaps in an unchanged catalog
