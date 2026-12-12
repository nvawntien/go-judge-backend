## Context

Behavior-preserving shared SMTP refactor prerequisite with independent Auth policy.

Reviewed packet edc70e5 is the historical program proposal; this child is now concrete and exclusively owns no added behavioral delta. Read the permanent [supported architecture](../../../docs/architecture/notification/design.md), [shared actor policy](../../../docs/architecture/notification/authorization.md), [persistence/native contracts](../../../docs/architecture/notification/persistence.md) and [program ledger](../../../docs/architecture/notification/program.md).

## Goals / Non-Goals

Accountable role: Central Auth/shared-transport owner. Prerequisites: none beyond its own Gate 1 and separately authorized Apply. One owner updates this child tasks/progress; shared hotspots require Foundation/central coordination. No named members, new event schemas, owner database access, Contest server, deployment or email activation.

## Decisions

**S01 — Extract generic protocol port/mechanics without Notification policy.** Own `pkg/mailtransport; Auth mail adapter`. Acceptance: Auth verification/reset adapter API/templates/links/policies retained; Notification remains separate; no new service.

**S02 — Bound dial/TLS/I/O/cancellation/cleanup.** Own `pkg/mailtransport tests/adapters`. Acceptance: Certificate verification, minimum caller/socket deadlines, cancel-close and joined cleanup; no global Auth-policy change.

**S03 — Classify positive DATA and QUIT/uncertainty separately.** Own `pkg/mailtransport protocol evidence`. Acceptance: Accepted DATA survives QUIT failure for Notification classification; dropped final reply indeterminate; no raw sensitive errors.

**S04 — Prove Auth adapter regression compatibility.** Own `Auth outbound mail tests and owning usecase regressions`. Acceptance: Existing verification/reset suites plus controlled transcripts pass; any observable Auth policy change needs separate approved scope.

**S05 — Publish refactor evidence and normal lifecycle gates.** Own `own docs/progress/PR`. Acceptance: pkg/Auth tests/race/vet/full/CI and owner review; controlled staging Auth mail verification before archive; no managed email/resources authorized now.

No duplicate authorization or offset implementation; reuse Foundation ports/policy/frontier. Approved native generation happens in Foundation tooling or the first affected child adapter task after exact owner review, never first at final integration. Unapproved wire adapters stay blocked, deterministic ports/doubles enable unaffected work.

## Generic transport and service-owned adapter boundary

The `pkg/mailtransport` package implements one synchronous SMTP attempt with caller-supplied context,
validated relay configuration and an in-memory envelope/message. The implemented API is
`Send(context.Context, Config, Envelope, []byte) Result`, with `Result{Outcome, Err, QuitErr}`. Outcome represents accepted final DATA, known transient non-acceptance, known permanent non-acceptance,
or indeterminate execution; cleanup/QUIT status is separately represented. It must never return raw recipient,
message, credentials or server response text in telemetry. The package has no templates, token links, Auth or
Notification policy, persistence, scheduler, retry controller or shared worker pool. Credentials/config remain
separate caller-owned instances. This is a NON-BREAKING internal refactor, not a new service or SMTP vendor.

Auth's existing `outbound.MailProvider` two methods remain unchanged. The Auth adapter retains both HTML
templates, verification fragment/reset query link generation, sender/message validation, SMTP config validation,
admission/abuse policy and public response behavior. It renders the message and delegates only protocol work.
Preserve its current observable error mapping including successful DATA followed by failed QUIT: Auth still
returns the relevant failure; Notification can separately observe accepted DATA and avoid an automatic resend.
Any exception needs a separately reviewed Auth behavior change. Notification delivery policy and caller-owned
claims/recovery remain D01–D06, not this package.

## Protocol evidence and bounds

Use a caller context and the smaller of caller deadline and configured SMTP timeout; bound dial, TLS handshake,
read, write and cleanup. Cancellation closes the active connection and joins cleanup so callers do not release
execution ownership while work might remain. Verify certificates and hostname; preserve the existing `none`,
`starttls`, `tls` configuration validation and release-mode encryption/authentication rules. Do not add fallback
that weakens TLS or permit insecure credentials. No runtime resources or credentials are provisioned here.

Positive final DATA response establishes relay acceptance even if QUIT later fails; relay handoff is not mailbox
delivery. Definitive transient/permanent SMTP rejection is distinguished only with reliable protocol evidence;
a lost final DATA reply or started execution without authoritative outcome is indeterminate. No automatic retry
is introduced. Preserve sanitized outcome/cleanup categories while avoiding SMTP raw diagnostics in telemetry.
Auth adapters retain their legacy observable error path without discarding the generic acceptance evidence.

## Source and regression boundaries

Before extraction, `smtp_provider.go` combined rendering/validation and protocol execution, including a socket
deadline and final DATA/QUIT handling. Source `9f7949bc8fd82912cf1c864f305d1cd5f8243f5d` now delegates
protocol execution to `pkg/mailtransport`; its earlier caller/configured deadline supervises the raw connection
through TLS cleanup, and cancellation supervision is joined. Recorded established-connection deadline and
TLS/DATA/QUIT tests cover these improvements; they are not assumptions about the previous adapter.
`outbound/mail.go` defines the two Auth-facing methods. Registration, resend, forgot/reset and `auth_abuse.go`
own admission, token and enumeration behavior; keep those boundaries intact. See existing provider/config/usecase
tests and controlled loopback SMTP transcripts; no production mailbox or managed credentials are needed.

## Risks / Trade-offs

Remote/security approval and resource windows may delay affected adapters/activation. Do not invent wire fields, interpret skipped tests as evidence or claim live server readiness from doubles. Scope is 5–15 session tasks and one owner; split again before Apply if its actual work exceeds the workflow size.

## Migration Plan

This refactor requires no database migration, new runtime configuration or public route. Foundation migration
bytes, interfaces and other child files remain untouched. Release the Auth image through the existing immutable
release mechanism after the integration and protected review gates below; no separate SMTP deployment exists.

## Lifecycle and gates

Own independent Gate 1 before Apply, independent cross-tool/human Gate 2 and exact-head checks before merge to develop. Merge alone is not completion. Normal approved staging validation, explicit official archive authorization and postmerge CI remain required; managed activation has separate owner gates. Shared SMTP retains its own Auth owner review, controlled staging and archive; GOV-01 does not waive these obligations. See [per-child lifecycle](../../../docs/architecture/notification/program.md#lifecycle-and-governance). No merge/staging/archive is authorized in this checkpoint.

## S05 evidence and integration boundary

The verified implementation is `9f7949bc8fd82912cf1c864f305d1cd5f8243f5d`; receipt checkpoint
`dd652e6907fb9364e6d9ed4db9cce2decacab2bf` changes no transport/Auth source or tests. Its recorded
Go 1.25.8 pkg/Auth race and vet, repository quick/full, controlled transcripts and rendered-message results
remain applicable. [Actual commands/log hashes](https://github.com/nvawntien/astracode/pull/102#issuecomment-7511256672)
and [receipt-head checks](https://github.com/nvawntien/astracode/actions/runs/48022779170) distinguish
executed verification from pending acceptance. Original S01–S04 receipts remain historical evidence. The actual independent ChatGPT and accountable
Auth-owner reviews returned REQUEST CHANGES for SMTP-R01/R02; S03/S04 current acceptance pointers and
checkboxes were pending corrected-source verification/re-review until the actual0290bc checkpoint below restored them. S01/S02 acceptance is preserved; S05 is now pre-merge complete only.

A new read-only Claude Code cross-tool review was attempted against an isolated exact-source snapshot.
The CLI failed authentication before reviewing (`OAuth session expired and could not be refreshed`);
no cross-tool verdict or approval is inferred from that attempt. The separately supplied ChatGPT review is
independent source inspection, not Claude Code or a formal GitHub review; the initial Auth implementation REQUEST CHANGES was subsequently superseded by the genuine33b29c
Auth-owner PASS recorded in the actual pre-merge checkpoint below.
Prior Gate 1 and Auth-owner Apply approval remain valid and are not requests to repeat proposal review.

At develop `55d867396df0a3d3a1d5d6f961d7ed1f860d9214`, Foundation PR #95 is still unmerged.
The PR #102 develop comparison inherits Foundation; read-only merge-tree inspection finds a conflict in
`.github/workflows/ci.yml`. Do not fix this by importing unmerged Foundation, stripping shared program files,
rewriting history or merging inherited work through this PR. The integration prerequisite is the normal
reviewed Foundation merge. Then update this existing branch from verified develop without force-push,
resolve only reviewed integration conflicts with the Foundation/Platform owner, inspect the resulting scoped
SMTP diff, compare mail source/test hashes and rerun checks affected by changed build/runtime inputs.
An integration source change needs independent re-review; metadata-only follow-ups may cite the covered
ancestor under the existing lifecycle schema but still require exact-head CI and last-push approval.

The current develop rules require one eligible approval, last-push approval, resolved review threads and
required technical checks. No formal approval exists at this checkpoint. Obtain genuine cross-tool PASS,
Auth-owner implementation acceptance and human Gate 2; keep this PR draft while those/integration gates
remain open. A separate explicit protected-merge authorization is required. Following merge, verify develop
CI and the published immutable release before requesting the bounded staging operation below.

## Consolidated controlled staging acceptance request

This is a proposed execution envelope, not an execution grant or new delivery pipeline. After the preceding
gates, submit one request binding the merged source SHA, admitted Auth OCI digest, version-aware full release
manifest/bundle digest, predecessor rollback digest, protected workflow revision, named executor and approved
session. Use the existing protected staging delivery workflow and native permits; no direct kubectl/SSH
rollout, new relay/service, policy change or production credentials are part of this change.

- Bound the requested session to 30 minutes including cleanup, with existing delivery jobs capped at their
  15-minute workflow limit; no automatic rerun. The owner must approve actual compute/spending/off-time and
  the target environment before any startup. Stop rather than extend a failed/expired window.
- Use the existing Auth workload, at most one admitted replica (existing requests 50m CPU/64Mi memory,
  limits 1 CPU/512Mi), unchanged least-privilege credentials and migration/launch guards. Pin the actual
  integrated manifest; do not override its topology, limits, release inventory or other service images.
- Before admission, deployment/security owners confirm certificate-verified TLS/STARTTLS, existing scoped
  Auth sender/relay configuration and controlled synthetic recipient allowlist. No real users, production
  recipients or Notification credentials. If a controlled relay/recipient facility is unavailable, record
  staging blocked; do not provision a substitute under this request.
- Use two synthetic accounts and at most six application-generated email attempts. Exercise registration,
  verification, resend admission, forgot/reset, accepted and rejected token-purpose/reuse cases, then login
  with the reset credential. Check subjects, rendered links and successful token consumption through the
  existing API; keep tokens/messages/passwords only in the approved private ephemeral fixture, never CI logs.
- Correlate each requested attempt with controlled relay observation: one physical send, final DATA outcome
  and separate QUIT evidence. A positive DATA followed by failed QUIT must preserve Auth's error behavior;
  transient/permanent rejection and lost-final-reply exercises require a separately admitted controlled
  transcript facility in the same plan. If absent, retain the local exact-source evidence and mark those
  staged cases unexecuted, never claim mailbox delivery or provider failure coverage from unit tests.
- Check existing protected health/smoke paths and unchanged Auth/Problem/Submission/Judge journeys, admission
  suppression and bounded timeout/cancellation. Notification workers/routes/SSE/SMTP/reminders remain off.
  Collect only sanitized categories, counts, durations and immutable release/run references.
- On any failure, close tester admission and stop new requests; do not automatically resend accepted or
  indeterminate attempts. Preserve sanitized diagnostics. Roll back through the existing protected mechanism
  to the frozen compatible predecessor after checking history compatibility; no Goose Down or data deletion.
- Cleanup verifies no in-flight attempts, removes only the approved synthetic fixture state by the owning
  procedure, closes admission, restores enable flags and the approved power state, and independently checks
  cleanup. Record actual elapsed time/resource observations and omissions; rollback/cleanup failure blocks
  acceptance and requires owner intervention, not an unbounded retry.

The Orchestrator explicitly resolved task/lifecycle ordering: S05 is pre-merge implementation/evidence
completion after all S01–S04 criteria, SMTP-R01/R02 independent re-review, required regression/race/vet/quick/full
and exact-head checks, genuine independent technical PASS and Auth-owner implementation acceptance.
Gate2/protected merge/staging/archive/postmerge remain separate mandatory lifecycle receipts, unchanged.
[Actual reviews and bounded accounting decision](https://github.com/nvawntien/astracode/pull/102#issuecomment-7521629813).

After actual successful staging, request official archive authorization. This change keeps `skip_specs: true`:
archive through the official OpenSpec mechanism without inventing a behavioral delta; repair moved relative
links and verify permanent validators resolve the archive. Update the S05 checkbox and namespaced receipt
atomically only once its actual pre-merge acceptance above passes; never infer lifecycle completion from it. Preserve genuine
postmerge/archive CI, issue closure and Email Delivery dependency evidence in the existing lifecycle records.

## Email Delivery transport handoff

The implemented package accepts service-owned `Config`, `Envelope` and message bytes and executes exactly
one attempt. `Accepted` means positive final DATA; inspect `QuitErr` separately without changing acceptance.
`TransientNotAccepted`/`PermanentNotAccepted` require explicit protocol rejection; missing reliable outcome,
including a lost final DATA response, is `Indeterminate`. Configuration errors are returned before dial;
callers must prevalidate configuration and must not reinterpret a conservative outcome as retry evidence.
`Err`/`QuitErr` can contain raw server data and must not be logged or persisted unsanitized. Auth now
returns fixed delivery/QUIT failure errors without wrapping the private transport cause; public business
code/message and the non-nil QUIT-failure behavior remain unchanged. Notification must keep its own
sanitization boundary when integrating the generic result.

Notification owns recipient/template policy, durable eligibility/claim fencing, attempt history, bounded retry
budgets and independent inbox effects. It must not automatically resend accepted or indeterminate delivery;
relay acceptance is not mailbox delivery. Those are D01–D06 obligations, not package behavior or completed
SMTP runtime acceptance. The package interface can be reviewed now; Email Delivery Apply remains gated by
its own Gate 1/authorization, applicable Foundation/SMTP lifecycle and external security/capacity readiness.


## Focused implementation corrections SMTP-R01/R02

The independent ChatGPT review of source `9f7949bc8fd82912cf1c864f305d1cd5f8243f5d` and the
accountable Auth owner's implementation review both returned REQUEST CHANGES. All other demonstrated
compatibility/deadline/ownership areas remain supported; previous Gate1/Apply approval is preserved.

R01: generic results retain private protocol evidence, but Auth's mail adapter returns fixed safe errors for
transport and QUIT failure, with no raw cause field or Unwrap path. No global logger, response mapper,
Auth use case, template, link, admission policy or public error response is redesigned. Synthetic greeting,
DATA and post-acceptance QUIT replies contain token/credential/address/body markers. Tests run both mail
methods and the existing AppError/HandleError/UnifiedLogger path, require actual error logs and unchanged
500/business code/message, reject marker leakage and require the QUIT case to prove accepted DATA.

R02: `smtp.NewClient` errors now use the existing protocol-rejection classifier. Controlled 421/554 greeting
transcripts prove transient/permanent non-acceptance respectively; unexpected, malformed or lost greeting
stays indeterminate. The fixture checks connection closure without subsequent commands; no retry is added.

Corrected-source tests/race/vet and independent/Auth-owner re-review must pass before S03/S04 acceptance
is restored. Hosted CI runs the actual package/Auth tests while the shared host remains held. Historical9f
quick/full and protocol results are retained, not relabeled as verification of modified source.


## S05 actual pre-merge acceptance checkpoint

Implementation source0290bc72c8969a57631e15a8022594a31ec3ceaa passed exact-head hosted CI22 jobs
with3 intentional skips, including literal Go1.25.8 make test-quick and make test. Owned transport/Auth
source/tests remain byte-identical to independently technically and Auth-owner accepted33b29c. Actual
commands/log SHA256 and limitations are [recorded in PR102](https://github.com/nvawntien/astracode/pull/102#issuecomment-7523544033).
S03/S04 acceptance is restored and S05 pre-merge evidence is complete under the approved interpretation;
checkboxes and namespaced receipts update together. Historical REQUEST_CHANGES and failed job remain.
This does not self-approve Gate2 or satisfy Foundation integration, eligible human/last-push approval,
protected merge, controlled staging, official archive/postmerge or Email Delivery's Archived dependency.
