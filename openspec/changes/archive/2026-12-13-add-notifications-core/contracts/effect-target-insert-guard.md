# Unpromoted effect-target INSERT correction

Source-only response to [the focused finding](https://github.com/nvawntien/astracode/pull/95#issuecomment-7594037192)
at Foundation `49c510288c2febb0ce2744d32c7ace3dd31f5ef2`. The actual Orchestrator
[allocates repair00003](https://github.com/nvawntien/astracode/pull/95#issuecomment-7594474350),
shifting only unpromoted Coordination/Delivery reservations to00004/00005. Active
schema2 remains unchanged; source/catalog/pin preparation requires focused review.
Released migrations remain unchanged: 00001 SHA256
`e8129b378aadc48d6f7e960ad646d4e5526033ea14884967b167941337d0ea4a`,
00002 SHA256 `c724c3e7ef0a3df34e23d6f3a5c6ce37cc4b23ba3c7dbf8f062eedbac49d534e`.

The candidate schedules the existing exact-one assertion on reverse INSERT as well
as UPDATE/DELETE. A private guard row is written before every affected receipt,
inbox, delivery and alias mutation. Keys are target UUIDs, with old/new keys sorted
within rebinding operations. This serializes changes to a target without requiring
global cross-table UUID uniqueness. The guard does not require an existing receipt
or target; deferred valid writes remain valid. Multirow operations can still
deadlock and must roll back normally; no deadlock bypass or automatic retry is added.

A real guard UPDATE is necessary: under READ COMMITTED, the waiter validates the
winning committed state; under an older REPEATABLE READ/Serializable snapshot,
the conflicting UPSERT must fail with serialization failure. An advisory lock or
`ON CONFLICT DO NOTHING` alone would not establish this MVCC write conflict.
Guard keys persist after target deletion. Historical receipts are revalidated
while all four affected relations are locked against writes; preexisting ambiguity
aborts the candidate migration rather than silently repairing data.

The guard table and definer trigger function must have the same owning identity.
The helper has a pinned search path, explicitly qualified persistent objects and
no dynamic SQL. PUBLIC receives no table/helper privileges. Runtime roles must
receive no direct SELECT/INSERT/UPDATE/DELETE/TRUNCATE on the guard table and no
direct helper EXECUTE; legitimate triggers use the owner's minimal guard access.
The existing unqualified binding helper and receipt trigger receive pinned trusted
search paths. No runtime DDL is introduced. Candidate downgrade deliberately refuses;
future allocated migration and recovery policy require separate owning review.

## Required fixture enrollment

No supervisor, grant file, active catalog/version/fingerprint, release receipt or
task checkbox is changed by this package. Before execution, the fixture owner must
register the exact source/candidate hash and these three non-skipping selectors:

- `TestFoundationEffectTargetInsertCandidate`
- `TestFoundationEffectTargetInsertConcurrencyCandidate`
- `TestFoundationEffectTargetGuardPermissionsCandidate`

The existing owning package is
`./internal/adapter/outbound/persistence/postgres`. Existing fixture source/marker,
loopback port, credentials and authorization checks are retained. Add the explicit
`NOTIFICATION_EFFECT_TARGET_CANDIDATE_ALLOW=1` enrollment only for the reviewed
isolated campaign; ordinary unit runs intentionally SKIP these groups. The fixture
must apply frozen 00001/00002 followed by the candidate through its authorized
migrator before tests, and exclude the guard table from blanket runtime grants.
In particular, current `fixture-roles.sql` grants SELECT on all existing tables:
the separately reviewed enrollment must revoke that SELECT on the guard table.
The concurrency monitor uses only the existing fixture owner's connection and
`pg_blocking_pids`; it does not alter host settings or open another database.

Cases cover both sequential ambiguity orders, alias-only late INSERT, all valid
receipt/target/alias orders permitted by existing immediate foreign keys, and valid
same-UUID/different-recipient reuse. Twelve race histories cover both winners,
initially absent/existing guard rows, READ COMMITTED and stale REPEATABLE READ/
Serializable snapshots. Parents are committed first so FK waits cannot masquerade
as the intended guard wait; tests observe the actual blocking PID and join the
contender before returning connections. Runtime permission/owner/search-path checks
are separate. Sequential tests can also expose the original semantic defect on
the frozen baseline in a separately authorized negative-control fixture; no such
execution is claimed here.

The explicit baseline selector is
`TestFoundationEffectTargetBaselineAmbiguityReproduction`. It additionally requires
`NOTIFICATION_EFFECT_TARGET_BASELINE_ALLOW=1`, existing owning fixture enrollment,
the actual `notification_app` runtime role, applied schema2 and absence of the
repair guard before any mutation. It commits both synthetic insertion histories
and asserts exactly two matching target origins. Its output is explicitly
`BUG_REPRODUCTION`; a successful selector proves the defect, not repaired behavior.
It prints no UUIDs or row contents and deliberately leaves the ambiguous rows.

Before cleanup, the separately enrolled owner must run the staged candidate through
Goose against that dirty baseline and require SQLSTATE23514. The migration must
roll back atomically: schema/ledger remain2, the new private guard relation/helper
are absent, existing functions/triggers retain their baseline definitions, and
both synthetic ambiguous histories remain available for inspection. The Go
reproduction test performs no DDL or migration execution.
Only after recording the real rejection/rollback result may the owner clean up
the disposable baseline and begin a fresh repaired stage using the three repaired
selectors above. Candidate installation alone does not establish historical-data
rejection. Exact enrollment, source pins, resource budgets and independent cleanup
remain the fixture owner's separately reviewed obligations; this note authorizes
no invocation or extra fixture. Neither stage has executed here.

Actual checks for this source package are gofmt parsing, whitespace, unchanged
released hashes and file-scope inspection only. Hosted Go compilation, real SQL,
least-privilege/concurrency acceptance, allocated migration promotion and focused
independent review remain pending. No SQL, local Go build, fixture or resource run
was executed to prepare this candidate.

## December 11 source promotion and actual local SQL

The unchanged candidate is promoted as owning `00003_effect_target_insert_guard.sql`
at79833d00, with expected schema3. Its original header and hash remain unchanged for
provenance; the active allocation is repair00003, Coordination00004, Delivery00005.
Actual baseline/repaired/concurrency/permission/startup SQL and promoted Foundation
results are recorded in progress.md. Baseline rejection and refused Down preserve
complete schema/data/ledger snapshots. Old schema2 down/reapply evidence remains
historical; migration3 requires compatible forward recovery. Managed grants/release
binding and protected lifecycle acceptance remain separate, explicitly unverified.
