# R09 — NULL and target-binding reproductions

The v1 SELECT snippets are prepared reproductions, not a separate execution against v1. Corrected schema2
pgx cases passed in the newly authorized run at df327d26828dee69b9206d44ab3bd3ea1ae5343c; see
[actual measured receipt](owning-sql-corrected.json). Actual pgx tests are
[the owning SQL suite](../../../../../services/notification/internal/adapter/outbound/persistence/postgres/invariants_test.go).
The unchanged00001 migration preserves the original source/history. Goose00002 supplies the correction;
startup requires schema2. Goose annotation validation and Go compilation do not prove PostgreSQL execution.

## Three-valued CHECK

Given otherwise valid attempt IDs, delivery/recipient/channel and captured starts_at:

```sql
-- v1: UNKNOWN OR FALSE yields UNKNOWN, and CHECK accepts UNKNOWN.
SELECT ((NULL::text='granted' AND true)
     OR (NULL::text IS DISTINCT FROM 'granted' AND false));
-- v1 launch CHECK similarly permits UNKNOWN with no authoritative decision.
SELECT false OR (NULL::text='granted' AND true AND true);
-- Corrected constraints require the entire CASE expression IS TRUE.
```

`null_decision_full_grant` inserts decision/revision NULL with all grant fields populated;
`null_decision_launch` inserts all authorization fields NULL and a launch timestamp. Both must fail23514.
`deferred_authorized_at`, `denied_full_grant`, each missing GRANTED field and launch exactly at not_after
must fail. Valid unresolved, deferred, ineligible, closed-no-grant and GRANTED records remain representable.
No-grant certificates stay in the decision row; NOT_STARTED is an outcome of an existing grant (ADR0014).

## Native outcome and origin binding

| Loophole / input | Corrected database obligation | Prepared test |
|---|---|---|
| Outcome authorization NULL bypasses MATCH SIMPLE FK | NOT NULL + full attempt/channel/decision revision/authorization FK | null_grant, no_grant_null_outcome |
| Nonmatching grant or decision revision | Exact authoritative composite FK; NULL-safe grant CHECK on parent | different_grant, wrong_revision, no_grant_assessment |
| Wrong channel or outcome channel | Existing channel outcome CHECK + exact attempt/channel FK | wrong_channel; existing schema channel cases |
| Attempt uses another captured deadline | FK binds captured starts_at to delivery's exact start | attempt_start_bound_to_delivery |
| In-app commit without its actual winning attempt | Inbox requires grant/attempt when delivery-origin; deferred outcome FK to that exact inbox/attempt/channel/grant | valid_deferred_pair, missing_inbox, wrong_winner, no_grant_inbox |
| Fact receipt points at any other recipient-owned inbox | Final receipt trigger verifies same source/fact/recipient/in_app and fact-origin; reciprocal inbox FK includes target UUID | unrelated_fact, wrong_channel |
| Receipt points at a digest-origin inbox | Exactly matching fact-origin or reminder alias/delivery, never a digest target | digest_as_fact_target |
| Receipt points at unrelated channel obligation | Matching source/fact/recipient/channel alias and delivery required | unrelated_delivery, valid_deferred_alias |
| Target/alias removed after initial insert | Deferred reverse checks revalidate final persisted relationships | deleted_inbox, deleted_alias; existing orphan-effect case |

The tests force deferred constraints before rollback, assert PostgreSQL23502/23503/23514 rather than permission
errors, and include positive transaction orderings. Runtime-role tests exercise normal grants; owner-role tests
isolate structural enforcement from restricted DML permissions. Every case uses an isolated transaction and
definite rollback. Feature owners retain fencing, transaction ordering, launch/commit deadline proof and
channel-specific recovery implementation. These SQL constraints are not complete runtime protocol proof.
