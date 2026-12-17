# ADR-0015 — Restricted moderator directory for Notification digests

| Field | Value |
|---|---|
| Status | Accepted |
| Date | 2026-12-06 |
| Owners | Auth capability owner; Notification capability owner |
| Requirement | F-21 moderator digest; M110-R03 |
| Review | Independent ChatGPT technical PASS; explicit Orchestrator human acceptance and Auth/Platform owner approval recorded below |

## Context

Accepted [ADR-0007](0007-service-boundaries-and-data-ownership.md) authorizes Notification's background Problem
count and eligible-email queries, but does not establish a moderator directory. A daily durable per-recipient
digest needs an authoritative recipient set. Inferring it from browser sessions, user events or another
service's tables would be incomplete or violate ownership. This new cross-owner purpose merits a supplemental
decision under workflow §10. It does not amend any Accepted ADR or core-journey dependency.

Number coordination: fetched origin refs and active committed work were inspected; highest identifier was
0014. No committed 0015 was found. This proposal reserves 0015 on PR #95; recheck before acceptance/merge.
No uncommitted work or another agent's worktree was inspected.

## Decision

Add Auth-owned, background-only `ModeratorDirectoryService.ListDigestRecipients` for the authenticated
Notification identity over certificate-verified encrypted transport and per-method authorization. No public
gateway route, public identity extension, address, name or cross-service SQL. Auth returns only UUIDs of eligible
non-suspended Moderator/Admin accounts; the exact r2 native snapshot semantics have owning approval.
Actual server implementation and activation requirements remain separate gates. Normal request authorization still uses the accepted token-role policy, not this directory.

A stable request UUID/due instant creates or recovers one immutable paged recipient snapshot. Tokens bind to
snapshot/caller, pages are ordered/unique, incomplete pagination is not a complete recipient population. Auth
owns any snapshot schema/index/migration and bounded query/admission capacity. Unknown/expired snapshots fail
explicitly; Notification cannot silently substitute a changed population during partial daily recovery.

The Orchestrator approves digest product direction: due 09:00 Asia/Ho_Chi_Minh, same-day [09:00,09:15) recovery,
no new effect attempts at/after cutoff or historical backlog, zero no notice, frozen complete successful evidence,
daily recipient uniqueness and the existing ADR-0007 PostgreSQL advisory-lock obligation. Auth confirms active
non-suspended Moderator/Admin eligibility; Problem/Quiz confirms nondeleted Pending and claimed-undecided
counts. The independent review and human acceptance are recorded below, separately from runtime readiness. See the permanent
[program decisions](../notification/decisions.md) and [contracts](../contracts/notification/README.md).

## Alternatives

- Problem-owned fanout/recipient discovery: would move Notification responsibility and add an Auth dependency
  to Problem; not selected or approved.
- Notification role projection: needs authoritative role lifecycle/backfill/correction events not present in
  M1-06; incomplete identity events are not sufficient.
- Browser-only/lazy digest: misses offline moderators and does not establish the required scheduled recipient
  effect. Requires product change rather than silent substitution.

## Consequences and gates

Architecture acceptance and exact r2 contract owner decisions are complete. This ADR alone does not authorize
server implementation, schema execution or activation. Actual owning implementations and all applicable runtime
security/schema/capacity readiness must pass before affected adapters activate. Foundation and
Inbox/Realtime/moderation-fact work can proceed without the directory server; deterministic ports/doubles do
not invent wire contracts. The approved email-recipient method remains in a separate proto/service contract so
this decision does not block its otherwise reviewed native integration.

Require tests for authorized/wrong-service access, eligible roles/suspension, immutable complete pagination,
lost-response recovery, expiry/cutoff, no PII and bounded load that preserves Auth capacity. Separate managed
security/capacity and normal implementation/staging gates remain. No formal GitHub review or runtime acceptance
is implied by architecture acceptance.


## Acceptance — 2026-12-08

Independent technical architecture review: **ChatGPT**, independent cross-tool reviewer, reported **PASS**
for `ac49e47d13bb2d7e094f019df9e9f6e60cbf1270` at this file, identical at Foundation
`a5cd7e9c5a83526af7e838f72e525d7073c6c4f9`. Reviewed Proposed source SHA256:
`1d445132c3ab1046826a5816c81f8ed4aeec68fd482f0c7105329345e9ac2cda`.
The review checked Accepted ADR0007 and both r2 contracts and reported no blocking architecture finding.
This identifies the actual supplied reviewer, not a formal GitHub reviewer or Codex self-review.

Separately, the Orchestrator reviewed and explicitly human-accepted this decision and, acting as accountable
Auth and Platform/security owner, approved the exact directory-r2 contract. Problem/Quiz owner approval covers
counts-r2. [Actual review and human acceptance record](https://github.com/nvawntien/astracode/pull/104#issuecomment-7511844810);
[exact owner decisions](https://github.com/nvawntien/astracode/pull/104#issuecomment-7511774502).
The accepted-copy hash is recorded in the existing ledger; metadata/owner-status/acceptance text changed,
reviewed service boundaries and snapshot direction did not. Numbering was rechecked against develop/main
and committed PR84/89/92 refs: no competing0015. No merge, provisioning, runtime readiness or activation
acceptance is supplied. Auth email/Contest contracts remain separately gated.
