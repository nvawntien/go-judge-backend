# progress.md — add-learning-roadmaps

## Verified state
- Codex1 recovered enrollment9ce7babc through5636acf8 and merged actual develop03443e64 throughce82f8cd. Accepted Reading,188/189, R01–R04 and Practice source remain intact. Only initial schema, workspace/verification enrollment and this change record differ from develop.
- Task2.1 source implementation is complete. Official services/learning/migrations/00001_initial_schema.sql is byte-identical to the accepted guarded candidate: SHA2561e5edc33802a8f23107079cbe4c5ecfa3227d887edd88e993d0c18a5fd72ebb2. No Practice/completion schema is folded into version1.
- Actual PostgreSQL15.6 and official Goose3.30.0 PASS: official00001 Up/repeat-Up in both disposable databases; empty Down/reapply; retained-data Down refusal with byte-identical before/after dump and unchanged latest ledger1/true. Fresh command python3 /tmp/codex1-learning-numbered-check.py reuses the existing fixture runner and exact numbered bytes; log /tmp/codex1-learning-numbered-check.log. The temporary wrapper adds bounded resource flags and guarded-chain checks; no repository testing framework added.
- Same execution: GOTOOLCHAIN=go1.25.8 GOWORK=off go test -race -count=1 -v ./... PASS without skips, including TestLearningPostgres transaction/concurrency/rollback/cancellation/isolation, entitlement-expiry and excessive-grant refusal, actual HTTP authoring/Library/Continue, and TestReadingProcessCandidateFixture real mTLS/revocation/restart. PostgreSQL/Redis fixtures removed; docker name-filter readback empty. Existing test names/fixture comments retain candidate provenance; ledger execution uses the identical official file.

## Last session
- Root workspace, scripts/verify.sh module list and existing CI Go matrix each enroll services/learning exactly once. Shared one-row CI enrollment was coordinated in issue135/7644713847; no publication/GitOps/Platform change.
- Earlier full verification on74fc5daa failed TestSMTPAdapter/parent_SIGKILL with ESRCH; original log /tmp/codex1-learning-recovered-full.log retained. Synchronized the already accepted merged Codex9 correction196 through current develop rather than altering SMTP or rerunning the failing source unchanged.
- Initial temporary guarded-check invocation had a wrapper quoting error after successful empty-chain tests, before guard assertion. Corrected only the temporary SQL expression; preserved /tmp/codex1-learning-numbered-check-attempt1.log. Subsequent complete guarded/process run passed as above.
- Prior accepted188 credit/transaction evidence and189 content acceptance remain valid for their reviewed scope. This increment neither enables nor verifies Practice/Outbox/Quiz recovery/Contest/Email.

## Broken or unverified
- Exact-head designated review and applicable hosted CI must pass before authorized develop merge. Full current-develop GOTOOLCHAIN=go1.25.8 NODE_OPTIONS=--no-experimental-webstorage make test PASS: Go/vet/race including enrolled Learning, tooling/contracts, frontend tests and production build, Compose, strict39/39. Log /tmp/codex1-learning-current-develop-full.log. SOURCE READY is distinct from MERGED/STAGED/DEMO VERIFIED.
- Tasks2.2 and2.3 remain open: Practice evidence/recovery/credit publication, gateway/native deployment and actual staging browser journey are not established here.
- Codex2 must enroll owning learning_db in the existing migration package/bootstrap, provision non-owning restricted runtime grants, publish the existing image and bind gateway/TLS/Auth Redis before activation. LEARNING_SCHEMA_VERSION=1 after the official chain. No startup DDL or destructive rollback.

## Next action
- Focused review of the numbered-file/enrollment successor only; preserve accepted PostgreSQL adapter, transaction/Reading implementation. Merge after exact-head PASS and required CI/current-develop compatibility.
- Return exact adoption commit to Codex4 and consolidated deployment handoff to Codex2 in existing issues135/94. Reading Library/Follow/Continue deploys independently of shared Outbox, Practice, Quiz recovery, Contest and Email.

## Notes for reviewer
- Existing accepted NewServer and separate loopback health executable are reused. Runtime verifies schema/version/columns/grants and Redis before serving verified-mTLS gateway requests. Initial rollback preserves retained data and withdraws routes/stops the process if no schema-compatible previous image exists; never run Down against retained data.
