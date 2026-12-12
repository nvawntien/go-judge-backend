# Community current-review lookup

NON-BREAKING internal addition for tasks 1.3/1.4/1.5, based on develop merge
bc1c685a (PR131). `postgres.NewCommunityReviewLookup(*sql.DB)` implements the
existing `community.ReviewLookup`; supply the owning Problem primary pool.
No registration, active migration, runtime DDL or new authority is introduced.

One parameterized joined query by canonical nonzero review UUID reads the current
review binding, canonical author/track/deletion and public subject. Frozen Problem
dataset/reference identities must match their exact typed revision and owner;
Quiz validator must match its typed revision. Problem subject is canonical positive
int64 decimal; Quiz subject is `quizzes.id`, never internal `review_contents.id`.
Missing witnesses/inconsistent typed or ownership bindings fail unavailable.
Missing, noncurrent, superseded or deleted reviews fail existing Problem not-found.
Supported tracks are returned to the existing application's TrackAccess and DSA
containment checks; this adapter supplies no user permission or auth boolean.

The lookup returns no statements, testcase locations/content, solution source,
Quiz answers, decision reasons/comments or aggregate counts. The existing owning
review UoW must recheck bindings under its locks before any mutation. The query
reads the immutable reviewed revision, not an inferred mutable draft revision.
It requires the unpromoted PR114 9eb664ed contracts 00004/00005 and their referenced
owning schema; schema promotion remains separate. No PR114 artifacts are imported.

Calls have a two-second maximum context budget, preserve earlier caller deadlines,
and check cancellation after I/O and before success. Invalid UUIDs fail invalid;
SQL/scan/corruption errors return sanitized `reviewlifecycle.ErrUnavailable`.

`TestCommunityReviewLookupPostgres` reuses the existing opt-in fixture gate:
`ASTRACODE_REVIEW_LIFECYCLE_SQL=1` and explicit unprivileged port in
`ASTRACODE_REVIEW_LIFECYCLE_TEST_PGPORT`. It requires loopback `review_lifecycle_test`,
user `problem_fixture`, and database comment
`AstraCode disposable review lifecycle fixture`. The parent preinstalls released
00001/2 plus candidates 00004/5/6/7. Tests use the existing fixture advisory lock,
seed only their own synthetic rows, execute no DDL and bypass no triggers. Synthetic
admission/precheck bytes prove no real external authority. Tests cover both typed
subjects, frozen identities, replacement current cycles, deletion and absence.

From `services/problem`, Go1.25.8 can build the existing-style static runner:

```
CGO_ENABLED=0 GOTOOLCHAIN=go1.25.8 go test -c -ldflags='-s -w' \
  -o /tmp/community-review-lookup.test ./internal/adapter/outbound/persistence/postgres
```

Executed inside the existing marked container with
`-test.run '^TestCommunityReviewLookupPostgres$' -test.v -test.count=1`.
Actual TestCommunityReviewLookupPostgres PASS0.05s: both Problem/Quiz typed subjects, frozen inputs, current-cycle replacement, deletion and absence. PG15.6 fixture elapsed5s with official Goose3.30.0; container absence verified. Synthetic admission/precheck witnesses establish no live external authority. Problem module tests/vet and focused lookup race PASS, independent scoped Codex peer review PASS. Final root make test PASS (627website tests/build,16strict OpenSpec) after the dependency-install repair and owning worktree move to home; no gate was weakened. SQLmock tests use the workspace's existing Auth sqlmock requirement; shared go.mod stays unchanged.
