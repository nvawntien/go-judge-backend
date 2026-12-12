# Notification SMTP attempt

`NewSMTP` implements the existing `MailTransport` port with the unchanged shared
transport from PR102. `container.NewEmailController` composes it with the existing
durable controller, owning store, recipient resolver and clock. Neither constructor
registers a worker or enables the server's feature flags.

The controller must commit its winning launch intent before invoking this adapter.
The adapter starts the trusted `smtp-attempt` binary once, passes transient input
through stdin, bounds the exchange by the earlier caller/configured deadline, and
kills/joins the process group on cancellation. Output contains only a bounded outcome
and failure boolean; raw SMTP errors and child stderr never leave the helper. Lost
output or abnormal exit is indeterminate. A reported positive DATA reply survives a
later QUIT failure. There is no retry inside the helper or adapter.

Build the helper from the Notification module with the existing Go1.25.8 toolchain:

```sh
GOTOOLCHAIN=go1.25.8 go build -trimpath -o /approved/output/smtp-attempt ./cmd/smtp-attempt
```

The normal service image must package that executable through its existing build;
there is no standalone deployment. `NOTIFICATION_SMTP_HELPER_PATH` must identify the
trusted absolute executable path, proposed `/app/smtp-attempt`. The image build and
runtime secret binding stay with their existing owners.

`LoadConfig` reads only separately scoped Notification settings:

| Environment variable | Requirement |
|---|---|
| `NOTIFICATION_SMTP_HOST` | Approved relay hostname; no whitespace/control input |
| `NOTIFICATION_SMTP_PORT` | 1–65535 |
| `NOTIFICATION_SMTP_SECURITY` | Managed `tls` or `starttls`, certificate verified |
| `NOTIFICATION_SMTP_USERNAME`, `NOTIFICATION_SMTP_PASSWORD` | Both required for managed TLS; separate from Auth credentials |
| `NOTIFICATION_SMTP_FROM`, `NOTIFICATION_SMTP_FROM_NAME` | Bare sender mailbox and display name without header injection |
| `NOTIFICATION_SMTP_TIMEOUT` | Positive Go duration, at most 30s; caller/grant can shorten it |
| `NOTIFICATION_SMTP_HELPER_PATH` | Trusted absolute executable path |

Unauthenticated `none` is restricted to literal loopback addresses for controlled
fixtures. Configuration values, transient mailbox/body and stdin payload must not
be logged or persisted. No credentials belong in examples, issues or argv.

Local tests use synthetic `example.invalid` mailboxes and a scripted loopback relay.
They exercise the actual compiled helper, accepted/rejected/lost DATA/QUIT replies,
deadlines, cancellation, socket closure, kill/reap and replay. These tests do not
prove managed relay quota, reserved Auth capacity, approved clock skew or mailbox
receipt. Real external smoke requires the existing authorized-recipient/secret
channel; no test here sends externally. Managed activation remains off pending the
native recipient client, promoted owning schema, private identity/security,
physical fencing acceptance, quotas and the deployment owner's configuration.
