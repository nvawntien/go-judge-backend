## Context

Follow docs/codebase/ARCHITECTURE.md, DATA.md and FLOWS.md: Auth queries only auth_db; business rules live in domain/application, persistence in an outbound adapter. Existing users.created_at and append-only membership_audit(action,previous_premium_until,premium_until,created_at) supply retained records. Admin grants/revokes are separate actions; a checkout extending an unexpired entitlement is not a conversion. Historical account deletion/backfill and pre-audit coverage are not proven.

## Goals / Non-Goals

Goals: runnable read-only source report, strict UTC month bounds, no PII, bounded calls and truthful unavailable rates.
Non-goals: dashboard/API binding, Analytics service, source events, MAU/D7 calculation without activity, shared router/config/migrations or Membership edits.

## Decisions

NON-BREAKING local command contract: from services/auth, `go run ./cmd/kpi-auth-report --config-dir ./config --month YYYY-MM`. Existing DATABASE_* configuration only. Verify exact owning schema through existing connector; no migration or mail/Redis/listener construction. Output start/end-exclusive and counts from a single SELECT snapshot. End is min(next UTC month,now); reject malformed/future month before opening a connection.

A qualifying successful checkout has action checkout,premium_until > created_at and prior premium absent or expired at created_at. Find MIN(created_at) per user over ALL retained qualifying audit history before applying report boundaries. Thus replay/extensions/grants/revokes do not inflate observed first checkouts. These all-user source counts must later be intersected with MAU identities for conversion; they are not labeled a conversion rate or its final numerator.

Report status is observed_retained_records. Verified registrations,D7 retention and premium conversion are explicitly unavailable with no numeric value. Source/database failures return a sanitized error and no report rather than zero. The reader uses silent per-session GORM logging and a two-second/earlier context bound. Counts only cross the port; no account IDs/mailboxes/tokens/audit payloads.

## Risks / Trade-offs

Retained history is not complete historical cohort coverage → explicit coverage label, no full KPI claim. Aggregate query may time out on large history → bounded fail closed; no speculative index/migration. CLI is an operator source tool → no service registration or public route; later authenticated Dashboard binding remains a separate increment. Current month is partial → exact end-exclusive cutoff included. Deployment config/secret references unchanged; no infrastructure execution.

## Documentation impact

Add services/auth/cmd/kpi-auth-report/README.md with source semantics, safe invocation, coverage and smoke instructions. Preserve accepted event contract and canonical specs.
