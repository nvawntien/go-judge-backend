# Foundation implementation verification

Approved Foundation-only proposal: `a354bac37ce7df7d97c6add5e12407d38d73b90a`.
Develop: `0855e6bb8cf66af1484294952048c0170c427dc7`.
Verified implementation source: `b67b4c102454e74628715ee74a60874becea0eda`.
This later task/evidence recording changeset does not need to know its own SHA. No Gate 2 is self-approved.

## Executed acceptance by task

| Task | Actual evidence |
|---|---|
| F01 | Go1.25.8 quick/full explicitly run services/notification; default-disabled tests; hosted Go checks (services/notification) successful |
| F02 | Real owning SQL at 1d3f8835b0936c28ca100489fd1b678a68f7d393: schema, restricted role/DDL/ledger denials, first-read protection, version mismatch, constraints and Goose up/down/up. Current DB/harness file hashes equal that tested source; owning-sql.json retains proof |
| F03 | TestSharedActorPolicy, TestTicketClaimsAndTransitions, TestIngressEvidenceRequired, TestGatewayExpiryAndProvenance; real hosted Envoy test_notification_verified_expiry_transport plus existing route/auth/Submission regressions. Platform-owner approval recorded separately, no new Notification route |
| F04 | TestAcceptedInventory, TestExactIdentitiesAndOptionalCompatibility, TestRoutingAndRawBytes, TestPartitionFrontier, TestFrontierBoundAndConcurrentCompletion; real SQL atomicity/duplicate/rollback subcases; permanent 206 tests |
| F05 | Reviewed unchanged REST r1 SHA84ee04e2ae59453a812d07790d13dc55fb8aa18552fc03c37c6899c5cc1f8340; shared Go hash manifest; exact protoc/plugins; deterministic temporary self-owned generator/compile probe and no-diff check; unapproved external set generation rejected |
| F06 | make test-notification-unit SLICE=inbox, moderation and realtime all execute with race detector and no external servers |
| F07 | Guard rejects missing authorization without starting resources; one authorized real fixture, source marker/least-privilege role, race-enabled owning tests and cleanup. Optional dispatcher registered; no unauthorized automatic SQL execution |
| F08 | TestNoWorkersUnderDefaultFlags; permanent hosted contract job/local quick/full; 55 lifecycle tests including repository-shaped official archive, relative-link/shared-REST resolution, atomic child records and source-vs-receipt commits. Proposal-only guard excluded |
| F09 | Candidate checks/CI below pass; publication/base helper validates lifecycle/pins, ancestor ready_commit and actual hosted checks of publication-containing base; no publication or lifecycle receipt fabricated |

## Commands and results

At the verified implementation source:

- `GOTOOLCHAIN=go1.25.8 make test-quick`: PASS, including permanent Notification checks.
- `GOTOOLCHAIN=go1.25.8 make test`: PASS, including module test/vet/race, 627 website tests/build,
  Compose and strict OpenSpec. Existing lint/scalar-rule/long-requirement notices remain non-failing.
- `(cd services/notification && GOWORK=off GOTOOLCHAIN=go1.25.8 go test -race ./...)`: PASS.
- `GOTOOLCHAIN=go1.25.8 make test-notification-unit SLICE=inbox`: PASS; repeat for moderation/realtime: PASS.
- `make test-notification-contracts` (also run by quick/full): locked tooling, 40 API examples/14 cases,
  four proto/six RPC descriptors, frozen interfaces, 55 synthetic/lifecycle/repository tests, **206 permanent
  event tests**, isolated event archive test **1/1**, deterministic temporary native codegen/compile: PASS.
- `openspec validate --all --strict --no-interactive`: **21/21 PASS** through quick/full.
- `/tmp/m110-foundation-tools/actionlint .github/workflows/ci.yml`: PASS.
- `bash -n` on all changed shell scripts: PASS. `envoy/generate.py --check`, route parity and
  `envoy/tests/notification_exp.py`: PASS, including 14 lexical Lua cases.
- Documentation links/anchors and whitespace/scope: PASS before task-recording commit; rerun on that tree.

Exact source hosted [CI](https://github.com/nvawntien/astracode/actions/runs/47670613810) and
[OpenSpec](https://github.com/nvawntien/astracode/actions/runs/47670613853): **21 successful jobs, three intentional
skips** (release-evidence on PR, two S3-only verification jobs). Both report the exact source SHA above.
The additional Go module and contract job account for the two new successes relative to the proposal.
The actual onboarding CI predicate was also checked read-only against successful real check runs.

## Actual owning SQL window

Command, immutable source hashes, limits and cleanup are in owning-sql.json. One local PostgreSQL15.6 container,
1CPU/512MiB/300s cap, tmpfs only. TestFoundationSchemaInvariants and TestFoundationVersionMismatch passed,
including concurrent duplicate effects and rolled-back failed writes; migration up/down/up passed and container
removal verified. No second local SQL window ran. Ordinary module runs skip these resource-gated tests; those
skips are not counted as SQL acceptance. Existing hosted PostgreSQL suites cover their own services, not a
fictional additional Notification SQL run.

## Tooling failures, exclusions and remaining gates

Initial Goose source installation failed because v3.30.0 requires Go1.26; extracting the pinned OCI image
also failed because the local image export lacked layer blobs. No database fixture had started. The resolved
installer uses the official v3.30.0 release binary, checksum verified against the release checksums; repository
Go stays1.25.8. No migration/tool version was weakened. A shell URL-globbing error during an auxiliary read-only
CI lookup was corrected; the actual predicate then passed.

No external Auth/Problem/Contest wire set generated. Synthetic generator output existed only under temporary
directories and is not a runtime interface. No actual active change was archived: official archive testing ran
only in temporary source copies. No managed deployment, SMTP, producer/RPC integration, physical sender/commit
proof or cloud test was run or inferred. Local Node25 vs hosted Node22 remains disclosed.

F-READY remains unpublished, with ready/merge/archive/staging/publication receipts null. Independent Gate2,
merge, authorized normal staging, actual archive and post-merge checks remain required. ADR0015, external
native/detail/security/certificate/relay/remote readiness gates remain pending. All 43 non-Foundation tasks stay
unchecked; no member was assigned and no other child Apply occurred.
