# Go Judge System - Problem Service

![Go Version](https://img.shields.io/badge/Go-1.24-00ADD8?style=flat&logo=go)
![Architecture](https://img.shields.io/badge/Architecture-Hexagonal-8A2BE2)
![Docker](https://img.shields.io/badge/Docker-Enabled-2496ED?style=flat&logo=docker)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-15-336791?style=flat&logo=postgresql)

The **Problem Service** is the microservice responsible for problem authoring, publication state management, public problem retrieval, and test case administration in the **Go Judge System**.

Built with **Go**, this service follows **Hexagonal Architecture (Ports and Adapters)** so problem-management rules stay independent from HTTP delivery, persistence, and gateway concerns.

---

## Key Features

- **Public problem catalog**: List published problems and retrieve problem details by slug.
- **Admin problem management**: Create, update, hide, publish, and delete problems using stable numeric IDs.
- **Test case management**: Create, list, update, and delete problem-scoped test cases.
- **Role-aware access control**: Protected routes rely on identity headers propagated by the API gateway.
- **Hexagonal architecture**: Clean split between use cases, ports, adapters, and domain models.
- **Compile-time dependency injection**: Wired using Google Wire.
- **Container-ready**: Multi-stage Docker build with health check support.
- **Structured logging**: File logging with configurable rotation settings.

---

## Architecture & Design Patterns

This service uses **Hexagonal Architecture** so the problem domain remains isolated from Gin, PostgreSQL, and gateway-specific concerns.

```mermaid
graph TD
    Inbound[Inbound Adapters<br/>HTTP REST API / Gin] --> |Uses| PortIn[Inbound Ports<br/>Use Case Interfaces]
    PortIn --> AppCore[Application Core<br/>Problem & Test Case Logic]
    AppCore --> |Implements| Domain[Domain Layer<br/>Entities & Domain Errors]
    AppCore --> |Calls| PortOut[Outbound Ports<br/>Repository Interfaces]
    PortOut --> Outbound[Outbound Adapters<br/>Postgres Persistence]
```

### Directory Structure Overview
- `cmd/server/`: Application entry point and Wire injector setup.
- `internal/domain/`: Problem and test case entities plus domain errors.
- `internal/application/`: DTOs, ports, and use-case implementations.
- `internal/adapter/`: HTTP handlers, router, middleware, and persistence adapters.
  - `inbound/http/`: Gin handlers, grouped routes, and auth header middleware.
  - `outbound/persistence/postgres/`: Problem and test case repositories.

---

## Technology Stack

| Category | Technology |
| :--- | :--- |
| **Language** | Go 1.24 |
| **Web Framework** | Gin |
| **Database** | PostgreSQL 15 |
| **Dependency Injection** | Google Wire |
| **Infrastructure** | Docker, Docker Compose |

---

## Getting Started

### Prerequisites
- Docker Engine and Docker Compose

### Quick Start (Docker Compose)

Prepare the local env files and Envoy JWK, then start the stack through the
standard Compose command.

```bash
docker compose --profile dev --profile worker up -d --build
```

Problem verifies its versioned `problem_db` schema with runtime credentials before
starting. The public catalog is at `http://localhost:8080/api/v1/problems`.
[Local startup and direct Go](../../docs/codebase/DEVELOPMENT.md)


### Local Access Note

Protected routes trust `X-User-ID`, `X-Username`, `X-Role`, and `X-Token-Iat`
only because Envoy removes client-supplied identity headers and recreates
them from a validated access token. For realistic local testing of authenticated
endpoints, call the service through the gateway on `http://localhost:8080`.
Supplying these headers directly is appropriate only for isolated middleware
unit tests, never as an integration or deployment substitute. In Docker
Compose, the service port is internal to the network.

---

## API Reference

### Public Endpoints

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/problems` | List public published problems |
| `GET` | `/api/v1/problems/:slug` | Get public problem detail by slug |

### Authenticated Endpoints

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/my/problems` | List problems owned by the authenticated admin |

### Admin Problem Endpoints

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/admin/problems` | List all problems for super admin review |
| `GET` | `/api/v1/admin/problems/:id` | Get problem detail by ID for management |
| `POST` | `/api/v1/admin/problems` | Create a new problem |
| `PUT` | `/api/v1/admin/problems/:id` | Update an existing problem |
| `DELETE` | `/api/v1/admin/problems/:id` | Delete a problem |
| `PUT` | `/api/v1/admin/problems/:id/publish` | Publish a hidden problem |
| `PUT` | `/api/v1/admin/problems/:id/hide` | Hide a published problem |

### Admin Test Case Endpoints

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `POST` | `/api/v1/admin/problems/:id/testcases` | Create a test case for a problem |
| `GET` | `/api/v1/admin/problems/:id/testcases` | List all test cases of a problem |
| `PUT` | `/api/v1/admin/testcases/:id` | Update a test case |
| `DELETE` | `/api/v1/admin/testcases/:id` | Delete a test case |

### Routing Convention

- Public user-facing routes use **slug** for readability and stable URLs.
- Admin and mutation routes use **numeric ID** for precise resource targeting.
- Protected routes are separated under `/api/v1/admin` and `/api/v1/my` to avoid path-parameter conflicts and keep access control explicit.

---

## Configuration

The service uses a hybrid configuration model:

1. `config/config.yaml` stores non-sensitive settings such as server mode, port, logger configuration, and database host/pool parameters.
2. Environment variables override secret fields such as `database.password`.
3. Containers load `/app/config`. Set `ASTRACODE_LOCAL_CONFIG` to the service config directory for direct Go startup on loopback after running migrations.

Current default runtime profile:

- Service name: `problem-service`
- Port: `8082`
- Database: `problem_db`
- Docker logging: stdout/stderr via `docker compose logs`

---
Built for the Go Judge System.

## Content tracks and safe transition

Problem schema version 2 requires exact shared `dsa`/`beyond-leetcode` classification.
Public/own/staff lists accept optional `track`, combined with existing filters before
count/page. Omission selects all caller-eligible tracks; supplied empty/null/unknown,
reserved `system-design` and repeated query values are invalid. Allowed problem
representations include track. Slugs and numeric limit units are unchanged.

Omitted creation defaults to DSA; track cannot change. Authorization/ownership and
visibility plus premium denial precede stored-track conflict comparison. Runtime
premium create/mutations/Run/Submit are denied for all roles; only independently
authorized staff inspection of disposable premium fixtures is supported. Both Hidden
and mistakenly Published fixtures remain unavailable publicly or to ordinary authors.
No teasers or entitlement are implemented. [Contracts](../../docs/architecture/contracts/openapi/problem.yaml)

Use `scripts/test-content-tracks-migration.sh` from root for isolated fresh/existing
Goose/backfill/constraint/rollback evidence; `make test-db` also verifies real HTTP,
gRPC and Redis containment in a dedicated fixture. Never run premium fixture SQL
against an operational database. The temporary DSA-only CHECK cannot detect an old
binary ignoring a track input: mandatory closed-ingress/drain/stop/server-first
cutover and guarded rollback are documented in the approved change design.
