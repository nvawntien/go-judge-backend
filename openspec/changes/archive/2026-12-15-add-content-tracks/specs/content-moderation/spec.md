Approved at Gate 1 Round 3 (cc6b785); implementation evidence is recorded in acceptance.md. Canonical specs remain unchanged until separately authorized archive.

## MODIFIED Requirements

### Requirement: CM-01 Authoring and moderation roles
The backend SHALL require an authenticated User, Moderator or Admin for authoring. Only Moderators and Admins SHALL create and manage Beyond LeetCode coding problems, publish or hide problems. Existing ownership and visibility checks SHALL still apply.

#### Scenario: Base-role user attempts authoring
- **WHEN** an authenticated User requests creation of a valid DSA coding problem draft or edits their own hidden DSA draft
- **THEN** the system accepts the operation

#### Scenario: Contributor attempts a moderation action
- **WHEN** a User attempts to publish or hide a coding problem, including their own
- **THEN** the system denies the operation

#### Scenario: Missing authenticated identity
- **WHEN** an authoring mutation, publication, or hiding is requested without an authenticated identity
- **THEN** the system rejects it before performing the operation

#### Scenario: Actor has an unsupported role
- **WHEN** an actor with an unsupported role requests an authoring mutation, publication, or hiding
- **THEN** the backend rejects the operation

### Requirement: CM-02 Contributions workspace access and states
The website SHALL provide the Contributions workspace to authenticated Users, send unauthenticated visitors to sign-in, and direct Moderators and Admins to the Admin Console. A Published DSA contribution SHALL be read-only in the Contributions workspace.

#### Scenario: Staff opens the Contributor Workspace
- **WHEN** a Moderator or Admin opens the Contributions workspace
- **THEN** the website directs them to administrative problem management

#### Scenario: Guest opens the workspace
- **WHEN** a Guest opens the Contributions workspace
- **THEN** the website directs them to sign-in with a return destination

#### Scenario: Base-role User opens the workspace
- **WHEN** an authenticated User opens the Contributions workspace
- **THEN** the website opens the Contributions workspace and offers draft creation

#### Scenario: Author opens a Published contribution
- **WHEN** a User opens their Published DSA contribution
- **THEN** the website shows a read-only Published state with navigation back to their contributions or to the problem
- **AND** it does not offer the draft editor or testcase mutation controls

### Requirement: CM-05 Ownership and draft mutation
Users SHALL edit or delete only their own hidden undeleted DSA problems. Staff SHALL be able to edit or delete undeleted problems on either supported track subject to immutable classification and existing reservation checks. Former staff retain no management privilege over paid exercises.

#### Scenario: Contributor mutates another author's draft
- **WHEN** a User attempts to edit or delete another author's hidden problem
- **THEN** the system denies the operation

#### Scenario: Contributor edits a Published problem
- **WHEN** a User attempts to edit or delete their own Published DSA problem
- **THEN** the system denies the operation

#### Scenario: Staff edits another author's Published problem
- **WHEN** a Moderator or Admin supplies a valid edit for another author's Published DSA problem
- **THEN** the system accepts the edit without requiring the problem to be hidden first

### Requirement: CM-12 Admin Console row actions
The Admin Console SHALL restrict problem management to Moderators and Admins. It SHALL provide editing and deletion for eligible problems on both tracks, publication for eligible Hidden problems and hiding for eligible Published problems. The backend SHALL enforce authorization independently.

#### Scenario: Lower role opens administrative problem management
- **WHEN** a signed-in User opens administrative problem management
- **THEN** the console denies access to the management page

#### Scenario: Console displays both visibility states
- **WHEN** the console receives a hidden DSA and a Published DSA problem
- **THEN** both rows provide Open and Delete actions, the hidden row provides Publish, and the Published row provides Hide

#### Scenario: Staff controls for a Premium draft
- **WHEN** staff views an eligible hidden Beyond LeetCode problem
- **THEN** staff can manage its details and package and request publication
- **AND** direct mutation and execution requests require independent backend authorization

### Requirement: CM-13 Publication
A Moderator or Admin SHALL be able to publish an eligible undeleted problem on either track when no attached tag is inactive.

#### Scenario: Publish without a testcase package
- **WHEN** a Moderator publishes a DSA problem without inactive tags and without a testcase package
- **THEN** the system marks it Published

#### Scenario: Inactive attached tag
- **WHEN** publication is requested for a problem with an inactive attached tag
- **THEN** the system rejects publication and does not change visibility

#### Scenario: Publish an already Published problem
- **WHEN** an Admin publishes an already Published DSA problem with no inactive attached tags
- **THEN** the operation succeeds and the problem remains Published

#### Scenario: Inactive tags prevent Premium publication
- **WHEN** a Moderator or Admin tries to publish a Beyond LeetCode draft carrying an inactive tag
- **THEN** the validation fails and the draft remains Hidden

### Requirement: CM-14 Hiding and author editing
Moderators and Admins SHALL be able to hide an eligible undeleted problem on either track. Hiding a DSA problem restores ordinary author editing. A paid problem remains staff-managed.

#### Scenario: Hide a Published contribution
- **WHEN** a Moderator hides a Published DSA problem owned by a User
- **THEN** it becomes Hidden and that User can edit it and manage its testcase package again

#### Scenario: Hide an already hidden problem
- **WHEN** an Admin hides a DSA problem that is already hidden
- **THEN** the operation succeeds and the problem remains hidden

#### Scenario: Hiding does not grant premium author access
- **WHEN** staff hides a mistakenly Published Beyond LeetCode problem authored by a current User
- **THEN** the problem becomes hidden and the User still cannot edit it or manage the package

### Requirement: CM-15 Testcase package permissions
A User SHALL be able to read package metadata for their own undeleted DSA problems and mutate packages only on their own hidden DSA problems. Moderators and Admins SHALL be able to manage packages on eligible undeleted problems on either supported track. Users SHALL be denied package management on Beyond LeetCode, even as former staff authors.

#### Scenario: User manages an owned hidden package
- **WHEN** a User requests testcase metadata, a valid upload or replacement, or deletion of an existing package for their own hidden DSA draft
- **THEN** the system permits the operation under the existing package validation rules

#### Scenario: Contributor mutates a Published package
- **WHEN** a User attempts to upload, replace, or delete a testcase package for their Published DSA problem
- **THEN** the system denies the mutation even though the author can read its metadata

#### Scenario: Other author's package
- **WHEN** a User requests testcase metadata or a package mutation for another author's problem
- **THEN** the system denies access

#### Scenario: Staff replaces a Published package
- **WHEN** a Moderator or Admin supplies a valid replacement package for another author's Published DSA problem
- **THEN** the system permits the replacement

#### Scenario: Former staff author cannot access premium package
- **WHEN** a current User requests metadata or a package mutation for their Beyond LeetCode problem
- **THEN** the request is denied without returning package metadata or modifying package state

#### Scenario: Staff manages a Premium package
- **WHEN** a Moderator or Admin supplies a valid package change for an eligible Beyond LeetCode problem
- **THEN** the normal package validation, version and storage controls apply
