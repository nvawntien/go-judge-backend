# Membership business contract — NON-BREAKING

This draft adds Auth-owned APIs; no existing route or payload is removed. Existing HTTP response envelopes and gateway JWT/session checks apply. Exact additional routes must be registered in Envoy before the UI is deployed. No API accepts a caller-selected expiry, user role, duration or payment data.

| Method and route | Request | Success data |
| --- | --- | --- |
| GET /api/v1/me/membership | none | Membership status |
| POST /api/v1/me/membership/checkout | `{request_id: UUID, confirm: true}` | `{membership: status, credentials: existing LoginResponse}` and existing HttpOnly credential cookies |
| GET /api/v1/admin/users/{user_id}/membership | none | Membership status; Admin only |
| POST /api/v1/admin/users/{user_id}/membership | `{request_id: UUID}` | Membership status; Admin only |
| DELETE /api/v1/admin/users/{user_id}/membership | `{request_id: UUID}` | Membership status; Admin only |

Status is `{user_id: UUID, premium_until: RFC3339 UTC string|null, active: boolean}`. Active means expiry is strictly after the server clock; account authentication, active/suspension, visibility and authorization checks remain independent.

The entitlement duration is exactly720hours/30days. Grant/checkout use max(now,current expiry)+720h, normalized to whole UTC seconds. Revoke sets NULL. Each mutation locks the target user and commits the expiry update plus audit record together. Audit records contain only generated operation/request/actor/target IDs, fixed action, old/new expiry and server time; no email, name, credential or free-text field. They are append-only through the application and candidate SQL trigger.

request_id is a client-generated UUID scoped to the actor. A repeated matching actor/request/target/action returns the current account state without another extension or audit record. Reuse for another target/action returns409/40900. A replay after a revoke must never mint credentials carrying the historical granted expiry: checkout always issues from the current locked account snapshot. A token issuance failure after COMMIT can be retried with the same request_id. A new intentional renewal uses a new request_id. Clients must not replay a failed mutation with a fresh ID automatically.

The three mutation payloads also accept optional expected_actor_id (UUID). The UI sends its captured verified Auth actor; the server compares it with authenticated claims before any transaction and returns409 on mismatch,400 on malformed input. This assertion never supplies authority or selects a target. It prevents a queued action from being applied to another account after cookies change. Older/direct callers may omit the assertion and still act only as their authenticated identity.

Checkout uses the existing credential-write coordinator. Before admission an aborted caller cancels with no intent; after admission the cookie write completes under the existing same-tab/cross-tab lock even when its former UI retires. Its retired UI result is ignored. Component unmount must not cancel an admitted credential mutation and create a cookie-write ordering gap. Login/logout, refresh admission, credential generations and the accepted coordinator implementation remain unchanged.

Missing/invalid request or confirm!=true returns400/40000. Missing/invalid session returns401; non-Admin cross-account access403/40300. Missing account404/40401. Grant/checkout refuse inactive/suspended target accounts with403; revoke remains available to Admin for those targets. Persistence/issuance failures return500 without logging request bodies or credentials. Responses are private/no-store. Checkout returns fresh credentials; refresh always uses the current account expiry and preserves existing token-role semantics and logout-all checks.

JWT premium_until is optional canonical positive decimal Unix-seconds **string**. Missing expiry omits it; malformed claims do not grant premium. X-User-Premium-Until has the same representation and must be stripped from untrusted input before mapping the verified claim. Context expiry is zero when missing/malformed. No protobuf/event contract is changed. No notification event producer is added in this slice.

Session renewal preserves the original authenticated iat for checkout and refresh; a new login starts a fresh epoch. After both credentials are signed, the existing Redis revocation cutoff is checked again. If logout-all/suspension raced the operation or that final check fails, no credentials/cookies are returned. If invalidation occurs after the final check, the preserved iat still falls under its cutoff. Expiry/TTL and refresh role behavior remain unchanged. The entitlement write may already have committed when credential issuance/check fails; the same request_id recovers it without another renewal.

Codex1 allocated Auth00002 in issue124 (decision7623878427); the new owning migration is services/auth/migrations/00002_membership.sql and AuthVersion advances to2. Auth00001 and all applied SQL remain unchanged. Directory's unpromoted00002 candidate requires its own future00003 successor. Problem00008 is reserved only if a later fully enforced premium-unlock migration is needed; the DSA-only storage CHECK and all premium read/admission guards remain intact.

Gateway integration is prepared in gateway-membership.patch for Codex2; no repository gateway/production configuration is changed here. The four-source/test-file patch adds the five protected routes, removes caller-supplied premium headers in both sanitation layers, maps only the verified signed claim and extends the existing Envoy tests. Run the existing generator after applying it to regenerate both outputs and the route inventory. Isolated actual Envoy/Traefik tests passed55route forwarding and the new premium-header group across cookie/Bearer plus direct/managed development/production paths; public routes strip the header, absent claims cannot acquire forged expiry, and malformed expiry remains invalid in the shared parser. The owner can check/apply with `git apply --unidiff-zero --check` / `git apply --unidiff-zero`, regenerate and execute the complete existing Envoy suite. Production activation is not implied. Until integrated, public gateway calls to the new API remain unavailable and the new context field is not authorization evidence for a content unlock.

### Simulated checkout receipts (NON-BREAKING)

Checkout adds `receipt` for the original committed checkout, including on replay. GET /api/v1/me/membership adds `receipts` when available, limited to 50 self checkouts ordered by created_at and id descending. The receipt records the historical expiry. Only current entitlement controls access. The single plan lasts 30 days. All card fields use fixed synthetic options confined to the browser.
