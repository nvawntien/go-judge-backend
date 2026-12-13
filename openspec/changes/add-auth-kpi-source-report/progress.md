# progress.md — add-auth-kpi-source-report

## Verified state
- Original query/domain/command source PASS at efe3988e retained byte-for-byte. Current successor merges develop cc07b9a0 conflict-free; no business source, migration, configuration or Membership change.
- Actual make test PASS: Go unit/vet/race,912 frontend tests/47files,typecheck/build,contracts/lifecycle,Compose,strict OpenSpec36/36. Log kpi-cli-current-full.log. Host Node25 webstorage flag only;CI Node22 unchanged.
- Actual owning PostgreSQL query PASS/no skips:12 subtests,Goose00001/00002,strict fixture identity,real aggregate counts. Existing-account preservation/repeat up/retained-data downgrade guard PASS.
- Actual December command smoke PASS using existing config/strict auth_db connector on same disposable server:1 retained account creation/1 first qualifying checkout;observed_retained_records and all three unsupported metrics explicitly unavailable. Runtime sessions enforced read-only for cloned database. Original fixture and downgrade guard preserved;container removed/label absence verified.

## Last session
- Added case-only29lines to existing authorized Auth fixture selector after SQL assertions:clone own migrated synthetic data into strict auth_db identity,set read-only sessions,invoke existing CLI,assert aggregate JSON. No additional server,framework,provider,default suite,CI or relaxed schema checks.
- Query cases retain exact month boundaries,previous-month first checkout/current repurchase,first current checkout,admin grants/revokes,active extension,expired/equal expiry,invalid entitlement,cancellation and sanitized DB failure.
- Logs kpi-cli-real-postgres.log and fixture tmp-email/astracode-postgres.7rHr0XBz. No external/live/production DB or credentials used. No private values emitted.

## Broken or unverified
- Successor fixture/CLI smoke and current-develop integration require focused exact-head review and hosted CI. Original query PASS remains scoped;no formal GitHub approval fabricated.
- Complete Dashboard,verified signup history,D7,MAU and MAU-filtered conversion remain unavailable pending genuine owning activity coverage. No managed deployment claimed.

## Next action
- Publish fixture/CLI-only successor and obtain independent delta review/green exact-head CI,then merge through existing authorized workflow. Preserve retained-source JSON contract.
