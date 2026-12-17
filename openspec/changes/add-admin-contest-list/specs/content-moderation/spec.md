## ADDED Requirements

### Requirement: Coherent four-step problem contribution authoring before testcase upload
The website SHALL guide contributors creating or editing a coding problem through a unified multi-step workflow covering problem metadata, statement and examples, private testcase `.zip` package upload, and final readiness review. Because testcase upload requires an owning problem identity, submitting a new contribution (with or without a queued `.zip` package selected in Step 3) SHALL persist the draft through the owning Problem creation endpoint once and reuse that confirmed draft identity across subsequent edits, retries and inline `.zip` uploads without duplicating drafts or exposing private testcase contents.

#### Scenario: Contributor creates draft and uploads private testcase ZIP inline
- **WHEN** an eligible contributor completes problem metadata and statement steps on `/contributions/new`, optionally selects a testcase `.zip` in Step 3, and saves the draft
- **THEN** the website creates the owning draft once, retains the returned problem identity for inline testcase `.zip` upload and validation metadata, and prevents duplicate draft creation on retry

### Requirement: Bounded page-scoped staff Quiz review preview prefetching
On the staff Quiz review workbench (`/admin/quiz-reviews`), automatic detail prefetching for visible queue items SHALL limit concurrency to at most 4 workers, retain prefetched previews strictly within the current `{ credential, cursor, queueVersion }` page scope, clear pending preview state for every terminal outcome (`review` and `decided`), and transition consistently to the access-denied view if prefetching observes HTTP `401` or `403`.

#### Scenario: Queue page advances or encounters terminal decided item
- **WHEN** moderation staff navigates to another cursor page or prefetch receives a `decided` reconciliation response
- **THEN** prior-page preview entries are evicted and the `decided` item's pending indicator clears without revealing Quiz payload

#### Scenario: Staff authorization expires during preview prefetch
- **WHEN** a background preview prefetch receives HTTP `401` or `403` for the current credential
- **THEN** the workbench transitions to the access-denied state rather than silently swallowing the authorization failure
