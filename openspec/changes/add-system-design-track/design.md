## Context
Use the gateway identity and owner transactions described in docs/codebase/ARCHITECTURE.md and ADR-0007. F-18 authorizes the reserved identifier only inside Learning. Keep the coding catalog and frozen practice events unchanged.

## Decisions
Learning owns designs, private answers and grades. Check TrackAccess at operation time after lock. Existing Premium quiz authoring and approval remain Problem-owned. Design lessons may link verified paid quizzes. A completed human review awards the total of five integer scores from 0 to 20 once per learner and exercise. No ELO or coding AC. Store structured nodes and directed edges, never arbitrary markup. Grade and notification intent commit with progress. Keep private feedback out of event payloads.

## Contracts
NON-BREAKING additive HTTP operations for authenticated studio discovery, authoring, publication, answer submission and grading. BREAKING for exhaustive Learning track and item decoders. Coordinate client before exposing new rows. Only Learning schema 4 enables design routes. New consumers must be ready before grade publication. Preserve retained schemas on rollback. Document setup in services/learning/RUNTIME.md. No managed activation or new privileges in this change.

## Release compatibility
NON-BREAKING event addition for tolerant readers. Treat the new event and Inbox kind as BREAKING for exhaustive consumers. Upgrade Analytics and Notification before the producer. The Learning outbox uses a dedicated learning-grade-v1 mapping on astracode.learning.events. The key and subject must both equal data.user_id. Only the recipient identifier is allowed by design/graded.schema.json. Notification maps astracode.learning.design-graded.v1 to design_graded with an empty reference and no mail. Grade replay emits no second fact. Existing streams retain their mappings.

Eligible learners have five distinct verified coding awards and fewer than three pending design proposals. Independent staff publish or reject. Staff may propose but cannot review their own proposal. Authors cannot submit answers to their own challenges. Keep human grades outside coding statistics, streak activity and ELO.
