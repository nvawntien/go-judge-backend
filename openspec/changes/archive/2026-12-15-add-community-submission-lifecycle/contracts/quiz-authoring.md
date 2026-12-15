# Quiz contributor commands — NON-BREAKING

Additive existing Problem HTTP operations; original published Quiz GET/answers
and moderator Claim/Decide contracts remain unchanged. Central registration is
Codex1-owned after owning schema/grants/relay and authenticated D01/D02 readiness.
Default production Wire selects neither operation. No new event or migration.

## Authentication and response

Both operations require the existing verified session middleware before body
parsing. Supported User/Moderator/Admin claims supply actor and typed entitlement;
body/header values supplied directly by clients do not establish authority.
The gateway strips caller identity headers; the existing private service boundary
remains required. These handlers do not create a second JWT authentication path.
All responses, including auth denial, use Cache-Control:no-store. Existing session
store failure50004/HTTP500 is preserved. Bodies are one valid UTF8 JSON object,
at most131072 bytes including whitespace. Duplicate/unknown/null fields and
trailing values are rejected. The draft accepts an optional immutable `track` (NON-BREAKING). Omission defaults to `dsa`. The only other value is `beyond-leetcode`, requiring verified Premium or staff access under the owning locks. Submit derives the track from the persisted draft and rejects a track field.
All UUIDs below are canonical lowercase nonzero; keep them stable on retries.

Success is HTTP200 with existing status/code20000/data envelope and reference-only
data. Failure returns existing fixed safe registry errors with no feedback/private
payload/driver details:400 invalid input,401 unauthenticated,403 denied,404 absent
review,409 stale/conflicting input or three-slot capacity,503 unavailable or
uncertain commit. After503 retain the exact IDs/input; no automatic mutation replay.

## PUT /api/v1/quizzes/{quiz_id}/draft

Exact body fields:
- content_id: opaque UUID for the immutable content anchor; it grants no ownership.
- revision_id: UUID of this immutable revision.
- revision_number: canonical positive int64 DECIMAL STRING, bounded by9223372036854775807.
- expected_revision_id: optional UUID of prior draft; omitted or empty for revision1.
- question: required string, maximum16384 UTF8 bytes after accepted normalization.
- options: exactly four ordered distinct nonempty strings, each at most4096 UTF8 bytes.
- correct_option: integer1–4, the sole correct option.
- explanation: required string, maximum65536 UTF8 bytes after normalization.

The accepted QuizRevision validator remains authoritative. Existing198 Save checks
canonical owning author/Quiz/content association, expected revision, immutable
payload replay and current draft state under its owning locks. Changed payload
under the same revision conflicts. Live/hidden/deleted content cannot be overwritten.
No admission or publication occurs. Return data:{quiz_id,revision_id} only after
confirmed Save. The client retains its opaque IDs for subsequent edits/recovery.

## POST /api/v1/quizzes/{quiz_id}/reviews

Exact required body fields, all UUID strings:
command_id,request_id,admission_id,review_id,revision_id,
precheck_command_id,precheck_id,precheck_attempt_id.

precheck_command_id must differ from command_id. The public Quiz comes from path,
not a body override. No actor, author, eligibility, observations, dataset, correct
answer, pass flag or frozen-binding override is accepted.

First existing199 primary recovery resolves command identity before new draft
reads/external observations. New commands use the canonical owning draft lookup
and actual account/distinct-current-Accepted authority ports. Original evidence
uses configured community-eligibility-v1/5s, existing2s RPC bounds and the earliest
expiry. Existing AdmitQuiz reloads identity/DB-time/full reservations and Recheck
under its owning lock, atomically persisting admission/submitted publication.
No network observation occurs in that transaction.

After confirmed admission, resolve the exact current canonical Quiz review and
invoke existing194 CompleteQuizPrecheck with the separate stable IDs and trusted
actor/author/binding. It loads the frozen payload and persists quiz-v1 successful
structural evidence plus Pending and their existing publications atomically.
Return data:{review_id} ONLY after both admission and precheck confirm. No manual
pass flag, Judge execution or alternative publication path. On precheck uncertainty,
the same request recovers admission without replacing observations and retries
only the same precheck identity. Current deletion/replacement/caller changes fail
closed. Approval remains the existing moderator/181 transaction.

## Owning composition and acceptance

ProvideQuizAuthoringHandler(db,accounts,solves,policy,lifetime) uses one owning
primary and actual198/199/194 writers. It requires nonnil authority ports and the
explicit accepted policy/lifetime; it installs no route/DDL/relay. Codex1 calls
RegisterQuizAuthoringRoutes before SetupRoutes only after actual readiness.

Automated protocol doubles/SQLmock demonstrate software behavior only. Actual
staging must use approved normal Auth sessions and genuine eligibility, draft,
precheck, approval and persisted answer/Practice facts; no direct SQL seeding.
External Email remains disabled. Source readiness is not deployment acceptance.
