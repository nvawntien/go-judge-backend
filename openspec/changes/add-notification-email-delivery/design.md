## Context

Implement the email vertical slice against the reviewed Foundation and permanent contracts.

Reviewed packet edc70e5 is the historical program proposal; this child is now concrete and exclusively owns NC-05, NC-07. Read the permanent [supported architecture](../../../docs/architecture/notification/design.md), [shared actor policy](../../../docs/architecture/notification/authorization.md), [persistence/native contracts](../../../docs/architecture/notification/persistence.md) and [program ledger](../../../docs/architecture/notification/program.md).

## Goals / Non-Goals

Accountable role: Central delivery owner. Prerequisites: foundation, smtp. One owner updates this child tasks/progress; shared hotspots require Foundation/central coordination. No named members, new event schemas, owner database access, Contest server, deployment or email activation.

## Decisions

**D01 — Freeze and generate approved eligible-email native client first.** Own `proto/auth/v1/notification_recipient.proto; generated client; outbound/auth/email_recipient*.go`. Acceptance: Auth native/security review before generation; separate from the independently Accepted moderator-directory decision; immutable generation manifest/diff and current/ineligible/timeout doubles.

**D02 — Implement durable claims/outcomes and independent channel history.** Own `usecase/delivery; postgres/delivery*.go`. Acceptance: Atomic claim/fence/intent, acceptance/indeterminate tombstones and crash recovery; no lease-only takeover.

**D03 — Implement bounded single-launch SMTP controller.** Own `outbound/mail; cmd/smtp-attempt`. Acceptance: Accepted DATA/failed QUIT, lost final reply, cancellation/kill/reap/paused stale sender; no unmanaged credential-bearing bypass.

**D04 — Implement only proven-safe retry and recipient refresh.** Own `usecase/delivery; auth/mail adapters`. Acceptance: Reliable transient non-acceptance only; new eligible address/claim/grant within budgets; no automatic resend after accepted/indeterminate.

**D05 — Verify physical fencing/privacy/isolation under approved fixtures.** Own `own delivery/process/SMTP/SQL tests`. Acceptance: Native doubles first; actual controlled transcripts and SQL/process proof with resource approval; no addresses/body/raw errors in telemetry.

**D06 — Publish disabled-mode acceptance and readiness ledger.** Own `own docs/progress/PR`. Acceptance: CI + Auth regression; security/quota/reserved Auth capacity/managed acceptance remain pending until real evidence, never inferred from mocks.

No duplicate authorization or offset implementation; reuse Foundation ports/policy/frontier. Approved native generation happens in Foundation tooling or the first affected child adapter task after exact owner review, never first at final integration. Unapproved wire adapters stay blocked, deterministic ports/doubles enable unaffected work.

## Risks / Trade-offs

Remote/security approval and resource windows may delay affected adapters/activation. Do not invent wire fields, interpret skipped tests as evidence or claim live server readiness from doubles. Scope is 5–15 session tasks and one owner; split again before Apply if its actual work exceeds the workflow size.

## Migration Plan

Future only: additive owning Goose versions centrally allocated, flags off and no runtime DDL. Reuse the merged Foundation harness and contract manifest; do not renumber its initial migration or edit another slice files.

## Lifecycle and gates

Own independent Gate 1 before Apply, independent cross-tool/human Gate 2 and exact-head checks before merge to develop. Merge alone is not completion. Normal approved staging validation, explicit official archive authorization and postmerge CI remain required; managed activation has separate owner gates. GOV-01 explicitly approves M1-10 joint staged-evidence/dependency timing; it waives no staging, review, CI, external evidence, archive or activation requirement. See [per-child lifecycle](../../../docs/architecture/notification/program.md#lifecycle-and-governance). No merge/staging/archive is authorized in this checkpoint.


## Implementation-ready sequence and frozen handoff

This remains Propose only. D01–D06 require this child's genuine Gate1/Apply and the actual Archived
Foundation and SMTP dependencies; standing member DEV-READY authority is not Email Delivery permission.
The reviewed transport source is [33b29c](https://github.com/nvawntien/astracode/blob/33b29c87855804b17c108e20369b29692afbf445/pkg/mailtransport/smtp.go),
with independent technical and accountable Auth-owner PASS. PR102 lifecycle is still pending: this reference
is an interface handoff, not permission to consume unarchived SMTP or send email.

| Task / prerequisite | Concrete implementation boundary | Required evidence |
|---|---|---|
| D01 / own Gate1 plus archived dependencies | Map the approved private Auth response into existing EmailRecipientResolver.ResolveCurrent; canonical UUID, complete oneof, valid current eligible address, unavailable/ineligible distinguished without account disclosure | Exact native owner/security approval, pinned generation/regeneration and eligible/ineligible/malformed/deadline/identity doubles; no unapproved generation |
| D02 / D01 | Implement existing DeliveryStore Claim/RenewCAS/StoreDecisionCAS/BeginLaunchCAS/RecordOutcomeCAS/RecoverPrimary/ScheduleKnownSafeRetry; one durable fence and intent with uniqueness/evidence in an owning transaction | Two claimants, stale CAS, unknown commit, primary recovery, atomic attempt/evidence and independent inbox history; no SMTP inside SQL transaction |
| D03 / D02 | Implement existing MailTransport.SendBounded and owning smtp-attempt process adapter; generic transport Send returns Outcome, Err and QuitErr | One physical launch, earlier context/config/grant bound, accepted DATA surviving QUIT, lost final reply, cancellation/kill/reap and paused stale sender |
| D04 / D02–D03 | Retry only durable transient non-acceptance within eligibility/attempt/deadline budgets; resolve current address again and obtain a fresh permission when required | Permanent/accepted/indeterminate never auto-resend; uncertain predecessor or stale fence cannot allocate a replacement |
| D05 / D01–D04 | Register actual owning SQL/process/transcript tests in the existing harness after source exists | Separately authorized isolated fixtures and actual physical-fence proof; doubles do not establish that a stale sender cannot transmit |
| D06 / D05 | Publish exact-source checks and disabled-mode acceptance with real pending owner gates | Own review/CI/lifecycle receipts; no mailbox, relay quota, reserved Auth capacity or managed-readiness claim from unit tests |

Config, templates and credentials stay service-owned; Auth's MailProvider and policies are untouched here.
TransientMessage is memory only. Generic Result errors may contain private server data: convert to controlled
categories before logging/persistence and never store addresses, bodies, token links or raw replies. Positive
DATA means relay acceptance, not mailbox receipt; a later QUIT failure cannot authorize another send.
A killed/expired claim is not proof of non-acceptance. Preserve indeterminate tombstones and primary recovery.

No new event types, notification kinds, recipients, channel policy, public mail endpoint or shared retry pool
are introduced. Recipient lookup runs only in the authenticated background path. Managed execution stays off
until physical sender fencing, security, deadlines, remote owner and Auth-capacity isolation are actually proven.

### Exact native review boundary

The existing `docs/architecture/contracts/notification/proto/auth/v1/notification_recipient.proto` is a candidate,
not an implemented server or approved client. Auth and Platform/security must approve its exact hash, eligibility,
private method identity/admission/deadline/error/privacy contract before D01 generation. Approved directory r2
and Accepted ADR0015 do not approve this distinct email contract. Do not copy or redesign the directory service.

### Verification and lifecycle

Current proposal checks: strict OpenSpec; permanent contract/lifecycle validation; example/descriptor and
immutable-boundary checks; whitespace/scope. Future Apply checks use Go1.25.8 service/package tests and race/vet,
actual registered SQL/process/transcript cases, repository quick/full and exact-head CI. Future test names and
selectors must reference committed tests, never a Foundation-probe substitute. Central resource fixtures need
their applicable authorization; member-machine standing policy is not a Central shared-host resource grant.
No implementation package or test is claimed present merely because its planned path appears above.
