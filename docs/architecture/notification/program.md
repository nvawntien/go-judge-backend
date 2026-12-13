# M1-10 Notification program ledger

Foundation is archived and maintenance-only. Use the [developer workflow](../../process/workflow.md)
for every active feature. Earlier Gate 1, Gate 2, Apply, assignment and evidence procedures
in this program and its child documents are historical. Preserve the [ledger](ledger.json),
approved contracts, operational safeguards and resource limits. Feature owners deliver integration
through their existing PRs. No dedicated Foundation allocation remains.

## Child-change map

| Key / change ID | Accountable role | Prerequisites | Exclusive delta | Tasks |
|---|---|---|---|---|
| foundation / add-notifications-core | Maintenance only | Archived | Structural only, skip_specs | F01–F09 |
| inbox / add-notification-inbox | A: Inbox/UI | F-READY | NC-02 | A01–A06 |
| moderation / add-moderation-notifications | B: Moderation/Digest | F-READY; affected contracts only | NC-03/04 | B01–B07 |
| realtime / add-notification-realtime | C: Realtime | F-READY | NTF-RT01/02/03 | C01–C06 |
| email / add-notification-email-delivery | Central delivery | F-READY, SMTP prerequisite; Auth email native review | NC-05/07 | D01–D06 |
| reminder / add-contest-reminder-client | Central authorization | F-READY; Contest native review for wire adapter | NC-08 | E01–E06 |
| integration / integrate-notifications-core | Central integration | Reviewed feature merges; approved GOV-01 timing if archives pending | NC-01/06/09 | I01–I07 |
| smtp / extract-shared-smtp-transport | Central Auth/shared transport | Controlled Auth regression | Structural refactor, skip_specs | S01–S05 |

**Foundation F01–F09 are complete and archived. Member progress remains authoritative in child PRs.** Twelve requirement identifiers and T01–T14 program-card identifiers remain
stable. Proposals are under `openspec/changes/<change-id>`; after official archive their dated locations are
resolved by change ID, not hardcoded active-directory links. The planning checker supports either location.
There is no copied behavioral requirement in two child deltas. Canonical specs/Accepted ADRs/events are untouched.

## Foundation Ready

**F-READY is published at [`c3790d870170f7f60c027bb4a6162cdac66bed09`](https://github.com/nvawntien/astracode/commit/c3790d870170f7f60c027bb4a6162cdac66bed09).**
[PR95](https://github.com/nvawntien/astracode/pull/95) placed the implementation.
The [accepted staging receipt](https://github.com/nvawntien/astracode/pull/220#issuecomment-7668410085)
covers disabled schema 4, automatic recovery and restoration of Inbox and Realtime.
[PR221](https://github.com/nvawntien/astracode/pull/221) placed the official archive.
[Postmerge verification](https://github.com/nvawntien/astracode/actions/runs/49084151463) and
the [ledger](ledger.json) bind the baseline to the reviewed REST and tool hashes.
Use a verified develop commit containing this publication for member integration.

The source-only V3 reconciliation is verified at `5060de6ca718474ac9f20cfd253e99fe3b06f3cc`
against develop `9b3c1f7c`; all ten shared Platform conflicts are resolved. Actual
[hosted quick/full and CI](https://github.com/nvawntien/astracode/actions/runs/48591974646) passed;
[independent Codex10 implementation review](https://github.com/nvawntien/astracode/pull/95#issuecomment-7592830408)
returned technical PASS, closing QA01–QA03. The Orchestrator reassigned accountable source ownership to Codex1; the former Codex4 verdict
dependency is closed. The accepted lifecycle is recorded above.


F01 registers the new Go module in quick/full scripts and CI immediately. F02/F07 supply reviewed Goose schema,
version-before-start checks, real owning-DB harness, fixture guards and test-db registration. F03/F04 provide
one Actor/visibility/session policy and one transactional effect/disposition/partition frontier. F05 provides
pinned approved native generation and stable typed ports. F06 creates executable A/B/C probes and deterministic
Auth/Problem/Contest/mail/clock doubles. F08 wires all effects off and CI contract/codegen coverage. F09 records
the exact candidate and real evidence. These are Foundation, not final-integration tasks.

Measurable exit criteria:

1. Go 1.25.8 quick/full and hosted CI include Notification explicitly, with meaningful tests; no unregistered
   module or empty test coverage claim.
2. `make test-notification-unit SLICE=inbox`, `SLICE=moderation`, and `SLICE=realtime` each compile/run actual
   `internal/contracttest/<slice>` probes from the merged Foundation, with no remote server or Azure requirement.
3. `make test-notification-db SLICE=<slice>` and the owning migration fixture exist, reject unapproved resource
   use, and pass authorized Foundation SQL/constraint/role/atomicity cases with cleanup evidence. A skip is not proof.
4. Shared exact-identity/raw-byte/contiguous-offset tests, actor/session tests and deterministic protocol doubles
   pass. List/count/read/SSE reference one predicate; unavailable revocation evidence fails closed.
5. Pinned generator/regeneration checks and approved contract manifest exist. Necessary approved client generation
   occurs in F05 or B04/D01/E01 before the adapter; I01 never creates its first generated client. Unapproved
   external sets are not generated/imported. Inbox/Realtime and moderation-fact probes need no digest server.
6. Every default business flag/worker is disabled; startup schema/ingress/config validation and bounded shutdown
   work. No public feature or deployment is activated merely to publish F-READY.
7. Foundation's genuine Gate 2/merge, approved staging health/schema/no-effects evidence, authorized official
   archive and postmerge CI receipts are recorded. The central owner then publishes an exact develop-ancestor
   `ready_commit` plus merge/archive SHAs and immutable contract/tool hashes. No receipt is invented here.

Baseline tooling initially cannot use unapproved external wire contracts. Self-owned ports/doubles are complete
enough for independent A/B/C tests. Auth email, directory/Problem counts and Contest native generation are
separate approval sets. Missing one blocks its adapter, not Foundation's module/CI/policy/harness progress.

## Dependency DAG

```mermaid
flowchart TD
 F[Foundation F01–F09] --> A[Inbox A01–A06]
 F --> B[Moderation/Digest B01–B07]
 F --> C[Realtime C01–C06]
 F --> D[Central email D01–D06]
 F --> E[Central reminder E01–E06]
 S[SMTP S01–S05] --> D
 A --> I[Integration I01–I07]
 B --> I
 C --> I
 D --> I
 E --> I
```

Develop against agreed contracts in parallel. B04, D01 and E01 still require approved native
generation. Coordinate integration with service owners. See [onboarding](onboarding.md).

## Task accounting

OpenSpec checkboxes track current progress. The historical ledger maps stable task IDs to
T01–T14 and retains approved artifacts. Link CI and acceptance results from the owning PR.
The C05 record remains a machine prerequisite for the separately authorized C06 measurement.

## Lifecycle and governance

Use independent technical review for delivery and moderation. Keep unfinished work disabled.
Verify real behaviour before claiming acceptance. Controlled Auth verification and password
reset remain required before SMTP archive. Contract publication and live activation retain
their safety requirements. No feature PR grants permission to send mail or deploy.

**GOV-01 — Notification delivery and staging**

1. OpenSpec checkboxes track verified implementation. Legacy ledger phases describe history only.
2. Verify reviewed feature merges on protected develop through GitHub. Assemble compatible
   source behind disabled flags before child archives. Offline CI checks the candidate source,
   reviewed contracts, generated artifacts and tests. It cannot certify GitHub reviews or merges.
3. Verify integrated user journeys on an authorized immutable staged release. One release may
   cover multiple children with scenarios mapped to each child in its existing staging reference.
4. Archive completed changes in dependency order after applicable staging using the official CLI.
   Ordinary children need no additional archive authorization or reconstructed gate history.
   Preserve controlled SMTP acceptance and publish canonical REST after integrated staging
   and before integration archive. Archive records specification placement only.
5. Activation requires separate authorization and runtime acceptance for the staged release.
   Neither source placement, an archive nor a staging run grants activation.

This ledger records the approved refinement of M1-10's one row into these work
packages and interpreting M1-10→M2-01 as contract/client checkpoint first, server/joint readiness later. The explicit Orchestrator decision records these semantics; no canonical plan edge is removed.

Code/mock conformance can complete without an external server. Actual moderation details/counts/quiz producers,
Auth directory/security, M1-13 publication and Contest serialized authorization remain named live activation
gates. Managed email additionally needs all Accepted ADR-0009/0014 security, quota, reserved Auth capacity,
physical-fence/deadline and owner evidence. Managed serving stays single replica under ADR-0007 §5.5 until its
separate multi-replica gate is approved; local two-replica tests are evidence only, not deployment permission.

## Evidence and status

Independent focused review at `5d60b1f851f82958e49eba6fa1215951950cf720` supports M110-R01–R06 at the design/planning level. R07 is addressed for final Foundation-only review; R08 is withdrawn. ADR-0015 is Accepted and exact directory/counts-r2 owner decisions are recorded; other owner/readiness gates remain pending; digest direction, realtime/client sequencing and narrow GOV-01 are now approved. The [refinement disposition](review-refinement.md) preserves the original Foundation review history.

## Foundation Apply checkpoint

The Orchestrator records independent Foundation-only Gate 1 PASS and authorizes F01–F09 at
`a354bac37ce7df7d97c6add5e12407d38d73b90a`. At that historical checkpoint no other child Apply was approved; later member approvals and the standing scope below supersede that limitation. Current status follows OpenSpec and the owning PR.

The archived Foundation evidence remains available through the ledger. See [Foundation implementation](../../../services/notification/README.md).

## Focused Gate 2 corrections

Review83bea89 requests focused corrections; historical implementation/SQL receipts are preserved. F02/F04/F07
were reaccepted against the new measured SQL receipt. The bounded R10 extension is source-accepted, including F08/F09 and ADMIN OPTION SQL checks.
See [current correction evidence](evidence/add-notifications-core/focused-corrections.md). Managed run3 passed13/13 in25.676989s;
the migration-image four-owner prefix build/inspection passed in95s, each with independent cleanup. Actual
protected executor transition and managed staging remain separate gates. Frozen schema2, REST revision,
native-owner gates and member ownership remain unchanged.

## Approved limited DEV-READY

The [provisional manifest](dev-ready.json) and [onboarding](onboarding.md#approved-limited-dev-ready-fallback)
pin an independently reviewable local candidate at b058120. The Orchestrator approved limited local use; it is **not F-READY or lifecycle completion**.
It does not alter F-READY, task accounting or Gate1. The validator permits only explicitly bound A/B/C local
implementation after each child Gate1/Apply and rejects provisional merge/staging/archive. The verified F-READY publication supersedes this provisional baseline.

## Assignment and implementation references

Member assignments are tracked in GitHub Issues [96 — Inbox/UI](https://github.com/nvawntien/astracode/issues/96),
[97 — Moderation/Digest](https://github.com/nvawntien/astracode/issues/97), and
[98 — Realtime](https://github.com/nvawntien/astracode/issues/98), under tracking Issue94. This architecture
index does not assign members or approve work. Each existing child design.md owns technical guidance,
tasks.md owns task definitions and verification. Report blockers directly to the owning service.

## Standing member development and isolated testing

The Orchestrator explicitly authorizes this policy in the
[actual standing instruction record](https://github.com/nvawntien/astracode/pull/95#issuecomment-7519537848),
recorded by `member-standing-local-development` in ledger.json. It supplements the existing child Apply
receipts; it does not replace child Gate1 or fabricate any review. All three child Gate1 decisions already
exist in PR99/100/101. The original DEV-READY receipt remains historical and unchanged.

| Accountable child / contributor | Standing local scope | Still selective |
|---|---|---|
| Inbox: Member2 | A01–A03, A05–A06 feature code, tests, evidence/review preparation | Shared migrations/ports and public wiring stay central; lifecycle acceptance still needs actual prerequisites |
| Inbox UI: Member4, coordinated with Member2 | A04 feature UI, mocks, reviewed shared Auth adoption and local integration tests | Historical Problem detail/live route owner readiness and actual browser acceptance |
| Moderation: Member3 | B01–B07 local code/test preparation; B04 approved digest r2 adapters/doubles | Unpromoted coordination schema/helper and BatchStore mapping review; actual producer/server/security evidence |
| Realtime: Member1 | C01–C06 local code, owning-DB/replica test preparation and registered local fixtures | Actual C02/C05 SQL source/coverage and bounded measurements; no managed multi-replica activation |

This is an explicit **DEV-READY scope extension** from the former A01–A04/B01–B02 plus logic/C01–C04
subset. Assigned later-task implementation/test preparation need not wait for Foundation merge/archive.
Actual prerequisite evidence and task Definition of Done are unchanged: partial work remains unchecked,
external integration is not proved by doubles, and no member may merge/stage/archive/activate before the
required Foundation/child lifecycle. Keep8 changes/52 IDs and one accountable owner per child. Member4
contributes only A04 and never independently changes Inbox backend/task accounting.

### Independent-machine fixture permission

No per-task or per-ordinary-run Orchestrator request is needed within this scope. On an independently
owned contributor Linux/WSL machine, use the registered supervisor with exactly one local container,
1CPU/512MiB, tmpfs-only ephemeral data, loopback-only endpoints and300s total including independent cleanup.
Commit source first; record source/test/harness/migration/grant hashes, policy reference, image identity,
actual resource observations, elapsed time, PASS/no-SKIP results and cleanup. Check capacity and acquire the
existing host-local fixture lock. No remote DB/cloud/prod credentials, unbounded Compose or automatic retry.
After a diagnosed correction and verified cleanup, a new source-pinned manual invocation within the same
bounds is covered; increased limits/new shared boundaries require actual approval. No consumed shared-host
window is reused. The M0-14 reservation applies to its shared host, not independent machines, and remains
in force there until Codex1 releases it. This policy grants no shared-host resource execution.

`SLICE=inbox` selects exactly TestInboxSnapshotConsistency/TestReadRetryAfterMutation. `SLICE=realtime`
enrolls the actual committed C04 helper via TestRealtimeReplicaAcceptance with two loopback listeners/pools
in one bounded Go test process, using the same single PG container. Missing feature source fails before
Docker access. Neither selector substitutes Foundation tests. The Realtime wrapper has no actual SQL/replica
PASS until it is compiled/executed on the owning member source; ordinary central CI excludes its fixture tag.
C02/C05 still require their own actual missing SQL scenarios. `SLICE=moderation` fails closed until Member3
supplies actual SQL test groups and central registers them. Kafka tests may be prepared now; execution needs
actual source plus a registered supervisor enforcing this envelope. Do not run unbounded broker/full-stack
fixtures or raise memory to work around an absent runner. Central technical registration is a source/harness
prerequisite, not a repeated Orchestrator authorization gate. Larger/managed campaigns remain separate.

### Resolved and remaining shared dependencies

- Shared Auth source8bec20c6 at reviewed f1a58698 is technically accepted; Member4 may adopt the complete
  three source-only commits6ca46d06/e4da164f/8bec20c6. Corrected credentialScope use and asymmetric/browser
  gates remain; no additional Auth redesign/approval is needed for this accepted bounded implementation.
- B04 directory-r2/counts-r2 and ADR0015 have actual owner/architecture/security acceptance. Exact clients
  from a6f50dc are adopted centrally without candidate SQL/helpers; current registry carries hashes/provenance.
  Do not ask for already supplied owner approvals or require live servers for local client tests. Auth-email,
  Contest and Problem historical-detail contracts retain their separate unresolved scopes.
- B02 fail-closed conflict policy has owning approval (PR104 comment7512524123): original facts/effects remain,
  incident holds the position, no automatic acknowledgement/skip. B03/B05 candidate sourceac49e47d has actual
  SQL evidence; source-only promotion/catalog/grants/startup and Member3's concrete BatchStore agreement
  remain central/affected-owner work before schema/helper adoption. Never edit00001/00002 or fabricate that agreement.
- All eight provisional hashes matched the F-READY baseline. Managed email and unproven workers stay disabled.

Use the existing PR or issue for blockers. Coordinate shared migration, interface and selector changes. Share test names and
small failing cases on the owning PR; central resolves technical registration/adoption without waiting for
Orchestrator availability. Continue another authorized task when one adapter is blocked. Escalate only new
business/security/architecture/scope/budget decisions, missing external accountable-owner decisions, or
protected lifecycle/resource/production actions. Independent reviews, CI and acceptance criteria are never waived.
