# progress.md — add-contest-reminder-client

## Verified state
- The approved NON-BREAKING r2 proto is byte-identical to the promoted source in PR110. The two generated Go files match the original pinned generation receipts.
- Current-develop source adoption uses the permanent native checker. `scripts/notification/check-contracts.sh` passed descriptor validation, pinned byte comparison for all approved sets, lifecycle/contract suites and event/archive checks.
- Go 1.25.8 `go -C pkg test ./pb/contest/v1` and strict OpenSpec validation passed.

## Last session
- E01 adopted only the existing proto, generated pair and namespaced receipts from 76cbbab9, 0ffc3519 and ca48fc68. The current registry identifies the exact source and retained checks. No new generation workflow or REST/event contract was added.

## Broken or unverified
- E01–E06 remain open. Client mapping, Contest owning authority and verified transport, owning Delivery00005 persistence, actual deadlines and remote/staging evidence require their own verification.

## Next action
- Reuse the generated package in the existing Reminder client work. Coordinate compatible adoption through [Issue109](https://github.com/nvawntien/astracode/issues/109#issuecomment-7654737545) and preserve existing #110 evidence.
