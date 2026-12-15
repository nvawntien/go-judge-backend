## Context

Existing Auth get_profile.go resolves username in auth_db and rejects inactive/suspended accounts before mapping public fields. Existing route/envelope stay aligned with Envoy. Canonical user-profile requirement previously omitted account ID;explicit owner amendment is recorded in Issue1297645648465 before implementation. Follow docs/codebase/ARCHITECTURE.md,DATA.md,FLOWS.md and existing ADR0005 HTTP conventions.

## Goals / Non-Goals

Goals: one stable canonical nonzero UUID on eligible public response;preserve visibility/error/private-field behavior and enable existing rating reads.
Non-goals: discovery expansion,new endpoint/role/session claim,rating authorization cache,search/statistics response ID,private native contract or infrastructure.

## Decisions

NON-BREAKING response addition id:string,canonical lowercase hyphenated nonzero UUID,from the owning resolved account only. Existing eligibility is checked BEFORE identity serialization. Malformed owning source identity/nil account fails with the existing sanitized internal error,no partial profile. Database UUID storage is canonical;do not guess an identity from search/browser input.

Only the existing successful profile DTO gains id. Other private fields(email,role,activation/suspension flags,credentials,private storage reference) remain omitted. Missing/inactive/suspended profiles keep existing not-found without data/ID. No new routing or auth behavior.

A public UUID is a resource identifier,not proof of caller identity or authorization. Codex3 uses profile.id with existing Contest rating/history paths;those independently recheck Auth visibility every read. Source outage503 must not render as actual unrated1500.

## Risks / Trade-offs

Intentional narrow privacy-policy change → explicit owner approval and MODIFIED delta before code;public search remains unchanged. Malformed source identity → fail closed,never emit invalid/default UUID. Existing clients tolerate additive JSON field;no field renamed/removed.

## Documentation impact

Add owning API contract at docs/architecture/contracts/auth/public-profile.md and publish exact source through129. Canonical specs are updated only through later standard archive,never edited directly.
