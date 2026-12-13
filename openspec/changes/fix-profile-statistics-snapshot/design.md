## Context
See proposal.md. Existing Submission repository computes summary, terminal verdicts, languages and activity with four fixed GORM reads. Current own/public use cases call it directly; public Auth eligibility stays outside the owning database. Follow ADR-0007 service/database ownership and docs/codebase/FLOWS.md/DATA.md.

## Goals / Non-Goals
Keep existing aggregate semantics and privacy; establish one read snapshot without another service, query API or materialized projection. No Auth, premium, leaderboard, frontend, event or schema work.

## Decisions
Use a repository-owned read-only REPEATABLE READ transaction. Keep all four existing queries and ordering on that exact context transaction; return zero stats on begin/query/commit/cancellation failure. Explicitly reject preexisting transaction contexts: GORM nested Transaction uses a savepoint and ignores isolation options, so it cannot prove the required snapshot. No independent fallback connection hides caller state. Existing production callers do not supply such contexts.
A combined JSON aggregate statement would also work but rewrites accepted query/mapping semantics unnecessarily. A read-committed transaction does not provide one snapshot.

NON-BREAKING public contract: DTO/routes/proto/events unchanged. No migration, environment variable, service registration, gateway, deployment requirement or shared owner file changes.
Doc impact: amend docs/codebase/FLOWS.md self/public aggregate consistency description.

## Risks / Trade-offs
A read transaction holds its connection/snapshot through four bounded statements; caller cancellation ends it and no network authority call occurs inside. New nested callers must establish an explicit supported contract rather than silently degrade isolation. Read-only PostgreSQL tests must exercise actual concurrent commits; doubles do not prove MVCC.
