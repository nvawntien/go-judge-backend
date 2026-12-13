# progress.md — add-contests

## Verified state
- Bounded shared ARCH04/07 correction: codex5/shared-architecture-enrollment, isolated from actual developcff795df792ef5da509bf35c2fad01ccd2144cb0. Owner explicitly transferred only these shared files and authorized one separate shared PR; ownership notice94/7651782207.
- Shared logger/metrics allowlists add exactly notification-service, learning-service, contest-service. Serialized log identities and gathered metric service labels verified; arbitrary/empty/case/whitespace inputs still become unknown. Existing privacy/redaction/bounded-cardinality regressions remain unchanged and pass.
- Contest enrolled in existing go.work, scripts/verify.sh GO_MODULES and existing CI Go matrix. Learning/Notification/worker/benchmark enrollment retained. Dedicated Contest SQL workflow, go.work.sum, module manifests and migrations unchanged; no dependency upgrades.
- Actual go list -m confirms all nine workspace modules including Contest. Existing YAML parsed; matrix/verifier/workspace assertions confirm Contest plus Learning/Notification. bash -n and git diff --check PASS.
- Baseline make test-quick PASS. Final full NODE_OPTIONS=--no-experimental-webstorage GOTOOLCHAIN=go1.25.8 make test PASS: enrolled Go unit/vet/race including Contest,915frontend tests/48files,production build,contracts/Compose and strict OpenSpec40/40. Logs codex5-shared-{baseline,full}.log. No failed run silently retried.
- Focused Go1.25.8 logger/metrics baseline+race+vet PASS; Contest workspace go list/test/vet PASS. Parent reviewed/integrated two disjoint worker commits: identity3a44e02b (from4696bc78), enrollment4a087064 (from49266b6f).

## Last session
- Implemented only owner-authorized task3.10 shared source; review/hosted/merge portions remain open. No broader architecture checker, native registration, gateway change, infrastructure or activation.
- Core116 remains MERGEDcff795df. Protected PR16326a2eefa/R03PASS-CLOSED, PR180d75de4dc and Management0c4b9f9c untouched. This shared branch does not import those feature candidates.
- New strict-reference directive is being inspected separately against real Auth/Problem; no claim that shared enrollment proves Contest architecture conformance. Actual develop has no pkg/handler directory; reusable HTTP helpers are in pkg/response/handle.go. No replacement framework is invented.

## Broken or unverified
- Shared correction needs genuine exact-head independent review, successful required hosted CI and compatible integration before merge. Local tests are not source/architecture acceptance.
- PR206a0c7b51f remains separate and unchanged: current-head designated disposition and compatible owning adoption needed. Its process_linux_test.go SHAcb73603f differs from historical Contest scheduler pins6dacc2dd; exception/adoption must preserve evidence, never silently repin. Separate handoff94/7651812825. No Outbox change in this branch.
- Contest Management still needs owning native Problem reservations, official schema/grants, gateway/deployment and authorized Admin input. No staging/demo acceptance or participation/rating/priority activation is claimed. Codex2 retains Platform/cloud/GitOps; broader Codex1/8 ownership is not transferred.

## Next action
- Publish the explicitly authorized focused shared PR and request exact-head ChatGPT review; merge only with actual PASS+required green CI+compatibility. Supply accepted shared commit to Codex3/4 and consume normal develop into existing PR163.
- Complete owner-requested Auth/Problem reference comparison and concrete necessary Contest refactors through existing PR163; preserve accepted behavior/statement/migration evidence and report justified exceptions. Then verify focused/full/hosted and request final exact-head architecture review.
