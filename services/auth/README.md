# Go Judge System - Authentication Service

![Go Version](https://img.shields.io/badge/Go-1.24-00ADD8?style=flat&logo=go)
![Architecture](https://img.shields.io/badge/Architecture-Hexagonal-8A2BE2)
![Docker](https://img.shields.io/badge/Docker-Enabled-2496ED?style=flat&logo=docker)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-15-336791?style=flat&logo=postgresql)
![Redis](https://img.shields.io/badge/Redis-7-DC382D?style=flat&logo=redis)

The **Authentication Service** is a core microservice of the **Go Judge System**. It handles user identity, account lifecycle, token issuance, password recovery, and role management.

Built with **Go**, this service follows **Hexagonal Architecture (Ports and Adapters)** to keep business logic isolated from frameworks, storage, and delivery concerns.

---

## Key Features

- **JWT-based authentication**: Short-lived access tokens and refresh-token flow.
- **OTP verification flows**: Account activation and password reset via SMTP email.
- **Role-aware access control**: Supports `user`, `admin`, and `super_admin` authorization paths.
- **Hexagonal architecture**: Clear separation of domain, use cases, ports, and adapters.
- **Compile-time dependency injection**: Powered by Google Wire.
- **Container-ready**: Multi-stage Docker build and health check support.
- **Structured logging**: File-based logging with rotation.

---

## Architecture & Design Patterns

This service is structured around **Hexagonal Architecture**, allowing business rules to stay independent from Gin, PostgreSQL, Redis, and SMTP.

```mermaid
graph TD
    Inbound[Inbound Adapters<br/>HTTP REST API / Gin] --> |Uses| PortIn[Inbound Ports<br/>Use Case Interfaces]
    PortIn --> AppCore[Application Core<br/>Business Logic]
    AppCore --> |Implements| Domain[Domain Layer<br/>Entities & Value Objects]
    AppCore --> |Calls| PortOut[Outbound Ports<br/>Repository/Provider Interfaces]
    PortOut --> Outbound[Outbound Adapters<br/>Postgres/Redis/SMTP/JWT]
```

### Directory Structure Overview
- `cmd/server/`: Application entry point and Wire injector setup.
- `internal/domain/`: Entities, value objects, and domain errors.
- `internal/application/`: DTOs, ports, and use-case implementations.
- `internal/adapter/`: Inbound HTTP handlers and outbound integrations.
  - `inbound/http/`: Gin handlers, router, and middleware.
  - `outbound/`: PostgreSQL, Redis, JWT, OTP, mail, and crypto adapters.

---

## Technology Stack

| Category | Technology |
| :--- | :--- |
| **Language** | Go 1.24 |
| **Web Framework** | Gin |
| **Database** | PostgreSQL 15 |
| **Cache & State** | Redis 7 |
| **Dependency Injection** | Google Wire |
| **Authentication** | JWT |
| **Mail Testing** | MailHog |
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

Auth verifies its versioned `auth_db` schema with runtime credentials before
starting. Public API requests go through Envoy at `http://localhost:8080/api/v1/auth/…`.
[Local startup and direct Go](../../docs/codebase/DEVELOPMENT.md)

### Simulated Membership

Auth owns membership in migration `00002_membership.sql` (expected version 2).
The Membership use case implements fixed 30-day/720-hour grant, renewal and revoke
without a payment provider. Renewal starts from the later of now and current
expiry. Target account locking and an atomic append-only audit prevent lost
renewals; an actor-scoped request UUID prevents retrying one checkout from adding
another duration. Admin-only grant/revoke authorization is enforced in the backend.
Grant/checkout refuse inactive or suspended targets; Admin revoke remains allowed.

The Auth router registers own status and confirmed mock checkout under
`/api/v1/me/membership`, plus Admin status/grant/revoke under
`/api/v1/admin/users/{user_id}/membership`. Checkout returns fresh credentials and
sets the existing HttpOnly cookies. Login/refresh credentials contain the current
account expiry, while refresh role semantics and logout-all/suspension checks stay
unchanged. Replaying an old checkout after revoke does not restore its old expiry.

See the [API and retry contract](../../openspec/changes/archive/2026-12-15-add-premium-entitlement/contracts/membership.md)
and [OpenAPI draft](../../openspec/changes/archive/2026-12-15-add-premium-entitlement/contracts/membership.openapi.yaml).
The [gateway patch](../../openspec/changes/archive/2026-12-15-add-premium-entitlement/contracts/gateway-membership.patch)
is a separately owned Codex2 integration requirement before gateway/UI rollout;
it is prepared and generation-checked but is not applied by this branch.
Current Problem premium guards remain active: Membership implementation alone
does not enable premium content.

Run the existing disposable PostgreSQL suite with:

```sh
GOTOOLCHAIN=go1.25.8 bash scripts/test-postgres-integration.sh TestMembershipPostgresFlow
```

This verifies schema 2, retry/concurrency, transactional rollback, append-only audit,
existing-account preservation, repeat migration and guarded downgrade. The suite
skips without its enrolled local fixture; a skipped unit-test invocation is not
PostgreSQL acceptance.


---

## API Reference

### Public Endpoints

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `POST` | `/api/v1/auth/register` | Register a new account |
| `POST` | `/api/v1/auth/email/verify` | Verify email token |
| `POST` | `/api/v1/auth/email/resend-verification` | Resend verification email |
| `POST` | `/api/v1/auth/password/forgot` | Request password reset |
| `POST` | `/api/v1/auth/password/reset` | Reset password with token |
| `POST` | `/api/v1/auth/login` | Login and receive tokens |
| `POST` | `/api/v1/auth/refresh-token` | Refresh access token |
| `GET` | `/api/v1/users/:username/profile` | Get public profile by username |

### Authenticated Endpoints

Protected routes are expected to be called through Envoy. Envoy
removes client-supplied identity headers, validates the access
token and injects claim-derived identity for the Auth service. Direct service
requests with manually supplied identity headers are valid only in isolated
middleware unit tests, not as an authentication integration test.

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/me` | Get current user's profile |
| `PATCH` | `/api/v1/me/profile` | Update current user's core profile |
| `POST` | `/api/v1/me/avatar` | Upload current user's avatar |
| `PUT` | `/api/v1/auth/password/change` | Change current password |
| `POST` | `/api/v1/auth/logout` | Logout current session |
| `POST` | `/api/v1/auth/logout-all` | Logout all sessions |

### Admin Endpoints

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `PUT` | `/api/v1/admin/users/:user_id/role` | Update a user's role |

### Profile Response

`GET /api/v1/me`

```json
{
  "status": "success",
  "code": 20000,
  "data": {
    "id": "2a1d2d8e-8d7f-4f39-8a18-4db0f4bcbfd5",
    "full_name": "Jane Doe",
    "username": "janedoe",
    "email": "jane@example.com",
    "role": "user",
    "rating": 0,
    "is_active": true,
    "avatar_url": "https://cdn.example.com/avatar.png",
    "bio": "Competitive programmer",
    "country": "Vietnam",
    "school": "HCMUS",
    "company": "Go Judge",
    "github_url": "https://github.com/janedoe",
    "website_url": "https://janedoe.dev",
    "linkedin_url": "https://www.linkedin.com/in/janedoe",
    "created_at": "2026-06-29T10:30:00+07:00",
    "updated_at": "2026-06-29T10:45:00+07:00"
  }
}
```

`GET /api/v1/users/:username/profile` returns the same core profile fields except `email`.

### Update Profile Request

`PATCH /api/v1/me/profile`

```json
{
  "full_name": "Jane Doe",
  "avatar_url": "https://cdn.example.com/avatar.png",
  "bio": "Competitive programmer",
  "country": "Vietnam",
  "school": "HCMUS",
  "company": "Go Judge",
  "github_url": "https://github.com/janedoe",
  "website_url": "https://janedoe.dev",
  "linkedin_url": "https://www.linkedin.com/in/janedoe"
}
```

### Upload Avatar Request

`POST /api/v1/me/avatar`

- `Content-Type: multipart/form-data`
- Form field: `avatar`

Success response:

```json
{
  "status": "success",
  "code": 20000,
  "data": {
    "avatarUrl": "http://localhost:9000/avatars/users/{userID}/xxx.png"
  }
}
```

---

## Configuration

The service uses a hybrid configuration model:

1. `config/config.yaml` contains non-sensitive runtime configuration such as server settings, logging, database host, Redis host, SMTP host, and JWT TTLs.
2. Environment variables override secret fields such as `database.password`, `redis.password`, `jwt.access_secret`, and `jwt.refresh_secret`.
3. Containers load `/app/config`. Set `ASTRACODE_LOCAL_CONFIG` to the service config directory for direct Go startup on loopback after running migrations.

Current default runtime profile:

- Service name: `auth-service`
- Port: `8081`
- Database: `auth_db`
- Redis: `redis:6379`
- MailHog SMTP: `mailhog:1025`

### Public-auth abuse controls

`auth_abuse` in `config/config.yaml` configures Redis-backed fixed-window
limits. Redis keys use `auth:abuse:<purpose>:<sha256(normalized-scope)>`; raw
emails, identifiers, refresh tokens, and IP addresses are not placed in keys.
The Lua `INCR`/`PEXPIRE` operation is atomic across Auth replicas. Login,
registration, verification/reset token consumption, and refresh fail closed
with a safe 503/429 if the limiter is unavailable. Resend-verification and
forgot-password instead return their existing generic success response while
sending no email, so Redis or quota state cannot reveal whether an account
exists. Envoy strips and overwrites `X-Client-IP` from its downstream peer;
Auth never trusts client-provided forwarding headers.

This assumes Envoy's downstream peer is the end-user connection. If a CDN,
load balancer, or another reverse proxy is added ahead of Envoy, this boundary
must be redesigned with an explicit trusted-proxy chain before relying on the
header for abuse controls.

With an isolated, source-built non-production stack running behind Envoy, run
the black-box regression test with
`AUTH_CLIENT_IP_TRUST_INTEGRATION_BASE_URL=http://127.0.0.1:8080 go test
./internal/adapter/inbound/http -run TestClientIPTrustIntegration -count=1`.
It verifies that rotating client-supplied `X-Client-IP`, `X-Forwarded-For`, and
`X-Real-IP` cannot create fresh login limiter buckets.

Login records only failed authentication attempts. Its hard controls are the
per-IP-and-normalized-identifier scope and a deliberately high broad-IP scope
for password spraying; identifier-wide failures apply only the configured,
bounded soft delay so they cannot lock an account globally.

---
Built for the Go Judge System.

## Private Notification recipient listener

The public Auth HTTP/gRPC API is unchanged. Empty `AUTH_PRIVATE_ENABLE_FEATURES`
(the default) constructs no private listener/pool and reads no private credentials.
Set it to exactly `email-recipient` to compose the existing recipient reader,
use case and generated `NotificationRecipientService` on a **separate** mTLS listener.
No private method is registered on PublicUserService or exposed through Envoy.

Required enabled-mode configuration:

| Variable | Purpose |
| --- | --- |
| `AUTH_PRIVATE_LISTEN_ADDRESS` | Dedicated TCP address, recommended `:9092`; no public gateway route |
| `AUTH_PRIVATE_DATABASE_URL` | `auth_db` URL for a dedicated read-only private role, distinct from and not a member of the public Auth runtime role |
| `AUTH_PRIVATE_TLS_CERT_FILE` / `AUTH_PRIVATE_TLS_KEY_FILE` | Private Auth server certificate/key; certificate DNS SAN must match the Notification client's verified server name |
| `AUTH_PRIVATE_CLIENT_CA_FILE` | Trust roots for Notification client certificates |
| `AUTH_PRIVATE_NOTIFICATION_URI` | Exact authorized Notification SPIFFE URI SAN; never supplied by an RPC header |

The owning database must already be at Auth schema2 (Membership); no new migration
is needed for recipient lookup. The private role needs CONNECT, schema USAGE,
SELECT on `goose_db_version`, and SELECT on `users(id,email,is_active,is_suspended)`.
It must have neither superuser nor BYPASSRLS nor public-runtime-role membership.
The private pool has two connections, a two-second statement/connect bound,
one-second lock timeout, and read-only transactions. Each connection pins
`search_path=pg_catalog,public`; DSN options cannot override these session controls.
Startup verifies schema,
role separation and required columns without reading a user's data. The server
binds before public startup, uses verified mTLS and exact caller identity, applies
bounded non-queuing admission/deadlines and drains on the Auth lifecycle with a
forced-stop fallback. Raw connection/credential/SQL diagnostics are not logged.

This does **not** enable Email delivery, Digest or any Notification worker.
ModeratorDirectory's existing handler remains unregistered in production until
its allocated Auth00003 owning migration, startup version and grants are accepted.
The historical candidate00002 is not a substitute for the active Membership00002.
Disable this listener by removing `AUTH_PRIVATE_ENABLE_FEATURES` and restarting
Auth; do not downgrade the database or change public Auth credentials. Deployment
Secret objects and certificate issuance belong to Codex2; these file-path variables
do not imply that any Secret has been provisioned.

### Simulated receipts

The membership page uses two fixed demo cards. Card details stay in the browser.
The authenticated self read returns up to 50 recent checkout receipts from
membership_audit. Checkout returns its original receipt even on a retry after
revocation. Use current membership and TrackAccess for authorization.
