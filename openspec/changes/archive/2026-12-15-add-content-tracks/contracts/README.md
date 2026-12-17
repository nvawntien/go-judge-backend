# M1-03 affected contracts — Round 3 draft

Planning only; independent Gate 1 has not passed. See [design](../design.md) for A01–A24, the storage fence, secondary-data invariant and supported cutover. [problem.openapi.yaml](problem.openapi.yaml) is OpenAPI 3.1, covering all 15 affected operations. Existing unchanged diagnostic detail and additional DTO fields remain allowed; the draft does not add routes or waive existing required authoring content. Formal validation uses openapi-spec-validator 0.7.2, installed in an isolated temporary virtual environment, not a project dependency.

## Compatibility and trust

**NON-BREAKING wire additions:** optional REST track inputs and response field, optional filter, protobuf response field 6. **BREAKING input semantics:** previously ignored supplied `track` is now selected/validated and can reject the request; conservatively coordinate website/server in the same implementation PR/release under accepted ADR-0005. Omitted creation remains DSA, omitted filter all eligible tracks. Additive syntax does not certify runtime compatibility: new strict Submission consumer + old Problem server receives empty track and returns 503; unsupported while serving traffic. Server-first closed-ingress/drain/stop ordering and the temporary DSA-only database CHECK remain required. The CHECK protects stored classification, not author intent: an old binary can ignore a supplied premium track and insert DSA, so it does not prove old-binary behavioral compatibility. See design's five-row old/new matrix and rollback order.

Both existing cookie `access_token` and `Authorization: Bearer <JWT>` authentication are alternatives in OpenAPI. Gateway JWT validation/sanitation and shared service middleware/session cutoff remain unchanged. Never accept client-supplied `X-User-*` as identity. Public paths remain public even for staff callers. Private RPC actor metadata is derived from verified claims, not a fresh Auth database role. Role assignment/refresh does not synchronize roles immediately: eligible refresh keeps the token role. Verify former staff with valid new User credentials, separately invalidated old credentials and still-eligible old staff credentials. No Auth/JWT/refresh/entitlement changes.

## Input, output and validation

Shared track values in `pkg/`: exact `dsa`, `beyond-leetcode`. `system-design` and other unknown values are unsupported without staff exemption. Invalid stored track: no list/count eligibility, direct read/admission 40400, mutation 40000, never fallback to DSA.

- Track field spelling is exact; JSON aliases such as `Track` and duplicate `track` members are invalid (40000) rather than allowing Go case folding/last-value decoding to erase presence or intent.
- Create: omitted track defaults DSA; exact premium is recognized but forbidden for every role (40300). Explicit null/empty/whitespace/case variant/nonstring/array/object/unsupported track is 40000. Malformed JSON or missing existing required fields is 40000. This is not an acceptance of track-only create bodies.
- Update order: authenticate and validate syntax independently of stored state (invalid/null/nonstring/unsupported track→40000); load under existing row lock; validate stored classification and enforce existing action/ownership/visibility checks; deny premium mutation; only then compare track for an otherwise authorized DSA update and atomically write. Unauthorized DSA updates retain existing 40300 for omitted/same/conflicting valid track. Eligible DSA omission/same preserves, conflicting supported input→40900 without field/tag changes. Valid premium updates by owner, non-owner or staff are uniformly 40300 for omitted/same/conflicting supported input, never 40900 based on stored equality. No conflict disclosure before authorization.
- List: one optional exact scalar track; absent means all eligible tracks. Empty, literal `null`, repeated keys (including same value), comma list or unknown is 40000. Existing page/limit omitted or empty uses 1/20; noninteger/out-of-bounds is 40000. Difficulty omission/empty permitted, otherwise exact easy/medium/hard. Preserve escaped literal title/slug search, existing tag normalization/visibility and filter intersection before count/page.
- Detail/delete/publish/hide/package paths do not accept a track selector: stored track and independent actor/action/visibility rules decide. Numeric problem_id must be positive; malformed URI is 40001. Public slug trims surrounding whitespace, exact case, blank invalid 40000.
- Response track is mandatory on successful Problem list items, public detail, owner representation, staff/privileged detail and successful internal admission metadata. Public statements/limits/tags remain unchanged; no premium teaser, title or slug appears publicly. Privileged details retain their existing author/Hidden/audit/testcase metadata fields. HTTP testcase metadata retains id/problem_id/test_count/version/created_at/updated_at, **without a track field or signed URL**; no new premium projection. It is guarded by the parent Problem's classification. Submission response fields remain unchanged; no request-supplied track authorizes admission.

Staff website actions: only eligible DSA rows expose existing edit/delete/publish/hide actions. Supported premium synthetic fixtures, both Hidden and mistakenly Published, expose independently authorized inspection only: no edit, delete, publish, hide, testcase mutation, Run or Submit action on list, detail or package views. Backend authorization remains authoritative even for direct requests. No response action field or new endpoint is introduced.

## Exact status/business-code and authorization outcomes

All service JSON uses `{status,code,msg,data}` for value successes; void success may omit data. Errors use `{status:"error",code,msg}` with **data absent**. A gateway 401 can have an empty/non-JSON body; clients must accept it. New logic uses existing registered codes; preserve legacy 50001→HTTP 400. Existing 50000/50002/50003/50004 map HTTP 500; existing dependency 50300→503, Judge timeout 50400→504. No new registry entries.

Authentication precedes protected actions. Guest/invalid or session-invalidated credentials: gateway 401 (body may be absent) or service 40100; service may retain existing 40101/40102 credential codes. Unsupported role: 40300. Stored invalid classification is denied before ownership-specific disclosure. Existing unrelated validation remains intact. Valid supported premium **reads** by User return 40400 before owner/non-owner differences; premium **mutations** by any supported authenticated role return 40300. Staff role checks still apply independently.

| Operation | Success HTTP / code / fields | DSA authorization | Premium synthetic fixture outcome |
|---|---|---|---|
| GET /api/v1/problems | 200/20000; items,total,page,limit; track per item | Published public; no entitlement | Exclude from items/count/page even mistakenly Published |
| GET /api/v1/problems/{slug} | 200/20000; public Problem + track | Published public | 404/40400 any role/state |
| GET /api/v1/my/problems | 200/20000; owned items + track | Auth supported role, own nondeleted | User excluded; staff own fixture inspection only |
| GET /api/v1/admin/problems | 200/20000; items + track/author/Hidden | Moderator/Admin, all nondeleted | Staff inspection only; lower role 40300 |
| GET /api/v1/admin/problems/{problem_id} | 200/20000; privileged detail + track | User owner or staff; User other author 40300 | User owner/non-owner × Hidden/Published 40400; staff inspection only |
| POST /api/v1/admin/problems | 201/20100; owned Problem + track | Supported role, Hidden, claims author | 40300 every role, zero writes |
| PUT /api/v1/admin/problems/{problem_id} | 200/20000; owned Problem + track | User owned Hidden or staff; immutable | 40300 every role after syntax and existing authorization/P3 checks, before track comparison; no mutation |
| DELETE /api/v1/admin/problems/{problem_id} | 200/20000; no data | User owned Hidden or staff; soft delete | 40300 every role; package metadata/objects unchanged |
| PATCH /api/v1/admin/problems/{problem_id}/publish | 200/20000; owned Problem + track | Staff only; inactive attached tags 40000; no package prerequisite | 40300 every role, no visibility change |
| PATCH /api/v1/admin/problems/{problem_id}/hidden | 200/20000; owned Problem + track | Staff only; idempotent DSA hide | 40300 every role, no visibility change |
| GET /api/v1/admin/problems/{problem_id}/testcases | 200/20000; six existing metadata fields | User owner Hidden/Published or staff; non-owner 40300 | User 40400 regardless of owner; staff inspection only; absent package 40400 |
| POST /api/v1/admin/problems/{problem_id}/testcases | 201/20100; six metadata fields | User owned Hidden or staff | 40300 every role before staging/metadata effects |
| DELETE /api/v1/admin/problems/{problem_id}/testcases | 200/20000; no data | User owned Hidden or staff | 40300 every role; no package deletion |
| POST /api/v1/submissions/run | 200/20000; existing run results | Existing supported actor, DSA visibility/language/limits | 40400 **every role**, zero Judge calls |
| POST /api/v1/submissions | 201/20100; existing submission fields | Existing supported actor, DSA visibility/source rules | 40400 **every role**, zero Submission/Attempt/Outbox/event |

Additional exact outcomes: missing/deleted Problem or missing package 404/40400; null/missing file or invalid ZIP/size/package limits 400/40000 (existing Problem upload classification, not a new 413). ZIP limit 50 MiB compressed, 100 MiB extracted, 2000 numeric paired files. Existing slug/track conflict 409/40900. Existing Run oversized payload 413/41300, unsupported Run language 422/42200, existing rate limiting 429/42900. New unusable metadata response 503/50300. Cancellation and service deadlines keep existing mapping; no generic reclassification.

## gRPC — NON-BREAKING field, strict runtime ordering

Apply-time source change only, `problem.v1.GetProblemResponse`:

```proto
// Canonical stored track on successful admission metadata. M1-03 success is dsa only.
string track = 6;
```

Fields 1–5 retain number/type/meaning/units. Request problem_id=1, actor_user_id=2, actor_role=3 unchanged. No renumber/reuse/new RPC. Field string uses exact shared identifiers, native protobuf presence/default: an omitted field decodes empty and is **unusable**, not DSA. Establish actual protoc/Go plugin versions and reproducible generation first; currently no established repository command, so implementation remains blocked on that prerequisite.

| Condition | RPC / consumer result | Existing HTTP translation |
|---|---|---|
| Nonpositive ID | InvalidArgument | 400/40000 |
| Missing actor identity/role | Unauthenticated | 401/40100 |
| Unsupported/retired role | PermissionDenied | 403/40300 |
| Missing/deleted, Hidden DSA unauthorized, any premium for **any role**, invalid stored track | NotFound | 404/40400 |
| Allowed DSA metadata | Success with track=dsa, identity/title/slug/limits only | Existing admission behavior |
| New consumer sees empty/unknown/reserved track | Local service-unavailable error | 503/50300; zero execution/writes |
| New consumer sees supported premium response from faulty server | Local problem-not-found error | 404/40400; zero execution/writes |
| Deadline/cancellation | Existing DeadlineExceeded/Canceled | Existing cancellation handling; no new retry policy |
| Internal/Unavailable | Existing dependency-unavailable mapping | 503/50300 |

Preserve one-second consumer budget and existing read-only retry safety; do not add automatic mutation retries. GetProblem does not provide authoring inspection, even to staff. HTTP inspection metadata must not be used to authorize Run/Submit. GetTestCase wire format remains unchanged, private and trusted; supported runtime can only have DSA jobs. Rejudge/history/tickets/profile routes remain unchanged, bounded by the design's DSA-only stored-data invariant; violations block release rather than silently exposing imported premium history.

## Cache, storage and handoff fixtures

Private Redis v2 requires exact track plus all current payload fields; v1 never interpreted as v2. Missing/null/unknown/mismatched payload reloads canonical state within existing budgets; canonical invalid track denies. Every hit/load reauthorizes; staff-inspected premium fixture never authorizes any Run/Submit. Storage migration asserts both permanent enum CHECK and temporary DSA-only CHECK; test-only premium fixtures explicitly omit the latter only in disposable databases. No runtime premium seeds.

Formal OpenAPI + schema/example checks validate **documents**, not future feature behavior. Future acceptance names A01–A24 cover secondary response absence, role-claim semantics, exact mappings and supported cutover. M1-04 must verify all these paths plus history/derived-data TrackAccess before removing guards/storage CHECK; no permissive deployment gap. No notification schema/producer, gateway identity or judge message changes. M1-06 reconciliation remains its owner’s work.
