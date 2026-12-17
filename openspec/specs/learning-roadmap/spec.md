# learning-roadmap Specification

## Purpose
Guide learners through flat prerequisite roadmaps with reading and mixed practice completion, safe track access, and deterministic personal recommendations.

## Requirements

### Requirement: Flat validated roadmap graph
Roadmap and node identifiers SHALL match `^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`: case-sensitive ASCII, 1–64 characters, beginning with an alphanumeric character. Invalid identifiers SHALL be rejected before any authoring write. A roadmap SHALL contain uniquely identified nodes in stable author-defined order, with zero or more prerequisites on the same roadmap and no subroadmaps. Missing, self, duplicate or cyclic dependencies SHALL be rejected. Each node SHALL have Reading, Practice and Resources sections; practice SHALL reference problem or quiz items on coding tracks and approved designs or Premium quizzes on the System Design track and resources SHALL be external HTTP(S) links only. Duplicate practice references within a node SHALL be rejected; reuse across nodes SHALL be allowed.

#### Scenario: Invalid definition
- **WHEN** a definition contains duplicate nodes, a missing/self/cyclic prerequisite, an unsupported item kind or a non-external resource
- **THEN** authoring fails without persisting any change

#### Scenario: Mixed reusable practice
- **WHEN** two nodes reference the same problem and one also references a quiz with the same identifier
- **THEN** the definition is accepted and the problem and quiz remain distinct practice items

#### Scenario: Design practice
- **WHEN** a learner finishes the reading and receives a human grade for its only design task
- **THEN** the skill completes without a code submission

### Requirement: Independent staff authoring and publication
Only authenticated Moderator or Admin callers SHALL author roadmaps. A Moderator SHALL update only roadmaps they own; an Admin SHALL update any roadmap. Creation SHALL take ownership from the authenticated caller and updates SHALL retain ownership. Learner read paths SHALL require publication for every role, independently of track entitlement or ownership. Unsupported roles and tracks SHALL fail closed.

#### Scenario: Authoring permissions
- **WHEN** a User authors or a Moderator updates another author's roadmap
- **THEN** the mutation is denied, while the owning Moderator and an Admin can update it

#### Scenario: Unpublished learner read
- **WHEN** an owner or Admin reads an unpublished roadmap through a learner path
- **THEN** no roadmap content is returned

### Requirement: Safe track and prerequisite projections
Every roadmap, node, catalog and Continue Learning read SHALL evaluate track access using a trusted clock sampled inside the owning transaction after acquiring its consistency lock. Reading-progress authorization SHALL use the same boundary. A timestamp captured before waiting for that lock SHALL NOT authorize content or progress after entitlement expires. Premium structure SHALL remain visible as a teaser without Full access. Reading bodies, practice references and resource details SHALL appear only with Full access and all prerequisites complete. Staff track entitlement SHALL NOT bypass publication. Unsupported roles or tracks SHALL disclose nothing. Premium access SHALL expire at the exact expiry instant.

#### Scenario: Teaser and expiry
- **WHEN** a guest or non-premium User reads premium content, including at or after expiry
- **THEN** only safe roadmap/node identifiers, titles, edges and progress summaries are returned without reading, practice identifiers or resource details

#### Scenario: Ineligible node
- **WHEN** a Full caller reads a node with an incomplete prerequisite
- **THEN** its private sections are absent and reading completion is denied

### Requirement: Completion from reading and trusted practice facts
Node completion SHALL require reading done AND all referenced practice items solved. A node with no practice SHALL require reading done. Only an authenticated learner with Full access and all prerequisites complete SHALL mark reading done. Practice solved facts SHALL come only from trusted owner inputs, never a learner complete toggle. Duplicate solved facts SHALL be idempotent, kind-sensitive and reusable across every referencing node. Progress SHALL be isolated by authenticated user.

#### Scenario: Mixed completion and isolation
- **WHEN** a learner marks reading and solves only the problem of a problem/quiz pair
- **THEN** the node remains incomplete until a trusted quiz solved fact arrives, and another learner's progress remains unchanged

#### Scenario: Reading-only node and repeated facts
- **WHEN** reading on a no-practice node is done or the same solved fact is applied repeatedly
- **THEN** the reading-only node completes and repeated facts do not inflate practice counts

### Requirement: Follow and deterministic Continue Learning
Authenticated learners SHALL follow or unfollow visible roadmaps idempotently, with Continue Learning restricted to their own followed roadmaps. Recommendation SHALL select the first incomplete node in stable definition order whose ALL prerequisites are complete; complete roadmaps SHALL have no next node. Continue Learning SHALL re-evaluate access/publication and omit unpublished roadmaps without leaking private sections. Followed roadmap ordering SHALL be deterministic.

#### Scenario: Multiple prerequisites and finish
- **WHEN** a node has two prerequisites and only one is complete
- **THEN** it is not recommended; after both complete it becomes eligible, and after every node completes there is no next node

#### Scenario: Personal followed roadmaps
- **WHEN** learners follow different roadmaps and entitlement expires or publication is withdrawn
- **THEN** each sees only their own follows with current safe access projection, and unpublished roadmaps are absent

### Requirement: Bounded catalog and explicit authoring reads
The Learning catalog SHALL page published roadmaps in stable identifier order with at most 50 entries, optional supported-track filtering and an opaque-to-client continuation identifier. Catalog entries SHALL contain only safe structure and personal progress, never reading bodies, practice identities or resource details. Staff definition reads SHALL require Moderator ownership or Admin authority independently of publication and SHALL preserve ownership.

#### Scenario: Paged safe catalog
- **WHEN** a guest or learner requests a catalog page
- **THEN** only published safe summaries matching the supported filter are returned in stable order with a continuation identifier when more entries exist

### Requirement: Separate public and authenticated HTTP journeys
Public Learning reads SHALL use Guest access regardless of supplied identity headers. Personal reads, Continue Learning, follows and reading marks SHALL derive the actor only from verified ingress and existing authenticated session context. Staff authoring and template reads SHALL require staff authority. Mutations SHALL accept one bounded JSON value with known fields only; no learner HTTP endpoint SHALL apply solved-practice facts. API fields SHALL use snake_case and existing response envelopes.

#### Scenario: Spoofed public identity
- **WHEN** a public request supplies staff or premium headers
- **THEN** it remains a Guest read and no premium private section is returned

#### Scenario: Actual authoring and personal progress
- **WHEN** verified staff creates and publishes a valid roadmap and a learner follows it and marks eligible reading done
- **THEN** subsequent owning reads and Continue Learning reflect the persisted definition and only that learner's progress

### Requirement: Safe runtime composition and migration policy
Runtime construction SHALL verify the configured allocated owning schema in learning_db with bounded startup time before serving. Protected paths SHALL require a verified gateway TLS peer and existing session revocation checks, with no plaintext/header-only fallback. Requests and HTTP reads/writes SHALL have bounded deadlines. The unnumbered Learning candidate SHALL remain unnumbered until Codex1 allocation; downgrade SHALL refuse retained Learning definitions, progress or solved facts.

#### Scenario: Unsafe activation rejected
- **WHEN** schema allocation/verification, gateway TLS identity or revocation dependencies are absent
- **THEN** runtime construction fails and no listener is activated

#### Scenario: Retained data downgrade
- **WHEN** the candidate downgrade is attempted with any retained Learning data
- **THEN** the transaction fails without deleting any Learning data or schema

### Requirement: Initial authored reading content
The system SHALL provide original unpublished authoring drafts for DSA foundations (arrays, hash maps, two pointers and binary search) and the Beyond LeetCode OS basics pilot (processes and threads, virtual memory and synchronization). Each reading SHALL include an explanation, worked example and self-check reasoning. Drafts SHALL have stable identities and ordering, valid prerequisite graphs and independent editable copies. They SHALL contain no fabricated practice references or solved facts; empty practice SHALL retain reading-only completion. Providing these drafts SHALL NOT automatically persist, publish or expose their bodies to learners.

#### Scenario: Valid unpublished reading-only drafts
- **WHEN** an initial DSA or OS basics authoring draft is obtained
- **THEN** it is unpublished with a valid ordered prerequisite graph and no practice references, and completing its readings requires no nonexistent problem or quiz facts

#### Scenario: Independent draft edits
- **WHEN** an author edits a returned draft's title, reading, prerequisites or attached items
- **THEN** a later draft retains the original stable identities, content and graph

#### Scenario: Original useful reading material
- **WHEN** an author reviews the initial draft readings
- **THEN** each of the seven topics contains original explanatory text, a worked example and self-check reasoning without third-party excerpts

### Requirement: Exact unambiguous Learning JSON requests
Learning mutation requests SHALL use the declared case-sensitive snake_case field names at every object level. Duplicate keys, including escaped aliases, and explicit null for nonnullable fields or array elements SHALL be rejected before any transaction or write. An update definition MAY omit id; if supplied, id SHALL be nonempty and equal the path identifier. The existing1MiB limit, one-object/one-value rule and safe error envelope SHALL remain.

#### Scenario: Invalid JSON leaves persisted state unchanged
- **WHEN** a mutation supplies a case variant, duplicate followed/published key, published:null or empty/mismatching update id
- **THEN** it returns a safe400response without entering a transaction or changing definitions/progress

#### Scenario: Expiry while waiting for the owning lock
- **WHEN** a premium request starts before expiry and waits on the owning PostgreSQL transaction lock until expiry
- **THEN** roadmap/node/Continue/catalog authorization observes the clock after lock acquisition, no protected reading is disclosed and reading progress is not written

#### Scenario: Identifier round trip
- **WHEN** staff creates a roadmap and node with bounded valid identifiers
- **THEN** each identifier round-trips unchanged through its HTTP path; invalid create/update identifiers cannot persist or alter the existing valid route

### Requirement: Owning reading process and bounded private probes
The executable SHALL reuse NewServer and verify owning schema, non-owning DML-only grants and Auth revocation-store availability before binding. Business transport SHALL remain verified gateway mTLS; remote database primary/fallbacks SHALL verify TLS. A separate literal-loopback listener SHALL expose only healthz/readyz, never business routes. Startup/shutdown and probes SHALL be bounded. Startup SHALL NOT migrate, change grants, seed templates, publish drafts or invent practice facts.

#### Scenario: Reading process restart
- **WHEN** staff explicitly authors/publishes a reading roadmap and a learner follows/completes an eligible reading, then the process restarts against its retained owning database
- **THEN** authoritative progress and Continue Learning survive, another account has separate progress, and no other template becomes published automatically

#### Scenario: Unsafe process configuration
- **WHEN** schema/configuration/role/TLS/revocation readiness is missing or the probe address is not literal loopback
- **THEN** the process cannot activate its business listener and errors do not disclose configuration secrets

### Requirement: Verified practice delivery and recovery
In the practice profile, Learning SHALL recover original qualified facts through authenticated owner histories on assignment. A broker record alone SHALL NOT authorize a solve. The source, event, attempt, item and original payload digest SHALL agree. Learning SHALL commit the receipt, any new solve, newly satisfied node completions and their outbox publications atomically before acknowledging qualified deliveries.

#### Scenario: Mixed practice after a restart
- **WHEN** an eligible reading is marked done and its DSA Problem and Quiz receive an accepted non-Contest verdict and a correct evaluation from their owners
- **THEN** both items count once, the node completes once and replay after restart creates no additional completion or publication

#### Scenario: Missing or conflicting evidence
- **WHEN** an owner page has a gap, a positive delivery has no matching original receipt or publication storage fails
- **THEN** the failing delivery remains unacknowledged and no partial completion is committed

### Requirement: Navigable practice references
The learner UI SHALL use the visible Problem catalog to resolve a numeric ID to a slug, link Quiz IDs to their practice page and refresh progress from Learning after practice.

#### Scenario: Returning to a reading
- **WHEN** a learner returns from a practice page
- **THEN** the reading shows server-confirmed progress and offers a refresh while owner events are pending

### Requirement: Interactive branching progression
Learning SHALL display each roadmap as a connected graph from its definition, show current server progress and recommendation, and allow staff to preview the same connections before publication.

#### Scenario: Branch and merge
- **WHEN** two available skills share a predecessor and a later skill requires both
- **THEN** the learner can choose either branch and inspect the remaining prerequisites until the server unlocks the merge

#### Scenario: Progress survives a new session
- **WHEN** a learner returns from practice, reloads, or signs in again
- **THEN** the graph and Continue Learning reflect the current personal projection without manufacturing completion

### Requirement: Shared judging
A combined runtime SHALL use one Submission consumer and preserve Contest context and ordinary practice credit isolation.

#### Scenario: Official and ordinary accepted results
- **WHEN** a Contest result and a practice result commit through the combined graph
- **THEN** only the ordinary qualifying DSA result enters practice history and Contest judging remains attempt-aware

#### Scenario: Author associates unavailable practice
- **WHEN** an authorized author saves an invalid, hidden or missing practice reference in the interactive profile
- **THEN** Learning refuses the write and preserves the prior definition without revealing any answer or hidden statement
