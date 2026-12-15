# problem-catalog Specification

## Purpose

Describe the current coding problem catalog: discovery, public statements and limits, read visibility, and the tag taxonomy available to learners and staff.

## Requirements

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

### Requirement: Public lookup by slug

The catalog SHALL identify a public problem by its slug after trimming surrounding whitespace, preserving letter case for exact matching. A whitespace-only slug SHALL be invalid.

#### Scenario: Surrounding whitespace is removed
- **WHEN** the supplied slug is a stored Published problem's slug with surrounding whitespace
- **THEN** the catalog returns that problem

#### Scenario: Slug does not exactly match
- **WHEN** the supplied nonblank slug has no exact match, including a differently cased spelling
- **THEN** the catalog reports problem not found

#### Scenario: Slug contains only whitespace
- **WHEN** an individual public read supplies a whitespace-only slug
- **THEN** the catalog rejects the slug as invalid

### Requirement: Catalog pagination inputs

Public, own, and staff catalog requests SHALL default to page 1 and 20 items per page when those values are omitted or empty. Supplied nonempty page and page-size values SHALL be integers, with page at least 1 and page size from 1 through 100; other supplied values SHALL be rejected.

#### Scenario: Default and bounded pages
- **WHEN** a caller omits pagination or requests page 2 with a page size of 100
- **THEN** the catalog uses page 1 with size 20 for the omitted case, or skips the first 100 matching problems and returns at most the next 100 for the supplied case

#### Scenario: Invalid pagination
- **WHEN** a caller supplies zero, a negative value, a noninteger, or a page size above 100
- **THEN** the catalog rejects the pagination input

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

### Requirement: Difficulty filtering

Catalog requests SHALL accept an omitted or empty difficulty filter, or exactly one of `easy`, `medium`, and `hard`. A supplied nonempty value outside those exact spellings SHALL be rejected. An accepted difficulty filter SHALL match problems of that difficulty only.

#### Scenario: Filter by difficulty
- **WHEN** a caller requests difficulty `medium`
- **THEN** only visible problems whose stored difficulty is `medium` match

#### Scenario: Public spelling is validated before normalization
- **WHEN** a caller supplies `Easy`, ` easy `, or an unknown difficulty
- **THEN** the catalog rejects that request

### Requirement: Literal title and slug search

Catalog search SHALL trim surrounding whitespace and match a case-insensitive substring of a problem's title or slug. Percent signs, underscores, and backslashes SHALL be treated as literal search characters. Empty search after trimming SHALL impose no search restriction.

#### Scenario: Case-insensitive substring
- **WHEN** a caller searches for ` SUM `
- **THEN** visible problems with `sum` in their title or slug match regardless of letter case

#### Scenario: Search does not interpret wildcards or statement text
- **WHEN** a caller searches for a percent sign, underscore, or backslash, or text occurring only in a statement
- **THEN** only literal title or slug matches qualify and a statement-only occurrence does not qualify

### Requirement: Single-tag filtering

The public catalog SHALL filter by one tag slug after trimming whitespace and lowercasing it. A match SHALL require an attached, active, nondeleted tag with that exact slug. An unknown or inactive slug SHALL yield no matches; a blank slug SHALL impose no tag restriction.

#### Scenario: Normalized tag slug matches
- **WHEN** a caller filters by ` GRAPH ` and an eligible problem is attached to the active tag with slug `graph`
- **THEN** that problem matches the tag restriction

#### Scenario: Tag is unavailable or multiple slugs are supplied as one value
- **WHEN** a caller supplies an unknown, inactive, deleted, or comma-separated tag slug with no exact active match
- **THEN** no problems match that tag restriction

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

### Requirement: Statement structure and public examples

Public problem reads SHALL return stored description, input-format prose, output-format prose, public examples, constraints, and hints without splitting or redacting the statement during the read. Examples SHALL retain their order and provide input, expected output, and any explanation; constraints and hints SHALL retain their stored order.

#### Scenario: Structured statement is returned unchanged
- **WHEN** a Published problem has separate prose sections, multiple public examples, constraints, and hints
- **THEN** listing and individual reads return those sections and sequences as stored, including the hints

#### Scenario: Legacy public example output is read
- **WHEN** a stored public example has an empty current expected output and a legacy output value
- **THEN** that legacy value is presented as its expected output

### Requirement: Configured resource limits

Public problem reads SHALL return the problem's configured numeric time and memory limits unchanged. Reading a problem SHALL neither replace its limits with defaults nor convert their numeric values.

#### Scenario: Stored limits are preserved
- **WHEN** a Published problem stores a time limit of 2.5 and a memory limit of 128
- **THEN** its listing and individual read report 2.5 and 128 respectively

### Requirement: Public and private problem data separation

Public catalog and statement results SHALL omit author identity, Hidden-state information, private Testcase package data, and package access information. Public examples SHALL remain visible as part of the statement.

#### Scenario: Public read does not expose private package data
- **WHEN** a Guest reads a Published problem that has an author, public examples, and a private Testcase package
- **THEN** the public examples are returned while author identity, Hidden-state information, private inputs and expected outputs, and package locations or download access are absent

### Requirement: Attached tag representation

Problem reads SHALL return attached nondeleted tags ordered by name, with each tag's identity, name, slug, and description when present. Attached tags SHALL remain represented even when inactive; the public problem representation SHALL not reveal their activation state.

#### Scenario: An attached inactive tag remains visible
- **WHEN** a Published problem has stored associations to active and inactive nondeleted tags
- **THEN** both kinds appear in its returned tag collection in name order, without activation-state information

### Requirement: Public active-tag directory

The catalog SHALL allow Guests to read the complete active, nondeleted tag directory, ordered by name and without pagination. Each entry SHALL contain identity, name, slug, and description when present; activation and audit information SHALL be omitted.

#### Scenario: Active directory includes unused tags
- **WHEN** the taxonomy contains active and inactive tags, including an active tag attached to no problems
- **THEN** the public directory includes all active nondeleted tags, including the unused tag, and excludes inactive or deleted tags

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

### Requirement: Taxonomy administration access

Tag creation, updates, deactivation, and the complete staff tag directory SHALL require an authenticated Moderator or Admin. The staff directory SHALL include active and inactive nondeleted tags in name order, with activation state and creation and update information.

#### Scenario: Staff reviews the complete taxonomy
- **WHEN** a Moderator or Admin reads the staff tag directory
- **THEN** active and inactive nondeleted tags are returned together with their activation and audit information

#### Scenario: Lower role attempts taxonomy administration
- **WHEN** a User attempts to read the staff directory or change the taxonomy
- **THEN** access is forbidden

### Requirement: Default tag creation and slug uniqueness

Creating a tag without an explicit activation choice SHALL create an active tag. Its normalized slug SHALL be unique among existing tag slugs; a collision SHALL be reported as a conflict rather than automatically renaming or replacing the existing tag.

#### Scenario: New tag defaults to active
- **WHEN** staff creates a valid tag with an unused normalized slug and no activation choice
- **THEN** the tag is active and its assigned identity and normalized values are returned

#### Scenario: Normalized slug already exists
- **WHEN** staff creates a tag whose normalized slug is already in use
- **THEN** creation reports a conflict and does not replace the existing tag

### Requirement: Selective tag updates

Tag updates SHALL change only supplied name, slug, description, or activation choices and return the reread tag. Renaming alone SHALL preserve the slug. Staff SHALL be allowed to reactivate an inactive tag; changing a slug to one already in use SHALL report conflict. Updating a nonexistent tag SHALL report tag not found.

#### Scenario: Rename and clear description
- **WHEN** staff supplies a new name and an empty description for an existing tag, omitting slug and activation choices
- **THEN** the name changes, the description is cleared, and the slug and activation state are preserved

#### Scenario: Reactivate an inactive tag
- **WHEN** staff sets an inactive existing tag to active
- **THEN** the tag becomes active and can appear in the public tag directory

#### Scenario: Update an unavailable or conflicting tag
- **WHEN** staff updates a nonexistent tag or requests a slug already used by another tag
- **THEN** the result is tag not found or a conflict respectively

### Requirement: Tag text validation and normalization

Tag changes SHALL reject supplied names or nonempty slugs longer than 64 characters, descriptions longer than 255 characters, and names blank after trimming. Names and descriptions SHALL be trimmed. Slugs SHALL be lowercased, replace runs outside ASCII letters and digits with a hyphen, and trim edge hyphens, falling back to `tag` if empty. Creation SHALL derive an omitted slug from the name.

#### Scenario: Slug derives from a trimmed name
- **WHEN** staff creates a tag named ` Graph Theory ` without a slug
- **THEN** its name is `Graph Theory` and its slug is `graph-theory`

#### Scenario: Slug normalization has no usable characters
- **WHEN** a supplied slug consists only of punctuation
- **THEN** its normalized slug is `tag`, subject to the usual uniqueness check

#### Scenario: Raw text exceeds bounds or name is blank
- **WHEN** staff supplies a 65-character name or slug, a 256-character description, or a whitespace-only name
- **THEN** the change is rejected

### Requirement: Protected tag deactivation

Removing a tag SHALL deactivate it rather than remove its identity or problem associations. Deactivating an active tag, whether by removal or update, SHALL be rejected if it is attached to any Published nondeleted problem. Repeating removal for an inactive tag SHALL succeed; removing a nonexistent tag SHALL report tag not found.

#### Scenario: Published problem protects an active tag
- **WHEN** staff attempts to deactivate an active tag used by a Published nondeleted problem
- **THEN** the operation reports a conflict and leaves the tag active

#### Scenario: Deactivation retains Hidden-problem associations
- **WHEN** staff removes an active tag attached only to Hidden or deleted problems
- **THEN** the tag becomes inactive and its identity and associations are retained

#### Scenario: Removal is repeated or tag does not exist
- **WHEN** staff removes an already inactive tag or a nonexistent tag
- **THEN** the inactive-tag operation succeeds and the nonexistent-tag operation reports tag not found

### Requirement: Curated taxonomy seeding preserves existing tags

When explicitly run, curated taxonomy seeding SHALL create missing definitions as active tags and preserve existing tags matched by slug, including existing names, descriptions, and activation choices. It SHALL report created, existing, and failed counts; individual failures SHALL not prevent later definitions from being attempted or roll back earlier successes.

#### Scenario: Existing definition has different text or activation
- **WHEN** seeding encounters an existing slug with a different name, description, or activation state
- **THEN** that existing tag is preserved and counted as already existing

#### Scenario: Seeding is repeated
- **WHEN** seeding is run again with definitions whose slugs all exist
- **THEN** no duplicate tags are created and those definitions are counted as already existing

#### Scenario: One definition fails
- **WHEN** a definition cannot be inspected or created during seeding
- **THEN** it is counted as failed, later definitions are attempted, earlier successful creations remain, and the operation reports failure overall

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

### Requirement: Staff-owned component templates

Only moderators and admins SHALL create a C++ queue template with a starter and include policy. Problem SHALL retain the selected mode and expose the starter only through authorized reads. A missing mode SHALL mean standard.

#### Scenario: Unauthorized direct creation

- **WHEN** an ordinary contributor supplies a template in a create request
- **THEN** Problem rejects it without creating or publishing a template

#### Scenario: Authorized learner

- **WHEN** an entitled learner opens a visible queue template
- **THEN** the editor offers the starter, allowed language and include rule without the driver

#### Scenario: Protected exercise

- **WHEN** a learner lacks access to a paid exercise
- **THEN** the learner receives no starter or protected statement

#### Scenario: Full-program workflows

- **WHEN** a component is selected for a Contest reservation or whole-program interview reference review
- **THEN** Problem rejects it before changing ownership or dispatching a reference job
