# Dormant immutable storage candidate verification

Authority: actual Orchestrator LCQ-D03/D05/D07/D08/D09 approval against packet b981faf2, PR114 comment7592075248. Task6.2 covers this partial storage boundary. Candidate filenames reserve no migration versions.

## Executed static verification

- `00004_review_lifecycle.sql` SHA256 `806fb0e59a87cd878623540eba7958be954ceb47820dbd2cd6128d7ff0715e89`.
- `00004_review_lifecycle_acceptance.sql` SHA256 `279e6435a679c5b3274d22fbf670a366df2ea36d52ecb7d32e5fe668387dc88e`.
- Temporary development-only `pglast 8.9`: `parse_sql` accepts15 candidate statements and22 acceptance-script statements; `parse_plpgsql` accepts every PL/pgSQL function and DO body. No repository dependency added.
- `openspec validate add-community-submission-lifecycle --strict --no-interactive`: PASS.
- `git diff --check`: PASS.
- All12 dynamically executed negative SQL command strings also parse independently. Strict repository OpenSpec16/16 PASS.
- Internal Codex peer check found no additional NULL/composite-FK/trigger defect. This is not cross-tool review or Gate2.

## Prepared actual SQL tests — NOT EXECUTED

`00004_review_lifecycle_acceptance.sql` requires a separately authorized isolated loopback `review_lifecycle_test` database, exact `problem_fixture` identity, released Problem00001/00002 and this candidate. It refuses concurrent fixture use. Run with `psql -X -v ON_ERROR_STOP=1` only after resource-owner authorization of exact source/environment. All fixtures roll back. No prior fixture authorization is consumed or transferred.

Prepared checks cover NULL/duplicate/multidimensional/shifted/Unicode-noncanonical/oversized Quiz payloads; typed revision ownership; immutable UPDATE/DELETE/TRUNCATE (requiring trigger SQLSTATE P0001 rather than unrelated FK/privilege rejection); author identity and terminal soft-delete retention; preserved original payload and Unicode trimming. Parsing does not execute these tests.

## Remaining gates

No database, runtime grants, migration or physical concurrency test ran. Catalog/trigger behavior and non-owner bypass denial need real SQL/runtime-role acceptance. Dataset checksum and source hash truth require owning application/executor validation, beyond shape constraints.

Problem author/track matching is insert-time only. Existing/concurrent legacy mutation can invalidate it until complete writer cutover/serialization is accepted. This candidate creates no backfill, review/admission/precheck/command/decision/reservation tables, public pointers, public API or authoritative count query. It establishes no complete lifecycle coverage. Released migrations/pins and the queue constructor remain untouched. External Auth/Submission/Judge/TrackAccess acceptance, full transaction/writer work, cross-tool/human review, actual SQL/security/capacity and activation remain open. Counts remains UNAVAILABLE.
