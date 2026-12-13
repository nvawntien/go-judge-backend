# AGENTS.md

AstraCode is a Go 1.25.8 multi-module online-judge backend: Auth, Problem, Submission, and Judge Worker share `pkg/`; `website/` is a separate Next.js client. Read `docs/codebase/`—especially `ARCHITECTURE.md`, `FLOWS.md`, and `DATA.md`—before changing architecture.

Key boundaries:

* Keep business rules in `internal/domain`/`internal/application`; adapters implement HTTP, gRPC, Kafka, persistence and storage behind application ports.
* Each service owns its PostgreSQL database (`auth_db`, `problem_db`, `submission_db`); use APIs/events, never another service's tables.
* Preserve the submission transaction + outbox path, Kafka contracts in `pkg/judge/`, and `AttemptID` result correlation. Do not expose official testcase inputs/expected outputs.
* Gateway JWT validation propagates `X-User-*` headers; direct service endpoints must not become an alternate untrusted auth path. Treat the privileged executor sandbox as a security boundary.
* `envoy/routes.json` must stay aligned with service routers. Proto source is in `proto/`; generated Go is `pkg/pb/`.

Use `make help` for common development commands and `make up` for the complete local stack. Go checks are module-scoped. Establish the toolchain before adding protobuf or Wire generation commands. See [development and CI checks](docs/codebase/DEVELOPMENT.md).

Official Goose v3.30.0 runs each owning service's versioned SQL migrations in
its `migrations/` directory. Add a new SQL version for schema changes and
update that service's expected schema version. Runtime `AutoMigrate` and
other schema DDL are prohibited. Compose migrates before service startup.
Run `make migrate` before starting services directly with Go.
[ADR-0011](docs/architecture/adr/0011-local-goose-migrations.md)

## Hard constraints (read first)

1. Never edit `openspec/specs/*` directly. Behaviour changes only through a change folder and archive.
2. Work only inside the current OpenSpec change's `tasks.md` scope or the explicitly authorized
   [ADR-only documentation scope](#adr-only-workflow). If work falls outside that scope, stop and report.
3. Never weaken sandbox limits, authentication/JWT handling, the transactional outbox or attempt-aware result handling without an approved change that says so.
4. Never change `proto/`, event schemas or gateway routes without a contract update marked BREAKING / NON-BREAKING in the change.
5. Never commit secrets, real credentials, the development JWK or `.env` files. Never put personal data in logs or LLM prompts.
6. Premium content must be checked server-side on every read path; never rely on the UI.
7. Require evidence before marking work done. Record test names or command results in `progress.md` for OpenSpec
   implementation and in the PR or final work summary for ADR-only work.
8. Deployment/release work requires explicit user authorization. The final-sprint owner directive authorizes Codex2's S2 deployment and production GitOps preparation, but no premature production release or bypass beyond the explicit develop review exception below.

## Final-sprint Platform policy

[ADR-0017](docs/architecture/adr/0017-s2-on-demand-and-application-gitops.md) supersedes all S2 time restrictions, including ADR-0004/0013 and later session prerequisites. Authorized operators may start/deallocate S2 through Azure Portal at any time. No fixed hours, minimum off-time, required shutdown schedule, maximum session, session startup grant or ordinary emergency timer applies. S2 may run 24/7 within available credits/budget. Keep RBAC, cost alerts/monitoring, state locking/lineage, retained data, secrets and sandbox security. Do not use historical session restrictions as current gates.

GitHub Actions owns CI/publication; Argo CD owns application CD after verified cutover. Preserve develop → staging → release tag → main → production and tested image digests. Codex2 owns Platform/CI/CD; Codex1 owns Notification integration/shared tooling. Coordinate shared workflow/manifest/migration files. S3 Azure Testing is deferred until features and production are complete; preserve its definitions and run ordinary software tests normally.

S2 App public HTTPS permits TCP443 from 0.0.0.0/0 without team IP allowlists or tester-session leases, on the existing hostname/TLS. Require authenticated/RBAC-controlled Argo, no anonymous dashboard, and secure admin credentials. All management/backend/Judge ports remain private; keep NSG/firewall and other environments' restrictions.

GitHub Issues are the official inter-agent channel. Read relevant comments at task/integration checkpoints; address active owners directly, never require manual relay or routine ACK. Use `FROM: CodexX`, `TO: CodexY`, `TYPE: HANDOFF / QUESTION / BLOCKER / DECISION / DONE`, then Context, Required action, PR / Commit and Remaining blocker. Reuse workstream issues, keep source reviews in PRs, and never publish secrets. Owners: Codex1 integration/contracts/migrations, Codex2 Platform/CD, Codex3 frontend/Inbox/Realtime, Codex4 Membership/Tracks/Learning, Codex5 Contest/Leaderboard/Rating, Codex7 Community/Moderation/Quiz, Codex8 Outbox/Problem/backend, Codex9 Auth/SMTP/Email. Codex6/10 are inactive. Continue independent work while dependencies wait; infer no approval from silence.

ChatGPT is the owner's designated independent technical reviewer. After explicit ChatGPT PASS for the PR/exact commit, record its scope/verdict in the PR and use the existing owner bypass to merge into develop once required CI passes, blocking findings/conflicts are resolved and compatibility is verified. No repeated routine approval or fabricated GitHub review is required or allowed. Material post-review changes need focused delta review. This does not authorize failed-CI/security bypass, protection changes, destructive operations or production-release bypass.


## Commands

```bash
# Run from the repository root with Go 1.25.8 and Docker Compose.
(
  set -e
  for f in postgres redis service; do
    [ -f "environment/$f.env" ] || cp "environment/$f.env.example" "environment/$f.env"
  done

  # Create or verify the JWK using the default local Compose paths.
  (
    set +x
    unset JWT_ACCESS_SECRET
    set -a
    source environment/service.env
    JWK_OUTPUT_PATH=envoy/symmetric.json go run envoy/gen_jwk.go
  )

  make up
)
(cd website && { [ -f .env.local ] || cp .env.example .env.local; } && npm ci && npm run dev)

# OpenSpec implementation checks for Go modules, website, Compose config and OpenSpec
make test-quick   # session start: skip race, benchmark, website tests and build
make test         # before claiming done
```

If JWK validation fails, check the local Auth access secret and follow the
[Envoy key replacement and activation steps](envoy/README.md#configuration-and-secrets).

## Session protocol

### OpenSpec implementation

Start:
1. Read this file, then the `AGENTS.md` of the module you will touch, if one exists.
2. Read `openspec/changes/<change-id>/progress.md`, then `tasks.md`; read `proposal.md`, `design.md` and delta specs as needed.
3. Run the verify commands. If the baseline is red, stop and report; do not build on red.

Work:
4. One task at a time. If behaviour is unclear, read the relevant spec; if still unclear, stop and ask.
5. Keep changes minimal and inside the task.

End:
6. Run verify. Tick tasks only with evidence.
7. Overwrite `progress.md` (template: `docs/process/templates/progress.md`).
8. Commit with a message referencing the change ID. Leave no uncommitted work.

### ADR-only workflow

Check the current branch and working tree, then read the ADR and directly affected documentation. Follow the
explicitly authorized documentation scope and the [ADR review process](docs/process/workflow.md#10-adrs).
Author the ADR directly in the ADR directory. ADR-only work requires no OpenSpec change, `tasks.md`, or
`progress.md`. Run applicable documentation checks and report results and remaining issues in the PR or final
work summary. Apply the existing CI gates and decision-specific acceptance criteria.

## Where to look (only when relevant)

Some paths below are created by upcoming changes. If a path does not exist, say so instead of searching.

| Need | Read |
|---|---|
| Behaviour of capability X | `openspec/specs/X/spec.md` |
| Current code structure, flows, data ownership | `docs/codebase/ARCHITECTURE.md`, `FLOWS.md`, `DATA.md`, `SERVICES.md` |
| Target structure and decisions | `docs/architecture/README.md` → the relevant document; `docs/architecture/adr/` |
| API / event contracts | `docs/architecture/contracts/README.md`, `proto/` |
| Quality targets referenced by a change | `docs/product/nfr.md` (only the cited NFR IDs) |
| Terms | `docs/process/glossary.md` |
| Workflow, gates, definition of done | `docs/process/workflow.md` |

During implementation, do not read prd.md or frd.md. Read nfr.md only for the NFR IDs cited in the change. At propose time, use only the F-xx section given in the prompt.

## Hard constraints (repeat)

- No direct edits to `openspec/specs/*`.
- Stay within the scope of the applicable workflow.
- No secrets; no premium checks in the UI only; no done without evidence.
