# M1-03 read-only cutover inventory gate

This is an owning-service export and offline prerequisite check, not a deployment
controller or history repair tool. It does not authorize managed operations.
Only the separately authorized release owner executes the established cutover.

## Procedure before activation

1. Before maintenance, each service owner reviews its original content/import
   records and backups. DSA backfill, a currently DSA Problem row, staff identity,
   or an old writer ignoring supplied track **does not prove provenance**. Review
   all Problem identities, including soft-deleted records, and every historical
   `(problem_id, title_sha256)` association in Submission. Changed historical
   titles need their own evidence; matching a current title is insufficient.
   Unavailable or ambiguous provenance is a blocker, not permission to infer DSA.
2. Follow the existing closed-ingress/drain/stop cutover in the
   [change design](../../openspec/changes/archive/2026-12-15-add-content-tracks/design.md#migration-plan-and-runtime-compatibility).
   Freeze authoring/imports and drain Submission/Attempt/result/outbox work using
   the existing release procedure. Stop old Problem servers; do not start strict
   consumers against old servers. Apply the owning Problem migration. Keep all
   writers stopped until the inventory gate and the remaining cutover checks
   pass. Separate snapshots are consistent only at this quiescent boundary.
3. Export **separately** using each owner's existing read-only database access.
   The following are command templates, not permission to access production.
   `PGSERVICE` names refer to separately provisioned owner access; do not put
   credentials in command arguments, logs or the repository. Use private local
   evidence files (`umask 077`). Neither connection accesses the other database.

   ```bash
   umask 077
   PGSERVICE=problem_inventory psql -XqAt -v ON_ERROR_STOP=1 -f scripts/content-track-inventory/problem.sql > problem-inventory.json
   PGSERVICE=submission_inventory psql -XqAt -v ON_ERROR_STOP=1 -f scripts/content-track-inventory/submission.sql > submission-inventory.json
   ```

   SQL uses repeatable-read, read-only transactions and the owning schema only.
   Problem includes all records without a soft-delete predicate, current track,
   owning version 2 and both validated CHECKs. Submission version 1 exports all
   historical identity/title-digest groups and counts. No account identifiers,
   source, actual title or testcase data is exported. The SHA256 title digest
   groups stored metadata; it cannot establish classification on its own.
4. Owners reconcile the exact snapshots with independently reviewed provenance.
   A release reviewer supplies a JSON manifest and its **independently approved
   SHA256** through the existing review channel. Do not compute a new digest and
   treat it as approval. The verifier has no manifest-generation mode. Example
   shape (placeholders are deliberately unusable):

   ```json
   {
     "format": 1,
     "review_reference": "owner review / immutable evidence reference",
     "problem_snapshot_sha256": "SHA256 of exact Problem export bytes",
     "submission_snapshot_sha256": "SHA256 of exact Submission export bytes",
     "problems": {
       "123": {"track": "dsa", "evidence": "original-content/import audit reference, including deleted records"}
     },
     "associations": [
       {"problem_id": "123", "title_sha256": "stored historical title digest", "track": "dsa", "evidence": "reviewed historical source provenance"}
     ]
   }
   ```

   Every exported Problem and every historical association must have exactly one
   explicit DSA assertion with evidence. No automatic approval from stored track.
   Owners must review original content/provenance, not just these reduced exports.
   A digest binds bytes, not reviewer identity or truth; existing independent
   review is the trust boundary. Do not commit real inventories or manifests.
5. Run the offline gate with the digest obtained from independent review:

   ```bash
   python3 scripts/content-track-inventory/verify.py --problem problem-inventory.json --submission submission-inventory.json --provenance reviewed-provenance.json --expected-provenance-sha256 "$approved_inventory_digest"
   ```

   Exit 0 prints `PASS` for this prerequisite only. Nonzero `STOP` means keep
   ingress closed and escalate to the Orchestrator **before release activation**.
   Missing/unknown/premium provenance, unresolved identities, stale/tampered
   snapshots, wrong schema or absent validated CHECKs stop the gate. SQL/export
   errors or unavailable owner/reviewer evidence also stop the procedure; never
   substitute an empty export. Preserve incompatible history for investigation;
   do not relabel premium as DSA, delete history, or sanitize arbitrary imports.
   Any intervening write invalidates the snapshot/review and requires re-export
   and renewed independent provenance review.
6. Retain the reviewed hashes, references, command exit/results and quiescence
   receipt in the existing release evidence location. Only then continue the
   existing server-first DSA smoke/consumer/ingress gates. A PASS here is neither
   managed-deployment evidence nor approval to resume traffic by itself. Rollback
   reuses the quiescent inventory gate *before* any down migration; Goose's
   non-DSA rollback guard is a separate database check, not historical verification.

## Disposable verification

`bash scripts/test-content-tracks-inventory.sh` uses a local network-isolated
PostgreSQL 15.6 container, official owning migrations, two separate databases and
SELECT-only owner exports. It accepts no database URL. Test-only provenance is
explicit synthetic seed evidence, never a way to approve real records.

Cases cover DSA including a soft-deleted association; unverified digest; missing
historical or deleted-record provenance; stale snapshots; premium/unknown/null
classifications; absent CHECK fence; a deliberately imported premium historical
title associated with an otherwise DSA Problem; unknown import and orphan
identity. Rejected checks retain history, return STOP/escalation and perform no
activation. Fixture owner credentials cannot write; exports before/after verify
are identical. `make test-db` runs this gate fixture after its four required Go
PostgreSQL suites, with no optional skip path.
