# Shared REST draft ownership and publication

During Propose/Gate 1/Apply, the sole authoritative Notification draft is
`openspec/changes/integrate-notifications-core/contracts/notification.openapi.yaml`.
Final Integration is its central contract owner; A owns proposals for list/count/read, C for ticket/SSE.
The [registry](rest-contracts.json) records the active revision, SHA256, operation inventory, affected roles,
reason, compatibility, examples and review evidence. Foundation/feature archives cannot remove this draft.
Permanent guides link this index/registry, not a Foundation-local copy. No canonical Notification API exists yet.

## Controlled evolution

Every change after review creates an identifiable revision/hash with a concrete reason, BREAKING/NON-BREAKING
classification, affected operation IDs/contributors, updated examples/tests and appropriate feature/central review.
Keep old reviewed revision/hash and immutable Git reference. F-READY and implementing children pin their reviewed
revision, rather than silently following an edited file. A newer draft does not invalidate an older identifiable
baseline; it requires coordinated adoption. Status strings alone are not review evidence.

Only one Notification OpenAPI artifact is authoritative at a time. Do not fork Inbox and Realtime definitions
or keep an independently editable permanent duplicate. The Problem detail candidate is held alongside the shared
draft for coordination only; it remains M1-07/M1-08-owned and cannot enter canonical problem.yaml without that
owner's approval. Native drafts/manifests/fixtures and all accepted event contracts retain their current locations.

## Final publication

Before Final Integration archive: verify actual router/handler/gateway/frontend behavior, examples/error mappings,
authorization, compatibility and applicable acceptance. Obtain recorded contract/feature-owner review and integrated
publication evidence. Move the finalized artifact to `docs/architecture/contracts/openapi/notification.yaml`,
set registry state/revision/hash and publication receipt, update permanent index/manifests/docs to canonical, and
remove the editable draft. Preserve historical drafts in Git and publication evidence in OpenSpec archive records.
The validator rejects duplicate authoritative copies, stale hashes/revision references and publication without
integrated acceptance. Actual archive is not authorized by this procedure alone.

## Validation commands and limits

From repository root, with the locked validation-only venv documented in checks/README.md:

```sh
python docs/architecture/contracts/notification/checks/validate-contracts.py
python docs/architecture/contracts/notification/checks/validate-lifecycle.py
python -m unittest discover -s docs/architecture/contracts/notification/checks -p 'test_*.py' -v
```

These are reusable and lifecycle-safe. Foundation F08 integrates them after Gate 1/Apply authorization, along
with descriptor syntax and permanent event checks. **Do not wire validate-proposal.py into implementation CI.**
That command is only the current 0/52/no-Apply snapshot guard. Runtime Go/SQL/broker/SMTP/replica/deadline tests
remain separate Foundation/feature obligations; no runtime fixture or generated client is executed here.

Lifecycle receipts include owner-verified immutable source/review/merge/CI/staging/archive references. Offline
checks validate their structure, scope and consistency without making remote approval requests. The accountable
owner must actually inspect hosted evidence and record it honestly. Synthetic fixture receipts are marked and
accepted only by in-memory validator tests; real ledgers reject them. ArchivePrepared permits the official-move
PR to pass before its eventual merge SHA exists; Archived requires the actual completion receipt. Neither
state skips staging or claims a fictional F-READY.
