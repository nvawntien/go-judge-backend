# M0-14 Gate 1 review — Round 1

## Review received

- PR [#84](https://github.com/nvawntien/astracode/pull/84), reviewed exact head `5f6db5d0f461d984b4de64c92e1731ca5a27924b`.
- Owner supplied the independent ChatGPT verdict REQUEST CHANGES in this session. Overall logging, durable correlation, four-component stack, namespace collector scope and provisional resource budget were accepted in that review.
- Hosted verification at that reviewed head was owner-confirmed and read back through GitHub during this revision. Nineteen checks succeeded, three were intentionally skipped, strict OpenSpec covered 12 items. Those observations belong to that head.
- The owner subsequently confirmed no existing outbound SSH endpoint and authorized evaluation of existing Traefik HTTPS/mTLS/session mechanisms. Interactive dashboard and Explore acceptance remains required. This instruction authorizes proposal evaluation, with implementation and live enablement requiring later approval.

## Disposition

| Finding | Proposal correction | Evidence and next gate |
|---|---|---|
| G1-01 P1 release transition ordering | Source-backed transition table orders offline v1/v2 fixtures, separately reviewed protected-main compatibility maintenance, seven-of-eight offline handoff and Gate 2, implementation merge, canonical v2 publication, protected compatible host-reader installation, exact v2 deployment and actual acceptance. Strict v1/v2 inventories and derived Grafana/plugin verification are explicit. | Inspected origin/main `b58ebf414dcf399957d6abd69062488ea418393b`, release-candidate/staging-deploy workflows, policy/catalog/build/transport/receipt verification and host catalog/composition/rollout/config/admission. Design, contract and Tasks 5.1/6.1/6.2 agree. Maintenance PR is identified for later separate review. |
| G1-02 P1 practical browser access | Recommend a dedicated operator hostname on existing Traefik HTTPS, operator CA/mTLS, verified operator-session roster evidence, Grafana sign-in, private ClusterIP backends and a separate expiring release/boot-bound operator scope. Identify the externally reachable ingress change and dedicated approval prerequisites. Actual browser dashboard/filter/Explore and expiry checks are required. | Inspected ingress.yaml, edge_lease.py, network.tf and host management path. Existing tester/smoke scopes cannot grant operator access. No confirmed private tunnel is assumed. Gate 1 must accept this exposure change before Apply, and later operational enablement remains separately authorized. |
| G1-03 P2 storage containment and resources | Specify exact parent/image/mount/static PV/container paths, parent-LUN and loop UUID identity, no generic local-path fallback, idempotent create-once/reuse behavior and telemetry-only mount dependency. Bound container logs/tmp independently. Add 6000-series planning ceiling and explicit offline/S2 measurement criteria. | Prioritize disposable missing/wrong-mount, retained retry and ENOSPC fixtures plus parent writes/core startup. S2 requires actual normal footprint/mount/readiness evidence, with destructive live pressure excluded from closure. Provisional CPU/RAM budgets retained. |
| G1-04 P2 checkpoint and fallback consistency | Define seven completed offline tasks out of eight as the pre-merge checkpoint, with Gate 2/merge/publication separate and 6.2 carrying actual S2 evidence. Reserve canonical correlation equality with AttemptID for reconstructing legacy_attempt provenance in both durable messages. | Six work packages and eight unchecked implementation entries retained. Compatibility tests explicitly exercise populated synthesized correlation, old Worker omission, restart and retries. One optional field remains sufficient, with no SQL or new provenance property. Independent review policy and all M0-13 failed/deferred evidence are preserved. |

All four findings have focused planning revisions ready for independent re-review. This disposition records the proposed resolution and grants no Gate 1 approval or implementation completion.

## Validation of revised planning files

- `openspec validate observability-baseline --strict` passes.
- `openspec validate --all --strict --no-interactive` passes with 12 items and zero failures.
- Artifact status reports proposal/specs/design/tasks complete, 4/4.
- Delta has 14 requirements and 43 scenarios. Six work packages retain eight unchecked implementation tasks.
- Contract JSON parses. `git diff --check` and scoped staged diff check pass.
- Existing scalar artifact-rule warnings and canonical requirement-length advisory messages remain. Written artifact constraints were applied manually.
- Verification here checks planning coherence and structure. The previous head's full repository/hosted verification remains attributed to that head, and revised-head hosted results require their own observation.

## Remaining approval and evidence boundaries

Independent Gate 1 re-review must accept or revise the recommended operator ingress exposure, concrete transition ordering and storage/measurement criteria. DNS/server certificate and operator credentials/CA/roster/grant prerequisites require actual verification before enablement. Future independent maintenance/Gate 2 reviews, host-install authority, resource compatibility and canonical S2 observations remain implementation gates. No Apply, maintenance PR creation/merge, canonical publication, Azure operation or enable-flag change occurred during this revision.
