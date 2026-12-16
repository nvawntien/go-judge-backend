# Quiz early client contract — NON-BREAKING, dormant

Candidate additive `/api/v1` operations for Codex4; stable payload semantics, not a live endpoint promise. No router/gateway registration in this increment.

| Operation | Candidate path | Authentication | Success data |
| --- | --- | --- | --- |
| Published detail | GET /api/v1/quizzes/{quiz_id} | Guest or verified supported role | `{ "quiz_id": "<uuid>", "revision_id": "<uuid>", "track": "dsa", "question": "...", "options": ["A", "B", "C", "D"] }` |
| Evaluate answer | POST /api/v1/quizzes/{quiz_id}/answers | Verified user/moderator/admin | `{ "quiz_attempt_id": "<uuid>", "quiz_id": "<uuid>", "revision_id": "<uuid>", "selected_option": 1, "correct": false, "correct_option": 2, "explanation": "..." }` |

POST body: `{ "quiz_attempt_id": "<client-generated uuid>", "revision_id": "<read revision uuid>", "selected_option": 1 }`. Actor, role and premium expiry come only from verified identity context, never body/header values supplied directly by callers. All identities are canonical lowercase nonzero UUIDs. Options are ordered and numbered **1–4**, exactly one correct. No request-supplied question, answer key, explanation or correctness is accepted. Future handlers must reject unknown/duplicate JSON fields, null/missing/noninteger selection and oversized bodies before invocation.

Both success operations use HTTP 200 and the existing `{status, code, msg, data}` wrapper (CodeRetrieved 20003 for GET; CodeSuccess 20000 for POST). Published detail excludes correct_option and explanation. Successful POST includes both, sourced exclusively from the exact retained immutable graded revision after confirmed commit/replay; every failure omits data and feedback. No separate answer/explanation endpoint in scope. No list/pagination or authoring promise.

| Application error | Future HTTP / existing code | Safe message |
| --- | --- | --- |
| Invalid input | 400 / 40001 | invalid quiz request |
| Missing/invalid verified actor | 401 / 40100 | quiz authentication required |
| Missing/hidden/deleted/denied/non-DSA content | 404 / 40400 | quiz not found |
| Stale revision or reused attempt with different input | 409 / 40900 | quiz attempt conflict |
| Missing dependency, corrupt owner data, storage/uncertain commit | 503 / 50300 | quiz unavailable |

Errors omit data and never forward adapter/domain messages. Gateway failures may be empty; clients branch on HTTP status. These are future adapter mappings, not implemented HTTP behavior. Constants verified in pkg/response/codes.go: CodeRetrieved=20003, CodeSuccess=20000, CodeParamInvalid=40001, CodeUnauthorized=40100, CodeNotFound=40400, CodeConflict=40900, CodeServiceUnavailable=50300. No new business codes.

Every request, including replay, checks current publication and TrackAccess at current time, then enforces DSA-only containment. New attempts require the exact current published revision; stale input conflicts. Same attempt + same actor/Quiz/revision/selection replays its durable result, including after a newer revision is published, after validating the saved immutable revision. A hidden/deleted Quiz or lost access suppresses replay. Different actor/Quiz/revision/selection with the same attempt conflicts and discloses no original result. Clients retain attempt ID on network/503 retries; generating a new ID may create a distinct attempt. No client success until the owner confirms commit.

Existing event only: `astracode.quiz.answered.v1`, producer/source `problem` / `astracode/problem-service`, topic `astracode.problem.events`, subject/key `quiz_attempt_id`, aggregate kind `quiz-attempt`, ordering cohort `quiz-evaluation`. Existing data fields: `user_id`, `quiz_id`, `quiz_attempt_id`, `correct`, `track`. No private content/option/key/explanation added. The owning existing Outbox supplies the established CloudEvents identity/time/correlation and preserves identity on replay. This increment defines no event framework or new schema.

Pending owner decisions and runtime blockers are listed precisely in design.md. Codex4 can build DTOs and disabled UI against this contract; runtime must remain disabled until those gates are satisfied.
