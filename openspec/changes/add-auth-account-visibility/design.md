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

## Bound review-admission observation

NON-BREAKING internal owning adapter for the existing Problem outbound/review_authority.go contract (Issue1277650547795): accountstate.ReviewRequest retains RequestID,AuthorID,ReviewID,RevisionID,Purpose=review-admission-v1;ReviewObservation returns that exact Request,Eligible,ObservedAt. user.NewReviewAccountObservation(reader).ObserveAccount uses the same Known/Active/Suspended.Visible rule as165. Existing postgres.NewCurrentAccountStateReader(primary) additionally supplies ObserveCurrentAccountState without modifying the accepted current visibility method. One parameterized left-join SELECT returns database statement_timestamp and NULL-safe account booleans together,including an absent account. No application clock replaces owning observation time;enclosing SQL transactions are rejected so an older MVCC snapshot cannot be relabeled with a new statement time. No historical evidence claim. Calls retain earlier/two-second bound and suppress source diagnostics.

Codex1 maps these existing semantics onto its approved Problem-only private native interface;no accepted private wire exists yet and no generation/registration is performed here. Caller IDs are bindings,not credentials. Problem owns original five-second freshness and locked original-evidence recheck;network observation remains outside that transaction. No new expiry/policy shape,parallel identity authority,migration,pool,provider,environment or public endpoint. Current AccountVisibility and historical snapshots remain separate accepted capabilities.

## ARCH-04 corrective private transport composition

The owner architecture audit found that the private Auth listener and upcoming private Problem client bypassed existing shared gRPC observability,unlike the standard public Auth/Problem/Submission/Judge adapters. Correct only this transport seam using pkg/grpc correlation/safe completion interceptors and configured logger/optional existing registry injection. Preserve legacy constructor entrypoints through thin wrappers;do not expose arbitrary dial/server options that could replace the validated TLS policy. Transport correlation is distinct from the original bound business RequestID and cannot authenticate a caller. Never log payload,account IDs,addresses,credentials or raw source errors. Invalid metadata uses the existing shared canonical-regeneration policy. No architecture documentation,accepted business policy,wire fields,schema,public route or private transport/admission/deadline/shutdown limit is changed by the correction. Shared progress/history remains centrally owned;parallel Notification/Contest/Learning router changes are outside this correction.
