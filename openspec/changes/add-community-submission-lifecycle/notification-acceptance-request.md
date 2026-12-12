# One consolidated Problem Notification SQL/private acceptance request

**PROPOSED; no execution, operator or resource grant.** Source is
`40e90f9efd9ed4ac227a22025a919c122caa3865`; exact implementation, test, candidate,
released migration and module hashes are in `notification-acceptance-manifest.json`.
This request is limited to Notification producer/Counts/detail prerequisites.
It is not full Problem/Quiz/Outbox delivery, trusted eligibility acceptance,
authoritative production Counts or a release decision.

## Accountable control and eligibility

Codex2 assigns one operator and the exact shared controller adoption. Codex9 owns
the SINGLE shared prefetch/image verifier; Codex6 reviews only the new operation
and source correction. Reuse that reviewed mechanism and bounded independent
postflight; create no competing supervisor/verifier. The current controller's
frozen Auth/Notification enrollment is not permission to run a new Problem slice.
Before execution it must explicitly enroll this manifest/source and its commands,
record the adopted controller/verifier hashes, and pass hosted preflight-only
validation. A conditional approval must name those exact bytes, the actual
operator, hosted environment and one invocation. No local protected-host work. Queue this Phase3 dependency after central preparation is eligible; do not interrupt Foundation/Inbox/Realtime delivery or Phase1 Platform work.

No old Coordination, Directory, Email, Outbox or Contest grant is transferable.
No invocation, branch enrollment, fixture, pull, lock or port reservation has
started here. Preparation failure must retain diagnostics and stop; no automatic
retry, replacement, second dispatch, budget increase or checksum relaxation.

## Exact preparation and resource envelope

- GitHub-hosted isolated linux/amd64 job; clean exact source; Go1.25.8. Shared
  prefetch must verify official Goose3.30.0 executable SHA256
  `cce6e6371670f0654adc0ece407b81a22e53ba51e24e17a80ff7a0e25cda8548`,
  exactly43765920 bytes, and PostgreSQL OCI digest
  `sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec`,
  linux/amd64 config ID
  `sha256:555a3df232f5944f0ba21fe76ed49c731e34fd8510325d0c4cb41d3c965685fe`.
  These are existing shared pins, not an alternate download/verifier. Any mismatch
  blocks before fixture startup. Shared prefetch downloads/pull are separately
  bounded by that reviewed preparation step, never an in-window fallback.
- Precompile the owning postgres and grpc test binaries from the exact source
  with Go1.25.8 during ordinary hosted preparation; verify source/input hashes
  before and after compilation. No generator or container build. After the
  controlled window starts, dependency/network downloads remain disabled.
- ONE PostgreSQL15.6 instance,1CPU,512MiB RAM, Docker memory-swap512MiB,
 256MiB data tmpfs, no host data volume, privileged mode, restart or remote DB.
  Loopback ephemeral port only. Server settings: `max_connections=24`, `shared_buffers=32MB`,
  `work_mem=1MB`, `max_wal_size=64MB`, `min_wal_size=32MB`,
  `checkpoint_timeout=30s`; retain
  fsync/synchronous_commit durability defaults. Test/Goose children1CPU/512MiB/zero swap;
  actual kernel limits must be verified, not inferred from flags.
- At most300 seconds from startup through independent cleanup; reserve30 seconds
  for cleanup and refuse new phases once the reserve begins. One startup and one
  finite test matrix. Named owned network/container/process markers and an
  exclusive coordination lock prevent overlap. Do not touch M0-14 resources.

## Owning fixture setup and ordered commands

Both databases exist only inside that one owned disposable PostgreSQL instance.
The controlled operator creates a non-superuser `problem_fixture` owner with the
synthetic fixture password used by the checked-in test binders, plus
`review_lifecycle_runtime` as NOLOGIN/NOSUPERUSER/NOCREATEDB/NOCREATEROLE/
NOREPLICATION/NOBYPASSRLS, without any migration-owner membership or escalation.
Allow only the fixture owner to SET ROLE to this runtime test role. Revoke PUBLIC
schema CREATE; retain no persistent credentials, environment files or host volume.
Candidate fixture DDL is not a promoted service migration.

1. Create `review_digest_test`, owned by `problem_fixture`. It must contain no
   released-service tables or Goose ledger: the17 existing snapshot SQL tests
   intentionally permit only their exact request/clock/item fixtures and install
   their pinned00003 candidate themselves. The supervisor marks/validates its
   ownership; the test binder pins loopback/database/user and rejects other tables.
   With `ASTRACODE_REVIEW_DIGEST_SQL=1` and the exact
   `ASTRACODE_REVIEW_DIGEST_TEST_PGPORT`, run the compiled postgres binary with
   `-test.run '^TestReviewDigest.*SQL$' -test.v -test.count=1 -test.timeout=90s`.
   All17 exact names in the manifest must PASS without skips.
2. Create `review_lifecycle_test`, owned by `problem_fixture`, with database comment
   **AstraCode disposable review lifecycle fixture**. Use official Goose3.30.0 for
   released Problem00001/00002, preserving their hashes/ledger; then install the
   exact unpromoted candidate schemas00004,00005,00006,00007 with
   `psql -X -v ON_ERROR_STOP=1` from the pinned PG image. Copy only the
   manifest-hashed SQL inputs into that owned container’s temporary directory
   (no host bind volume), verify their hashes, and retain relative paths for psql
   `\ir` drivers. Candidate filenames allocate no real version.
   Run00004_review_lifecycle_acceptance.sql and00005_review_transactions_acceptance.sql
   once. Both scripts roll their test rows back; expected constraint/trigger
   rejection is checked by exact SQLSTATE, not any arbitrary failure.
3. On that fresh lifecycle fixture, run00007_review_legacy_acceptance.sql and
   00007_review_legacy_privilege_acceptance.sql once with the same psql safety
   options. Positive setup/backfill commits only inside this owned test DB.
   The privilege script requires the actual restricted role and exact owner-guard
   failure, not an unrelated missing-table permission. No owner capability may
   be granted to that runtime role, including NOINHERIT/SET ROLE escalation.
4. For each of the fixed eight00007 negative cases, deliberately recreate ONLY
   this marked owned lifecycle database, reapply the same released/candidate
   inputs and positive setup, then run00007_review_legacy_rejection_cases.sql
   once with its exact `legacy_case` and `-v VERBOSITY=verbose`. Cases: bad-author, null-visibility,
   mismatched-owner, changed-snapshot, changed-package, invalid-package-version,
   published-became-hidden, nonpositive-problem-id. Require
   `LEGACY_REJECTION_SETUP_COMPLETE` plus SQLSTATE P0001 and the exact parsed primary error message bound
   per case in manifest.expected_legacy_rejections. Require a nonzero exit and
   the setup marker before that error; no substring or generic-exit acceptance. Setup failure, a generic nonzero exit or
   UNEXPECTED_LEGACY_BACKFILL_SUCCESS is failure. These finite planned scenario
   resets are not retries after a failed campaign; no PG replacement occurs.
5. Recreate that marked lifecycle DB once more with the same schema/role/comment
   inputs. With `ASTRACODE_REVIEW_LIFECYCLE_SQL=1` and exact
   `ASTRACODE_REVIEW_LIFECYCLE_TEST_PGPORT`, run the compiled postgres binary with
   `-test.run '^TestReviewLifecycleSQLProducerConformance$' -test.v -test.count=1
   -test.timeout=90s`. Require all seven parents/eleven leaves: atomic commit and
   stable replay; same-command concurrency; changed binding; ignored-error
   rollback; pass/Pending ordering and second-write rollback; four composed
   decision category cases; audited Counts across precheck/Pending/claim/decision.
   Its real SQL uses synthetic admission/precheck witnesses, explicitly NOT
   accepted external authority or success-capable production coverage.
6. Run the compiled grpc binary with
   `ASTRACODE_REVIEW_DIGEST_PRIVATE_CONFORMANCE=1` and
   `-test.run '^TestReviewDigestPrivateServerConformance$' -test.v -test.count=1
   -test.timeout=30s`. Require the actual selected certificate/workload identity cases and
   unassigned-method rejection, with no skips. This selected fixture does not
   exercise transport admission saturation or transport cancellation. Existing
   direct-call admission/deadline/cancellation unit evidence remains separate;
   actual transport admission/cancellation and complete private-server security
   acceptance remain outstanding gates. This TLS-over-bufconn fixture does not prove an
   activated private listener, deployed identity/network policy or capacity.

There are exactly ten planned lifecycle database creations (initial, eight
negative scenarios, one producer/Counts fixture) and one digest database,
sequentially inside the single capped PG instance. Recreate/drop only after
proving that database's exact marker/owner and that prior test processes have
exited. No cross-service SQL, Kafka, SMTP, Judge sandbox, managed migration or
public/production operation is in this request.

## Evidence and cleanup required for acceptance

Record exact source/controller/verifier/manifests/tool/image/binary hashes, actual
start/end, one invocation, selected tests and every real PASS/SKIP/FAIL. Preserve
sanitized setup/expected-negative/Goose/test diagnostics; never upload database
contents, credentials, private text, testcase material or raw query arguments.
Retain the ordinary CI skip history; this run must not relabel skipped tests.

Terminate/reap all owned test/Goose children, stop/remove the owned PG/network,
verify the ephemeral port is closed, and independently verify process identity,
bounded descendant census, cgroup/container absence and lock release using the
reviewed shared postflight. Container absence alone is not process cleanup.
Uncertain inspection, missing evidence or incomplete cleanup is failure. After
failure retain available sanitized diagnostics, stop and request a new actual
decision if another operation is necessary; never retry automatically.

Success accepts only this actual candidate SQL/component conformance. It does
not establish real Auth/Submission/TrackAccess/Judge authority, complete writer
fleet cutover, actual broker effects, deployed private security, physical
capacity, complete Counts, formal Gate2, merge, staging, archive or activation.
The public Counts constructor remains unavailable. Source/control review and
this exact actual resource grant remain prerequisites, not inferred approval.
