Implements: F-21 | Addresses: NFR-R04, D05–D09, S01–S03 | Follows: ADR-0005, ADR-0007, ADR-0009, ADR-0011, ADR-0014

## Why

Behavior-preserving shared SMTP refactor prerequisite with independent Auth policy.

## What Changes

- Extract generic protocol port/mechanics without Notification policy.
- Bound dial/TLS/I/O/cancellation/cleanup.
- Classify positive DATA and QUIT/uncertainty separately.
- Prove Auth adapter regression compatibility.
- Publish refactor evidence and normal lifecycle gates.

Owner role: Central Auth/shared-transport owner. No named assignment. All S01–S05 pre-merge implementation tasks are complete with matching actual source-specific receipts; historical corrections/reviews remain preserved. Formal Gate2, protected merge, controlled staging, separate archive and postmerge are still pending. Independent technical Gate 1 PASS and accountable Auth-owner Apply approval are recorded. Implementation review and lifecycle acceptance remain separate gates.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. Structural foundation/refactor only; `skip_specs: true` is explicit. No new user behavior or public feature is enabled.

## Impact

NON-BREAKING internal Go extraction: existing Auth MailProvider, public behavior, accepted events/ADRs and Submission SSE remain unchanged. No Notification wire contract changes. See the permanent [program/ownership ledger](../../../docs/architecture/notification/program.md), [contracts](../../../docs/architecture/contracts/notification/README.md) and [onboarding](../../../docs/architecture/notification/onboarding.md). No runtime files or migrations are implemented by this proposal.

## Proposal branch and review boundary

The Orchestrator authorized this proposal-only branch from immutable DEV-READY `ba3a36e152b8cfcfe0026142f94ea280f544c0fb` because develop lacks the Notification program and validators. Review this change's delta against that base; the develop-targeting draft PR inherits unmerged Foundation and is not a proposal-only develop diff. The Orchestrator extended this exception to isolated S01–S04 source Apply and supplied the accountable Auth-owner approval. It does not approve inherited Foundation work or waive normal dependencies and lifecycle.
