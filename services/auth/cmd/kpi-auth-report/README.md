# Auth KPI source report

Run from `services/auth` with an authorized existing Auth database configuration:

```sh
go run ./cmd/kpi-auth-report --config-dir ./config --month 2026-12
```

The command uses existing `DATABASE_*` configuration and exact Auth schema startup
verification. It executes one aggregate SELECT under a two-second/earlier caller
deadline, with one database connection. It creates no schema, server, mail sender,
Redis client or background process. No new environment variables, migrations,
gateway routes, feature flags, service registration or deployment changes.

Output contains the UTC month start, exclusive cutoff (current instant for the
current month), retained account creation count, and first qualifying successful
mock-checkout count. The first qualifying checkout is selected across all retained
audit history before month filtering. A checkout with unexpired prior premium is
an extension and is excluded; administrative grants/revokes are excluded. Later
qualifying purchases by the same user cannot count again. No identities,
mailboxes, credentials or audit payloads are returned or logged by this command.

Coverage is explicitly `observed_retained_records`. Deleted accounts and history
before the membership audit existed cannot be reconstructed here. Account creation
is not first verification. The all-user checkout count is not an MAU-filtered
conversion numerator. Verified registrations, D7 retention and premium conversion
have `available:false`, a reason and **no numeric value**. Failures produce no
report, rather than fabricated zero counts. Empty existing sources legitimately
produce zero observed counts; they do not prove complete historical coverage.

Product conventions for later aggregation (Issue158): UTC buckets, account-created
signup cohorts, meaningful activity exactly on calendar day7, and first confirmed
mock checkout excluding grants/extensions/revokes. The approved source inventory
remains `docs/architecture/contracts/events/analytics.md`; this increment adds no
event, cross-service SQL or synchronous service dependency.

Smoke: on an authorized synthetic Auth fixture with migration00002 applied,
request the current month; confirm the interval is UTC, source counts match its
retained records, and activity-dependent values are unavailable. Repeat the command
and confirm unchanged counts. A prior-month first qualifying checkout followed by
a current-month repurchase must not add another first checkout. A failed database
connection must exit nonzero without JSON or sensitive diagnostics. No live or
production database operation is authorized by this README.
