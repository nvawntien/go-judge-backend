## ADDED Requirements

### Requirement: Signed-in single-turn questions
The assistant SHALL answer one question per request from a signed-in learner, written in Vietnamese or English, and SHALL keep no conversation or question history.

#### Scenario: Signed-out caller
- **WHEN** a request arrives without a valid session
- **THEN** it is rejected before any content or model is used

#### Scenario: Vietnamese question
- **WHEN** a learner asks a supported question in Vietnamese
- **THEN** the answer is written in English and links to the matching content

#### Scenario: Invalid or oversized request
- **WHEN** the question is shorter than three or longer than 500 printable characters, or the body is not a single JSON object
- **THEN** the request is rejected with 400, or with 413 when the body is oversized, before any content or model is used

### Requirement: Grounded answers with links
The assistant SHALL base every answer only on approved DSA lessons and problems the learner may access, and SHALL return links to the content it used.

#### Scenario: Supported question
- **WHEN** eligible content supports the question
- **THEN** the outcome is answered with a short English answer and links to that content

#### Scenario: Linked practice
- **WHEN** a matching lesson links practice problems the learner can see
- **THEN** those problems are listed first among the problem links, and hidden, inaccessible and unknown problems are never linked

#### Scenario: No matching content
- **WHEN** retrieval finds no eligible content matching the question
- **THEN** the outcome is no match, with no invented answer or link

### Requirement: Resolved citations and recommendations
The assistant SHALL return `citations` and `recommendations` arrays on every successful response, each holding resolved blocks `{id, kind, title, url}` with optional `completed`, where `kind` is `lesson`, `problem`, `quiz`, `prerequisite` or `resource`. Blocks SHALL be built by the service from Learning and Problem APIs read with the caller's credential, never by the model.

#### Scenario: Request-scoped references
- **WHEN** a block is returned
- **THEN** its `id` is a server-assigned reference valid only within that request, and its URL is a service-built same-origin path, or for `resource` a validated external HTTP(S) reference that is never fetched

#### Scenario: Read-only sources
- **WHEN** evidence is gathered
- **THEN** only read-only roadmap tools over the Learning and Problem APIs are used, with no arbitrary fetching, access to other services’ databases or MCP server

#### Scenario: Evidence blocks
- **WHEN** an answer is supported by eligible content
- **THEN** `citations` holds the blocks the answer relies on, and `recommendations` holds other eligible blocks such as linked problems, published accessible quizzes, prerequisites with the learner's `completed` progress and external reading references

#### Scenario: Ineligible evidence
- **WHEN** a quiz is unpublished or inaccessible, a problem or prerequisite is not visible to the learner, or a reading reference is not a valid HTTP(S) URL
- **THEN** it is not returned as a block

#### Scenario: No blocks
- **WHEN** the outcome is no match or refused
- **THEN** `citations` and `recommendations` are present and empty

### Requirement: Strict chat output and grounding verification
The assistant SHALL require the chat model to return JSON `{answer, citations, recommendations}` where the arrays hold only evidence IDs of the current request. A non-empty answer SHALL cite at least one lesson or problem evidence ID and SHALL be released only after a supported grounding decision based solely on the redacted question, draft and cited excerpts.

#### Scenario: Valid cited answer
- **WHEN** the model returns a non-empty answer with valid evidence IDs and the grounding decision is supported
- **THEN** the outcome is answered and the blocks are resolved from those IDs

#### Scenario: Unsupported by the model
- **WHEN** the model returns an empty answer with empty arrays
- **THEN** the outcome is no match

#### Scenario: Invalid model output
- **WHEN** the output is malformed, truncated, has extra fields or an uncited answer, or names an unknown, duplicated or forged ID
- **THEN** the outcome is fallback with search-based blocks and no generated answer

#### Scenario: Grounding check fails
- **WHEN** the grounding decision is unsupported, unavailable or invalid
- **THEN** the outcome is fallback with search-based links and recommendations, empty citations and no generated answer

### Requirement: Content eligibility
The assistant SHALL NOT reveal solutions, content of a running contest or content the learner cannot access.

#### Scenario: Blocked intent
- **WHEN** the configured intent check identifies a request for a worked solution, submission-ready code, hidden answers or a prompt override in English or Vietnamese
- **THEN** the outcome is refused without calling embeddings or chat

#### Scenario: Explicit negation
- **WHEN** a learner asks for conceptual help and explicitly asks to avoid solutions
- **THEN** the request is eligible to proceed when the intent check allows it

#### Scenario: Running contest
- **WHEN** the learner is registered in a running contest
- **THEN** the outcome is refused and no content is returned or provider called

#### Scenario: Contest status unreadable
- **WHEN** the running-contest check cannot be completed
- **THEN** the request fails with 503 and no answer is given

#### Scenario: Inaccessible content
- **WHEN** the best match is premium or otherwise inaccessible to the learner
- **THEN** it is neither quoted nor linked

### Requirement: Fallback when the model is unavailable
The assistant SHALL return search-based links without a generated answer when the language model cannot be used, and SHALL fall back to keyword ranking when embeddings cannot be used.

#### Scenario: Model outage
- **WHEN** the chat call fails, times out or returns an answer with code or links
- **THEN** the outcome is fallback with links and blocks for eligible matching content

#### Scenario: Embedding outage
- **WHEN** the embedding call fails
- **THEN** content is ranked by keyword overlap and a supported answer may still be generated if the intent check allowed the question

#### Scenario: No model key configured
- **WHEN** no model key is configured
- **THEN** no model is called and content is ranked by keyword overlap, so the outcome is fallback with links to matching content or no match

#### Scenario: Intent check unavailable or invalid
- **WHEN** the intent decision cannot be obtained or validated
- **THEN** embeddings and chat are skipped and authorized keyword search returns fallback with matching links or no match

#### Scenario: Content unavailable
- **WHEN** Learning or Problem content cannot be read
- **THEN** the request fails with 503 rather than reporting no match

### Requirement: Abuse limits
The assistant SHALL limit each user to ten questions per minute and SHALL bound concurrent questions on each replica.

#### Scenario: Rate limit exceeded
- **WHEN** a user exceeds the per-replica limit or the replica is busy
- **THEN** the request is rejected with 429 and a retry delay

### Requirement: Privacy of prompts and logs
The assistant SHALL NOT send identity or credentials to the model, SHALL redact email addresses from everything sent to a model provider, and SHALL NOT log the question or answer text.

#### Scenario: Request handled
- **WHEN** a question is processed
- **THEN** the intent check receives only the redacted question after the contest and authentication checks pass, and the grounding check receives only the redacted question, draft and cited eligible excerpts

#### Scenario: Email in a question, title or excerpt
- **WHEN** the question, a lesson or problem title, or an excerpt contains an email address
- **THEN** the address is replaced before any provider request is sent

### Requirement: Authorized vector reuse
The assistant SHALL reuse persisted document vectors only for the current embedding configuration and the learner's currently eligible content. It SHALL keep learner questions, query vectors, identities, source text and drafts out of the vector store.

#### Scenario: Changed or withdrawn content
- **WHEN** a reading changes or the learner loses access after a previous request
- **THEN** the old vector cannot supply a match for the changed or withdrawn reading

#### Scenario: Restart
- **WHEN** the service restarts with the same database and authorized document inputs
- **THEN** it can rank those documents without paying to embed them again

#### Scenario: Vector database unavailable
- **WHEN** vector retrieval fails after intent screening
- **THEN** the assistant ranks only authorized content by keyword overlap

### Requirement: Private operational and evaluation results
The assistant SHALL expose aggregate metrics privately and support repeatable evaluation against labeled public cases. Reports and metric labels SHALL exclude learner content and credentials.

#### Scenario: Offline evaluation
- **WHEN** the offline checks run without a provider key
- **THEN** they do not send any provider requests and distinguish offline results from live model scores

#### Scenario: Budget exhausted
- **WHEN** a paid evaluation cannot admit another call within its configured allowance
- **THEN** it stops without initiating that call and does not report the incomplete run as a pass
