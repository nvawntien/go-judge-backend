Follows: ADR-0017

## Why

The owner requires usable on-demand S2 during the final sprint. Session timing and custom guest delivery currently block ordinary operation.

## What Changes

- Supersede S2 time windows, off-time, scheduled shutdown and per-session startup authorization.
- Keep GitHub Actions CI/image publication and move application CD to minimal Argo CD, preserving the existing release branches and exact tested images.
- Defer dedicated Azure S3 until features and production are complete.
- Hand Notification integration/tooling to Codex1 while preserving branches, reviews and unfinished work.

## Capabilities

### Modified Capabilities
- `environment-delivery`: on-demand operation, GitOps deployment, immutable promotion and lightweight operational acceptance.

## Impact

Scope: deployment workflows, existing Azure/Kubernetes configuration, deployment runbooks and agent instructions. No service behavior, API/event/gateway contract, production release, infrastructure replacement or database reset. Historical evidence and accepted ADRs remain intact. ADR-0017 is authored directly; these artifacts scope the implementation, not permission to write the ADR.
