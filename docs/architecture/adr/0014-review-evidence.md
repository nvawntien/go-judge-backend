# ADR-0014 focused protocol re-review evidence

## Scope and status

Starting exact reviewed head: `1988d5ef113dcf08e78a5cb3d79ba100c857b587`, clean and matching upstream.
Independent finalized-head review PASSED the contract/ADR-0009 checkpoint. The Orchestrator approved M1-06
Gate 1 at `81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d` and authorized its 14 contract-only tasks.
ADR-0014 remains **Proposed** pending focused independent re-review of R01/R02. No new protocol acceptance
or runtime implementation is claimed. D01–D06, 30-second grant / 2-second RPC / 5-second operation / maximum
three-call baselines, bounded old-revision completion, worker fences and channel isolation remain intact.

## ADR0014-R01 disposition

- GRANTED and terminal DENIED_INELIGIBLE/CLOSED_NO_GRANT retain immutable binding/evidence; grants never renew.
- DEFERRED_NO_GRANT is a committed nonterminal assessment, not a permanent denial. Only the same attempt/binding
  may be reevaluated after prerequisites clear; decision revisions prevent stale replies regressing evidence.
- UNKNOWN/timeouts/errors do not prove absence and cannot authorize a replacement attempt. Resolve recovery
  uses the same identity; SEAL_NO_GRANT serializes with Authorize and creates terminal no-grant evidence only
  when no grant won first. A lost seal reply stays uncertain until same-attempt authoritative recovery.
- New attempts require terminal no-grant proof or legal channel-specific no-effect predecessor evidence, plus
  current eligibility, a fresh execution fence and budgets. A grant that existed is never mislabeled no-grant.
- Normative scenarios R01-01…R01-07 cover temporary deferral, unresolved predecessor, definitive denial, lost
  grant/deferral/seal responses, grant-versus-seal races and out-of-order assessments.

## ADR0014-R02 disposition

- Email terminal outcomes are NOT_STARTED, TRANSIENT_NOT_ACCEPTED, PERMANENT_NOT_ACCEPTED, RELAY_ACCEPTED and
  INDETERMINATE. Only durable NOT_STARTED/transient non-acceptance permits another eligible authorization.
- In-app terminal outcomes are NOT_STARTED, EFFECT_COMMITTED and EFFECT_NOT_COMMITTED. RECOVERING is a local
  nonterminal observation, not SMTP INDETERMINATE and not permission to rerun the effect.
- Both sender and receiver validate channel/outcome pairs; mismatches mutate no outcome/grant/retry state.
- The unique inbox effect and EFFECT_COMMITTED evidence share one Notification transaction/fence. A lost reply
  is recovered through the primary/serialized effect record, including after expiry; duplicate fact/worker/
  attempt IDs cannot create a second effect.
- Only completed rollback/abort with authoritative fenced absence and closure of old execution proves no effect.
  DB timeout, a replica miss or an unresolved old transaction stays RECOVERING without allocating another attempt.
- The new effect must durably commit strictly before the earliest grant/start/caller cutoff, not just begin or
  stage before it. Commit-phase enforcement/margins must be demonstrated before activation; a proven late commit
  is a visible violation, not a valid extension, second insert or silent history deletion.
- Normative scenarios R02-01…R02-07 cover mismatches, rollback, lost commit ACK, unresolved commit, strict cutoff,
  duplicate uniqueness and independent channel failures. These are owning implementation acceptance obligations.

## Verification and limitations

- `GOTOOLCHAIN=go1.25.8 make test-quick`: PASS on clean reviewed baseline.
- `GOTOOLCHAIN=go1.25.8 make test`: PASS after focused updates, including Go tests/vet/race, website tests/build, Compose and strict OpenSpec; existing website lint warnings remain.
- `openspec validate --all --strict --no-interactive`: PASS, 11 items after focused document updates; existing long-requirement informational notices only.
- Local Markdown links/anchors, protocol decision/outcome/scenario consistency and changed-file checks are
  rerun before commit. Static document checks are not executed service transactions, clock enforcement or SMTP.
- Accepted `0009-email-delivery.md` is byte-for-byte unchanged from reviewed head, blob
  `3af6288e875bc99841cc002f0504fa9fe5cdf118`; its historical M1-06 review dependency remains valid.
- Final M1-06 Apply checkpoint is recorded separately in [ADR-0009 review evidence](0009-review-evidence.md),
  without editing Accepted ADR-0009. Schemas, registry, examples and approved event business policy are untouched.

Both PRs remain draft for final independent review. No production Apply, migrations, handlers, native protobuf,
workers, deploy/managed-mail activation, provisioning, merge, actual archive, force-push, CI weakening or another
agent's worktree/branch changes. Synthetic contract tests do not prove this proposed protocol's runtime behavior.

Final static checks PASS: three changed ADR/evidence Markdown files, three local links/applicable anchors, zero errors; channel outcome sets share only NOT_STARTED; all 14 R01/R02 acceptance scenarios present; decision classes/baseline bounds consistent; whitespace clean. Accepted ADR-0009 hash and its historical dependency are unchanged. No local verification check failed this session. Exact pushed-head hosted results and focused re-review request are recorded on existing draft PR #90 after push.

## Final acceptance — supersedes the historical Proposed status above

Independent completion review PASSED at `2cb33618b5a1bf4525b73594eedd188c8372708c`, including ADR0014-R01/R02,
with 19 successful hosted checks and three intentional skips. The Orchestrator explicitly accepted the reviewed
ADR-0014 protocol and its bounds; ADR-0014 transitions to Accepted under the ADR workflow. ADR-0009 remains
unchanged. Prior records are preserved as history; see [acceptance closeout](0014-acceptance-closeout.md) for current
acceptance, integration/Gate 2 readiness, lifecycle and verification. Runtime proof obligations remain mandatory.
