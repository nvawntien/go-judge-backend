# Learning authoring content

This increment supplies original node readings for delivery-plan M2-05 (DSA)
and the M2-11 Beyond LeetCode pilot, **OS basics**. It is a small set of staff
authoring templates, not a separate library framework or an automatic seed.

`internal/content.Templates()` returns fresh `application.Definition` values in
stable order. Every call allocates independent node and prerequisite slices.
All definitions have `Published: false`, no owner field, no Practice items, and
no Resources links. Bodies contain original explanations, worked examples and
small self-checks with reasoning; no third-party excerpts are included.

| Template ID | Title | Track | Node IDs in author order |
|---|---|---|---|
| `dsa-foundations` | DSA foundations | `dsa` | `arrays`, `hashmaps`, `two-pointers`, `binary-search` |
| `os-basics` | OS basics | `beyond-leetcode` | `processes-and-threads`, `virtual-memory`, `synchronization` |
| `data-structures` | Data structures by example | `dsa` | `arrays-strings`, `linked-lists`, `stack-queue`, `trees` |

For the reading demo, staff can select **Data structures by example**, save a
draft, edit its title and publish explicitly. After Arrays and Strings, both
middle readings are eligible. Continue recommends Linked Lists first by author
order. Trees opens after both middle readings. Use **OS basics** separately
for Free teaser, Premium reading and expiry checks. Access applies by track.

The DSA reading on arrays introduces scans and half-open ranges; hash maps cover
membership and distinct positions; two pointers explain safe candidate removal;
binary search establishes a boundary invariant and handles empty input and
missing targets. Each of the latter three nodes depends on arrays.

OS basics covers execution/isolation and concurrency, page translation and page
faults, then shared-state invariants and synchronization. Virtual memory depends
on processes/threads. Synchronization depends on both earlier nodes.

## Staff authoring handoff

Template bodies must be available only through a staff-authorized selection
path. This package contains no HTTP handler, persistence calls, publishing,
retrieval endpoint, startup action or automatic runtime seed. The parent owns
staff template selection and actual POST authoring. The existing application
Create path assigns ownership from the verified actor and validates the graph.
A staff member can edit the detached definition before creating an unpublished
draft, then review it before any explicit publication.

After publication, all learner content must pass through the existing application
read projections with publication, prerequisites and shared TrackAccess checks.
Importing the content package is not authorization to expose a reading body,
including a premium body through a teaser or Continue Learning response.

The stable IDs above are authoring defaults, not claims that database records
already exist. Reusing an existing roadmap ID through Create should conflict;
choosing a new roadmap identity or updating an owned draft is an explicit staff
action. When updating existing content, allocate a new node ID if a reading's
completion meaning changes materially, as required by the existing mark-retention
semantics. Do not silently republish changed readings under completed node IDs.

## Practice remains pending

Empty Practice is deliberate and uses the existing **reading-only** completion
rule: marking an eligible reading done completes that node. Embedded self-checks
are reading text, not actual Quiz items, tracked attempts or trusted solved facts.

M2-11 depends on M1-12's separately owned pilot of approximately five problems
and ten quizzes. That content/integration dependency remains pending. No live
Problem/Quiz IDs are invented here. Content owners must supply real published,
track-compatible references before staff deliberately attach tracked practice;
adding those requirements changes completion for the affected nodes. This
increment does not complete M1-12, event/producer integration, or the full pilot
runtime experience.

## Verification

Run from `services/learning` with Go 1.25.8 and the shared workspace disabled:

```sh
GOTOOLCHAIN=go1.25.8 GOWORK=off go test -count=1 ./internal/content
GOTOOLCHAIN=go1.25.8 GOWORK=off go test -race -count=1 ./...
GOTOOLCHAIN=go1.25.8 GOWORK=off go vet ./...
```

`TestTemplatesValidateAsUnpublishedReadingOnly` uses existing domain validation
to verify both graphs, stable metadata, absent practice references and reading-only
progress. `TestTemplatesReturnDetachedDrafts` verifies edits cannot mutate later
calls. Database tests retain their existing explicit fixture requirement; no SQL
or adapter change requires a new database fixture for these content additions.

Content-slice verification: module baseline, focused content tests, full-module
race tests and vet passed with Go 1.25.8/GOWORK=off. Strict validation of the
existing add-learning-roadmaps change and whitespace/scope checks passed. Logs:
`/tmp/codex4-learning-content-{baseline,tests,race,vet}.log`. PostgreSQL fixture
tests were not opted into for this content-only change. The parent maintains
OpenSpec scope/progress and API integration separately.
