## Context

Follow docs/codebase/ARCHITECTURE.md,DATA.md and FLOWS.md. Existing user/resolve_public_user.go rejects inactive/suspended accounts; UUID rating reads cannot derive a trusted username from browser input. Existing Auth reader patterns bound lookups and suppress sensitive persistence logging.

## Goals / Non-Goals

Goals: current UUID visibility,distinct source failure,false for nonexistent/ineligible,no PII.
Non-goals: historical state,current-state substitution for rating cutoff,evidence/history schema,Membership/JWT/router edits or unverified public/native registration.

## Decisions

NON-BREAKING internal port: usecase.NewAccountVisibility(reader).Visible(ctx,userID)(bool,error); postgres.NewCurrentAccountStateReader(db) implements ReadCurrentAccountState(ctx,uuid.UUID). It returns only Known/Active/Suspended,not role/email/profile. Canonical nonzero UUID validation precedes persistence. Reader SELECTs explicit booleans from auth_db; NULL suspension fails closed. Active AND not suspended is visible regardless of User/Moderator/Admin role. No caching. Both usecase and reader retain earlier caller deadline or at most2seconds; all non-context source failures sanitize to ErrUnavailable. Missing account and all ineligible states have the same false result.

The statement path continues to use existing verified claims.Username + resolver and EXACT UserID correlation; this new UUID visibility result does not replace authentication. Codex1 supplies verified private identity/registration and dedicated pool. Constructor performs no SQL/startup/DDL/listener activation.

## Risks / Trade-offs

Concurrent eligibility changes can follow a successful read → owners recheck each request; no cache. Canonical ID is an identity key,not a browser authorization credential. Past rating cutoffs remain unknown until separate coordinated history exists. No migration/env/config/gateway/event/proto/platform change.

## Documentation impact

Publish constructor/port and integration constraints through Issue129 and this change contract; preserve canonical specs and owning source contracts.
