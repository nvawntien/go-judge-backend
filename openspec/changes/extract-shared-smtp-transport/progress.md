# progress.md — extract-shared-smtp-transport

## Verified state
- Codex9 owns SMTP integration. Existing S01–S05 remain implemented5/5; accepted source/review at33b29c87 and source3a6e8aed preserved exactly.
- Foundation95 merged e0cca3ab9e8d2e6b22a9a7ee52f835714a724e0a. This branch merges that actual develop/schema3 source; no stale schema2 replacement.
- Baseline Go1.25.8 make test-quick PASS. Integrated make test PASS: Go unit/vet/race,748 website tests/33 files/typecheck/build,permanent contracts/lifecycle,Compose,strict OpenSpec29/29.

## Last session
- Merged current develop a7a3aecb (including fc5aa179 GitOps/Membership and PR150 learning content) without conflicts. Full current-develop verification PASS; log /home/vantien/.cache/astracode-codex9/logs/smtp-current-develop-full.log. Accepted SMTP/Auth files remain byte-identical.
- Normal develop merge into isolated codex9/smtp-integration; only two conflicts: CI and shared ledger.
- CI is byte-identical to current merged develop, retaining its existing quick/full checks; no new workflow or CD/platform logic.
- Ledger reconciled against common Foundation base, retaining all nonoverlapping Foundation records and original SMTP-specific evidence/child state. Both contract/lifecycle validators PASS.
- All six pkg/mailtransport and Auth mail source/test files are byte-identical to accepted3a6e8aed. No templates/credentials/router/JWT/Membership behavior changed.
- Initial full verification hit host /tmp quota in six snapshot tests; retained failure log. Rerun uses disk-backed task TMPDIR and existing pinned tooling/venv; complete full verification PASS. No test/guard weakened.

## Broken or unverified
- Prior integrated8eb6f117 hosted CI/OpenSpec PASS. Current integrated-candidate ChatGPT review and exact-head hosted CI remain pending; prior source PASS is not an invented verdict on this merge head. No formal GitHub approval fabricated.
- No external SMTP, managed recipient, staging/archive or production activation occurred. Existing lifecycle receipts remain truthful; integration merge policy follows current owner authorization.
- Email108 remains separately held for shared dependency/schema3 reconciliation and its new Auth delta.

## Next action
- Commit/publish this reconciled PR102 candidate; request focused exact-head integration review and observe required CI. After actual PASS/green/compatibility, use authorized owner-bypass merge into develop.
- Codex1 retains shared Notification/schema migration/private registration ownership; Codex2 retains CI/CD/platform. Preserve PR95→PR102→PR108 and Coordination00004/Delivery00005 ordering.

## Notes for reviewer
- Final full log /home/vantien/.cache/astracode-codex9/logs/smtp-integrated-full.log; initial quota failure /tmp/codex9-smtp-integrated-full.log. Historical accepted SMTP source/SQL/runtime evidence remains unchanged.
