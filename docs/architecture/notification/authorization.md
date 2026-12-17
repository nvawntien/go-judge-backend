# Shared Notification actor and session policy — draft

This contract resolves M110-R02. It is NON-BREAKING for the new Notification surfaces and does not modify
Accepted ADR-0007, existing Auth refresh, or Submission tickets. Foundation-only implementation is authorized; feature/router activation and external readiness remain gated.

## One actor and visibility predicate

The shared native Actor is `(user_id UUID, role, session_iat int64, session_exp int64, trusted_ingress)`.
REST derives it only from verified gateway provenance; Notification SSE derives exactly the same values from
a verified Notification ticket. Supported roles are User, Moderator, Admin. A caller cannot supply or override
the owner, role, session timestamps or purpose through body/query/ordinary headers.

One shared policy performs identity/role parsing, `session_iat < session_exp`, current time strictly before
session_exp, and Redis logout-all comparison: `session_iat <= cutoff` is revoked. Unavailable revocation evidence
fails closed. List, count, read, and SSE snapshot use the identical predicate:

`item.recipient_id == actor.user_id AND (item.kind != moderator_digest OR actor.role in {moderator,admin})`.

No staff ownership override. Missing, foreign and role-invisible items have the same not-found outcome.
Counts and page totals apply that predicate before aggregation/pagination. No Auth role/entitlement RPC is
introduced on these request paths. Metadata-only notices contain no premium content requiring enrichment.

The current gateway forwards iat but not exp. Foundation must establish the reviewed NON-BREAKING
Notification actor transport: verified JWT `exp` forwarded as `X-Token-Exp`, stripped before JWT extraction
alongside caller identity headers, validated as exact integer seconds, and carried into Notification's
actor adapter. Do not infer expiry from iat+15min, trust an arbitrary header or copy ticket issuance time.
Existing core consumers can ignore the added header. The accountable platform/ingress owner explicitly approved this bounded transport in foundation-apply-evidence.md.
Native integer precision is additionally protected by the same-credential lexical guard; Notification requires
verified gateway TLS identity, exact metadata and fresh session/revocation evidence. Actual Notification listener,
certificate and route activation remain integration/platform gates.

## Ticket claims and bounds

| Claim | Meaning / validation |
|---|---|
| iss | Notification's configured issuer |
| aud / purpose | notification-stream / notification_stream, distinct from Submission |
| sub / role | Exact UUID and role of the issuing verified actor |
| session_iat / session_exp | Original access JWT iat/exp, copied without renewal |
| iat | Ticket issuance time; diagnostic/signature validity only, never logout cutoff authority |
| exp | `min(ticket.iat + 60 seconds, session_exp)`, exclusive admission expiry |

Use a dedicated signing namespace/key, approved algorithm/key ID, no caller-selected algorithm. Require
session_iat <= ticket.iat < ticket.exp <= session_exp. New admission rejects at/after ticket.exp. A stream
admitted earlier can survive ticket admission expiry only until `min(connection_start+5min, session_exp)`.
It never survives its underlying session expiry. Check fresh expiry before every output, not merely at setup.
Ticket renewal requires a still-authorized REST actor and does not change the original session timestamps.

Admission, each snapshot/business output and heartbeat apply the same revocation policy; revoked/unavailable
evidence closes without further private data. A monotonic expiry timer bounds the connection, and a fresh
wall-clock check after pauses prevents stale output. No historical replay or bearer-ticket logging.
Snapshot Actor is ticket-bound; mismatching requested/loaded owner fails closed. SSE accepts no user_id filter.

## Role transitions preserve accepted Auth behavior

Baseline `assign_role.go` updates the role without a logout-all operation; `refresh_token.go` uses the role
from the presented refresh token. Accepted ADR-0007 explicitly retains this policy. Notification authorizes
the verified token role, NOT a fictitious current DB role. A demotion without revocation does not retroactively
change that token or ticket's role; refresh can retain the old role under Auth's existing policy. Never claim
immediate demotion enforcement or redesign Auth here. New sign-in/credentials use their verified issued claims.

Explicit logout-all/suspension cutoff revokes old REST actors and tickets using original session_iat, even if
the ticket was issued later. Promotion does not upgrade an existing User ticket. The current-role Auth digest
directory selects new recipients independently; it cannot upgrade request authority. A requirement for immediate
role revocation needs separately approved Auth policy, outside this refinement.

## Frontend scope and regression cases

Cache/stream scope is the authenticated user's credential generation plus role/session identity, not just a
numeric version. On logout, credential/role change or user switch, close streams, clear items/count/version and
cancel/discard old requests. Associate every response with its issuing scope. Do not decode an untrusted token
as authorization or add a new Auth framework; expose scope changes through the existing AuthProvider boundary.

Foundation publishes executable shared-policy probes for A/B/C. Required cases: valid owned ordinary/digest
items across every surface; no staff override; promoted/demoted old and newly issued claims; refresh-role policy
unchanged; cutoff after original iat but before ticket iat; session expiry earlier than 60s; wrong purpose,
tampering, owner mismatch, unavailable Redis and forged exp; output after pause/expiry; stale frontend response
with higher version from a previous user/session. Mock claims are not actual gateway trust evidence.
