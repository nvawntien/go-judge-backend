# AGENTS.md

AstraCode is a Go 1.25.8 multi-module online-judge backend: Auth, Problem, Submission, Notification, Learning and Judge Worker share `pkg/`; `website/` is a separate Next.js client. Read `docs/codebase/`—especially `ARCHITECTURE.md`, `FLOWS.md`, and `DATA.md`—before changing architecture.

Key boundaries:

* Keep business rules in `internal/domain`/`internal/application`; adapters implement HTTP, gRPC, Kafka, persistence and storage behind application ports. Gin routers register routes and middleware. Keep handlers transport-only and wire dependencies in composition roots.
* Each service owns its persistence and transactions; use APIs/events, never another service's tables.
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
2. Stay within the authorized scope. Follow the [developer workflow](docs/process/workflow.md) for risk, review and completion. Use OpenSpec tasks for product behaviour. Standalone ADRs, process maintenance and non-behavioural changes follow the scoped PR path.
3. Never weaken sandbox limits, authentication/JWT handling, the transactional outbox or attempt-aware result handling without an approved change that says so.
4. Never change `proto/`, event schemas or gateway routes without a contract update marked BREAKING / NON-BREAKING in the change.
5. Never commit secrets, real credentials, the development JWK or `.env` files. Never put personal data in logs or LLM prompts.
6. Premium content must be checked server-side on every read path; never rely on the UI.
7. Verify outcomes before claiming completion. Reference relevant tests, reviews and integration results in the PR. Session logs are optional.
8. Deployment and release work require explicit authorization. Keep existing scoped operator grants, environment approvals, security and recovery controls. The review exception below grants no operational access or deployment bypass.

## Platform policy

[ADR-0017](docs/architecture/adr/0017-s2-on-demand-and-application-gitops.md) supersedes all S2 time restrictions, including ADR-0004/0013 and later session prerequisites. Authorized operators may start/deallocate S2 through Azure Portal at any time. No fixed hours, minimum off-time, required shutdown schedule, maximum session, session startup grant or ordinary emergency timer applies. S2 may run 24/7 within available credits/budget. Keep RBAC, cost alerts/monitoring, state locking/lineage, retained data, secrets and sandbox security. Do not use historical session restrictions as current gates.

GitHub Actions owns CI/publication; Argo CD owns application CD after verified cutover. Preserve develop → staging → release tag → main → production and tested image digests. Codex2 owns Platform/CI/CD; Codex1 owns Notification integration/shared tooling. Coordinate shared workflow/manifest/migration files. S3 Azure Testing is deferred until features and production are complete; preserve its definitions and run ordinary software tests normally.

S2 App public HTTPS permits TCP443 from 0.0.0.0/0 without team IP allowlists or tester-session leases, on the existing hostname/TLS. Require authenticated/RBAC-controlled Argo, no anonymous dashboard, and secure admin credentials. All management/backend/Judge ports remain private; keep NSG/firewall and other environments' restrictions.

## Ownership and review

Own a working feature or bounded engineering capability. Coordinate dependencies directly in existing GitHub issues and review code in PRs. Continue independent work while blocked. Keep one writer per worktree. Never infer approval from silence.

Use normal GitHub review and all required CI on the merge candidate. Levels 2 and 3 require independent technical review outside the accelerated feature campaign. During that campaign, the owner authorizes exact-head technical self-review of in-scope work into `develop` under the workflow exception. Record the review scope, SHA, findings and verification in the PR. Review material deltas and affected dependencies without reopening accepted unchanged scope. Outside that campaign, for PRs into `develop`, the owner designates ChatGPT as independent technical reviewer and authorizes Codex to use the existing owner permission only for the GitHub approval requirement under the [review exception](docs/process/workflow.md#owner-authorized-review-exception). Never manufacture an approval, change protections or bypass other gates.

Foundation F01–F09 is maintenance-only. Assign delivery and integration to feature owners. The [workflow](docs/process/workflow.md) supersedes earlier administrative gates in workstream instructions, including mandatory external verdicts and duplicate task receipts. Existing operational safeguards and historical records remain in force.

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
make test-quick   # quick development check: skip race, benchmark, website tests and build
make test         # full local verification when needed
```

If JWK validation fails, check the local Auth access secret and follow the
[Envoy key replacement and activation steps](envoy/README.md#configuration-and-secrets).

## Session protocol

### Working on a change

1. Inspect the branch and existing work. Read applicable instructions, relevant OpenSpec tasks, contracts and design. Identify the user outcome, service owner, risk level, dependencies and acceptance tests.
2. Specify behaviour and contracts first. Keep changes focused. Use targeted checks and quick verification while working. Address relevant failures. Reuse trusted equivalent CI rather than repeating expensive suites.
3. Update applicable task checkboxes with verified work. Use the official OpenSpec archive and review the resulting spec sync when eligible. Keep operational authorization, compatibility, rollback and integration checks intact.
4. Report briefly using FEATURE, DONE, IMPLEMENTATION, TESTS, PR / COMMIT, BLOCKER + PROPOSED SOLUTION and NEXT. Distinguish merged source from an integrated and verified user journey.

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
