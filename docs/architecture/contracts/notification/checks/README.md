# Validation commands and lifecycle responsibilities

Install only the locked validation-tool dependencies in an isolated venv. No runtime dependencies or services:

```sh
python3 -m venv /tmp/m110-proposal-checks
/tmp/m110-proposal-checks/bin/pip install -r docs/architecture/contracts/notification/checks/requirements.lock
```

From repository root, with that venv's Python:

| Command suffix under this checks directory | Responsibility | Foundation F08 CI? |
|---|---|---|
| `validate-proposal.py` | This Propose-only snapshot: 0/52, pending child gates, no runtime/canonical/CI edits, no fabricated ADR acceptance or F-READY | **No** — intentionally rejects legitimate Apply |
| `validate-contracts.py` | Permanent OpenAPI/examples/claims/native ownership, accepted event/ADR/canonical boundaries, artifact revisions/references and docs | Yes |
| `validate-lifecycle.py` | Task/evidence/status history, unique accounting/deltas, graph, gate/merge/staging/archive consistency, contract/ADR/F-READY receipts | Yes |
| `python -m unittest discover -s <checks-dir> -p 'test_*.py' -v` | Synthetic positive/negative lifecycle fixtures, archive resolver and draft/publication access | Yes |

```sh
/tmp/m110-proposal-checks/bin/python docs/architecture/contracts/notification/checks/validate-proposal.py
/tmp/m110-proposal-checks/bin/python docs/architecture/contracts/notification/checks/validate-contracts.py
/tmp/m110-proposal-checks/bin/python docs/architecture/contracts/notification/checks/validate-lifecycle.py
/tmp/m110-proposal-checks/bin/python -m unittest discover -s docs/architecture/contracts/notification/checks -p 'test_*.py' -v
# Descriptor syntax follows the source registry after controlled promotion.
protoc -I . -I docs/architecture/contracts/notification/proto --descriptor_set_out=/tmp/m110-private-contracts.pb --include_imports auth/v1/notification_recipient.proto proto/auth/v1/moderator_directory.proto proto/problem/v1/review_digest.proto contest/v1/reminder_authorization.proto
# Approved digest sets only; use the pinned compiler/plugins required by the script.
python scripts/notification/generate-contracts.py --set digest-directory --check
python scripts/notification/generate-contracts.py --set digest-counts --check
openspec validate --all --strict --no-interactive
```

Descriptor syntax is not approved native generation. Existing locked 206 event checks and archive-independence
suite remain separate. Future runtime Go/owning SQL/Kafka/SMTP/replica/clock/deadline tests are the child tasks;
resource-sensitive execution and managed environments still require separate authorization.

## Product development and compatibility

Follow the [developer workflow](../../../../process/workflow.md). Mark verified work in OpenSpec
and link PR tests or CI runs. No session notes, duplicate JSON updates or separate review
packets are required for ordinary tasks. The official archive must resolve uniquely, with
completed tasks, working links, the correct specification changes and the applicable
authorized staging scenarios under [GOV-01](../../../notification/program.md).

Keep existing historical records. Validators check any recorded claims and their provenance
independently of current progress. The optional legacy `record-task.py` writer remains available
for machine-consumed evidence such as C05 before C06. An OpenSpec checkbox or archive cannot
supply operational permission, staging acceptance, contract approval or a production release.

Preserve the Foundation publication, controlled SMTP acceptance, integrated REST publication,
reviewed native generation, immutable ADR and event checks, activation gates and fixture limits.
Synthetic receipts are test-only. The proposal snapshot checker remains outside implementation CI.
