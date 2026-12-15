# M1-03 implementation integration checkpoint

Base: a395294d89933c96354ab38512609b1d08178a39, unchanged at Gate 2 Round 1 correction fetch.
Only committed member Git objects were inspected; no branch/worktree edits or unapproved imports.

- M0-12 #86 merged; Accepted ADR-0007 remains authoritative.
- M0-14 #84 OPEN/draft, refreshed to 0a3ca4429c68e9a7ca66409125f09b90502879e2; 5/8, native/resource acceptance remains incomplete; latest collector/resource fixes affect only fixture/tools/tests/docs and leave protected Submission runtime seams unchanged. M1-03 changes overlap Submission create code/tests and documentation. Preserve its correlation context/metadata/telemetry when integrating later; none is claimed available from develop here. No native fixtures or monitoring resources were touched by M1-03.
- M1-06 #88 OPEN/draft at 96e409ff830a18c458d83cb2e083fc866089b17d. Refreshed committed contract/remediation/progress artifacts, including raw-bytes/content-type checker fixes: Gate 1 remains OPEN and 0/14 tasks complete. Event/envelope contracts remain unapproved; no event producer/contract is imported.
- M1-13 #89 OPEN/draft, refreshed to db21357d0f661e6ba4d6a6668a0a5498c3f4f111. Bounded approved apply has added isolated pkg/outbox code and change evidence (tasks 1.1/1.2/1.4 complete; 1.3 PostgreSQL tests still unexecuted). No service/schema/wiring integration is available or imported. Its future shared outbox/schema/Submission wiring remains separate. M1-03 advances only ProblemVersion to 2, leaves SubmissionVersion at 1 and adds no Submission migration or relay/wiring change. A later merge must preserve each owning version and both sets of regression assertions; no force-reset or stale replacement of pkg/schema/startup.go.

M1-03 confirms its transition owner handoff for the shared outbox owner: no premium
creation/judging means no premium Submission fact/publication can originate here;
existing judge bytes/key/AttemptID and transaction/outbox paths are retained. No new
notification producer or shared relay implementation is authorized by this change.
The M1-04 handoff remains no-gap: verify every primary/secondary/derived path before
relaxing Problem application/CHECK/cache/admission, Submission defensive admission
and website controls. Sequencing issues go to Orchestrator, not a rule-6 waiver.

No new cross-branch blocker found. This is an integration assessment, not approval of
member proposals or a claim they have merged. Independent Gate 2 and exact-head CI
remain required before M1-03 merge; no deployment or archive is authorized.
