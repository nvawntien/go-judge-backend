## 1. Scoped smtp implementation

- [x] 1.1 S01 Extract generic protocol port/mechanics without Notification policy. Verify: Auth verification/reset adapter API/templates/links/policies retained; Notification remains separate; no new service. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [x] 1.2 S02 Bound dial/TLS/I/O/cancellation/cleanup. Verify: Certificate verification, minimum caller/socket deadlines, cancel-close and joined cleanup; no global Auth-policy change. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [x] 1.3 S03 Classify positive DATA and QUIT/uncertainty separately. Verify: Accepted DATA survives QUIT failure for Notification classification; dropped final reply indeterminate; no raw sensitive errors. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [x] 1.4 S04 Prove Auth adapter regression compatibility. Verify: Existing verification/reset suites plus controlled transcripts pass; any observable Auth policy change needs separate approved scope. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

- [x] 1.5 S05 Publish refactor evidence and normal lifecycle gates. Verify: all S01–S04 criteria, focused correction re-review, pkg/Auth regressions/race/vet/quick/full/exact-head CI, genuine independent technical PASS and Auth-owner implementation acceptance. Gate2/merge/authorized staging/archive/postmerge remain separate mandatory lifecycle receipts. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

## Task acceptance evidence

- S01: pkg/mailtransport handles one caller-configured attempt; Auth adapter retains MailProvider, templates, token links, config/admission and public behavior. No Notification policy, shared workers or persistence. Verify both Auth-facing methods with synthetic messages and no unrelated module changes.
- S02: test certificate/hostname and TLS/STARTTLS failures; deadlines for dial/handshake/read/write using the earlier context/config bound; cancellation closes and joins cleanup. Verify no unbounded goroutines or leaked connections. Preserve release validation and Auth behavior.
- S03: explicit greeting 421/554 rejection is transient/permanent non-acceptance; unknown/malformed/lost greeting remains indeterminate. Auth adapter discards raw transport causes before the application logging boundary. Controlled SMTP transcripts: final DATA positive plus QUIT failure, definitive 4xx and 5xx non-acceptance, dropped final DATA reply and interrupted started send. Verify accepted/transient/permanent/indeterminate classifications, independent cleanup result, Auth's existing QUIT error, no automatic retries or sensitive telemetry.
- S04: synthetic sensitive-marker tests traverse the real adapter/AppError/HandleError/UnifiedLogger chain and preserve HTTP code/message and accepted-DATA QUIT failure. Execute existing Auth verification, registration/resend/forgot/reset, abuse/admission and SMTP/config regression tests; compare rendered templates, fragment/query token links and public/error outcomes; add synthetic TLS/deadline/cancellation transcripts. Never use real recipients.
- S05: Orchestrator-approved pre-merge interpretation: complete only after S01–S04 acceptance, independently re-reviewed SMTP-R01/R02, exact-source regressions/race/vet/Go1.25.8 quick/full/exact-head CI, genuine technical PASS and Auth-owner implementation acceptance, and the pre-merge evidence packet. This marks implementation completion only; Gate2/protected merge, explicitly authorized controlled staging Auth verification/reset, separately authorized official archive and postmerge verification remain enforced by existing lifecycle receipts. Email Delivery requires SMTP Archived before Apply. [Actual decision](https://github.com/nvawntien/astracode/pull/102#issuecomment-7521629813).

SMTP-R01/R02 returned S03/S04 to pending during review. The corrected exact-source acceptance
is recorded in the child evidence, with the original 9f7949bc receipt retained as history.
PR #102 merged the reviewed implementation into develop. Controlled Auth verification/reset
and TLS staging, separate official archive authorization and post-archive verification remain open.
