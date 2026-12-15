---
change: add-content-tracks
gate: 1
round: 3
status: approved
reviewed_commit: cc6b7858038268dcf0e8ee9497e82e8d33c94c56
reviewed_base: a395294d89933c96354ab38512609b1d08178a39
---

# Independent Gate 1 Round 3 approval

The Orchestrator supplied the independent technical verdict **PASS** and accepted it, authorizing implementation within the reviewed M1-03 scope subject to task 1.1 prerequisites. All G1-01–G1-07 are resolved at the specification level, with no outstanding P1/P2. Exact reviewed-head CI and OpenSpec passed. This records supplied independent approval, not author self-review.

G1-01: all-role premium Run/Submit denial and secondary-data invariant. G1-02: DSA-only storage fence, mandatory drain/stop/server-first ordering and rollback. G1-03: uniform premium NotFound reads. G1-04: verified role claims/session semantics. G1-05: complete affected contracts, cookie/Bearer and wire/runtime compatibility. G1-06: authorization/visibility and premium denial before conflict comparison. G1-07: inspection-only premium fixture UI in both visibility states. Prior review records preserve finding history.

## Task 1.1 prerequisite evidence

- Fetched origin: develop remains a395294; preserve feature branch/worktree/PR #87. M0-04/M1-01/M1-02 archived; Accepted ADR-0007 merged via #86.
- PR #84 is draft at 491862d485803f103529bf4b34abf0067f9fdbce; #88 draft at 692b939829afabf0bf9dc53f8c6893378d4b3e6c; #89 draft at b96d7e666935faf0cdae1ac8713464e29af34e7b. No unapproved code imported or other worktree edited.
- M1-13 handoff inspected: preserve separate owning schema versions and Submission wiring/outbox boundaries; M1-03 changes only ProblemVersion, not SubmissionVersion or its migrations. Refresh overlaps before final verification.
- M1-04 handoff reconciled with Orchestrator-approved design: retain every temporary guard/CHECK until verified TrackAccess on primary/secondary/derived paths, no permissive gap, no rule-6 waiver. No new content path or entitlement runtime introduced. This confirms M1-03's handoff, not M1-04 runtime readiness.
- `GOTOOLCHAIN=go1.25.8 make test-quick` passed on the clean approved baseline; `openspec validate add-content-tracks --strict` passed.
- Toolchain established: libprotoc 36.1 (generated header v7.36.1), protoc-gen-go v1.36.11, protoc-gen-go-grpc 1.6.2. Run from root: `protoc -I . --go_out=<output> --go_opt=module=go-judge-system --go-grpc_out=<output> --go-grpc_opt=module=go-judge-system proto/problem/v1/problem.proto`. Two independent temporary outputs matched byte-for-byte. Current source regenerated without semantic changes; only existing v7.34.1 compiler header differs. No guessed Wire command.

Implementation may proceed. Independent Gate 2, exact-head checks and separate merge authorization remain required; no deployment/archive authorized.
