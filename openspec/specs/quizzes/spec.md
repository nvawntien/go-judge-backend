# quizzes Specification

## Purpose
Define a bounded Quiz contract for safe published content and authenticated revision-bound answer evaluation.

## Requirements

### Requirement: Safe published reads
Quiz reads SHALL require current publication and full track access and expose only identity, immutable revision identity, track, question and four ordered options. Public reads SHALL remain DSA-only. Authenticated Premium reads SHALL require staff access or an unexpired membership.

#### Scenario: Published DSA read
- **WHEN** a Guest or supported authenticated actor reads a published DSA Quiz
- **THEN** the response contains four options without the correct option or explanation

#### Scenario: Hidden or unsupported content
- **WHEN** content is hidden, deleted, unclassified, unsupported or outside the caller’s current track access
- **THEN** no content is returned, including to staff

### Requirement: Authenticated exact-revision evaluation
Answer evaluation SHALL require a verified authenticated actor, canonical nonzero UUID identities, one selected option numbered one through four, current publication, full track access evaluated with current time, and the exact current authoritative immutable revision. Successful post-answer results SHALL contain correctness, the correct option and explanation from the exact graded immutable revision only after confirmed commit or replay. Published detail and all failures SHALL exclude the correct option and explanation.

#### Scenario: Valid answer
- **WHEN** an authenticated actor selects an option against the current published revision
- **THEN** correctness is computed from the authoritative revision

#### Scenario: Malformed answer
- **WHEN** an identity is malformed or an option is outside one through four
- **THEN** evaluation rejects the request without persistence

#### Scenario: Access expired or publication withdrawn
- **WHEN** an answer or replay arrives after access expires or publication is withdrawn
- **THEN** no result or protected content is returned

#### Scenario: Public and internal identities differ
- **WHEN** a public Quiz identity differs from its internal immutable content anchor
- **THEN** current and replay evaluation use the owning association and reject revisions bound to another anchor

#### Scenario: Revision changed
- **WHEN** a new answer names a revision other than the current published immutable revision
- **THEN** evaluation reports a conflict without recording an attempt

### Requirement: Durable attempt identity
An answer SHALL succeed only after its attempt, result and existing answer-event intent commit atomically. The same attempt identity and exact actor, Quiz, revision and option SHALL replay the original result without an additional event, subject to current access and publication. Reusing that identity for different input SHALL conflict. Uncertain commits SHALL require retry with the same attempt identity; internal errors SHALL be sanitized.

#### Scenario: Same input replay
- **WHEN** the same attempt and input are retried while the Quiz remains published and accessible
- **THEN** the original durable result and feedback from its retained immutable graded revision are returned without another event, even if a later revision is published

#### Scenario: Conflicting replay
- **WHEN** an attempt identity is reused with another actor, Quiz, revision or option
- **THEN** the request conflicts and reveals no saved result

#### Scenario: Persistence failure
- **WHEN** persistence fails or the commit outcome cannot be confirmed
- **THEN** no success is reported and no internal error detail is exposed

#### Scenario: Canceled request with an ignoring adapter
- **WHEN** cancellation is observed before processing, after a storage or transaction operation, or before a successful return
- **THEN** no content or feedback success is returned, and a potentially committed attempt is recovered only by retrying the same identity

### Requirement: Dormant runtime boundary
Quiz runtime SHALL remain disabled until the owning publication mapping, immutable persistence and atomic event delivery implementation are reviewed and verified. Test doubles SHALL NOT establish durable or production readiness.

#### Scenario: Missing owner implementation
- **WHEN** no owning persistence implementation is supplied
- **THEN** the operation is unavailable and no route is activated

### Requirement: Quiz practice page
The website SHALL expose /quizzes/[id] using the existing authenticated QuizPractice and shared API client. It SHALL show authoritative committed feedback only after a successful answer, provide guests a sign-in return link, and display unavailable content without mock fallback when the API is missing.

#### Scenario: Published quiz answered from the page
- **WHEN** a signed-in user opens a published quiz and chooses an answer
- **THEN** the page reads the safe detail and submits the exact revision and stable attempt identity through the shared API client, then displays only the correlated committed result

#### Scenario: API unavailable to the page
- **WHEN** the Quiz API returns an unavailable response
- **THEN** the page displays an unavailable message without a question, answer options or result

### Requirement: Prepared owning Quiz composition
The Problem composition SHALL reuse the owning QuizEvaluation as both Reader and Attempts. Prepared Quiz route registration SHALL use the existing Problem Router and authentication middleware; GET SHALL validate a present gateway identity and POST SHALL require verified authentication before body parsing. Responses, including authentication denials, SHALL carry no-store. Default production composition SHALL remain unregistered until owning schema, publication and gateway prerequisites are ready.

#### Scenario: Invalid session on a public detail request
- **WHEN** a caller supplies gateway identity for a revoked session
- **THEN** the prepared GET route rejects it through existing session validation rather than silently treating it as a guest

#### Scenario: Default startup before owning readiness
- **WHEN** the unchanged default Wire provider constructs the Problem Router
- **THEN** no Quiz API routes are installed

### Requirement: Original committed Quiz practice recovery
Qualified correct Quiz facts on both supported tracks SHALL be recovered in bounded pages using original committed event bytes, Kafka key, stable identities and SHA256. Capture SHALL share the owning answer/Outbox transaction and use a commit-safe contiguous cursor. Coverage SHALL explicitly exclude unrecorded pre-cutover history. Later visibility/revision changes SHALL NOT revoke earned credit, while interactive access rules remain enforced.

#### Scenario: Recovery overlaps live delivery
- **WHEN** the same original fact arrives through recovery and live delivery
- **THEN** matching source/event/digest yields one monotonic Learning credit and only contiguous durable recovery advances its cursor

#### Scenario: Evidence missing or changed
- **WHEN** original committed bytes, key, identities or digest are absent or inconsistent
- **THEN** recovery fails without inventing history or advancing its cursor
