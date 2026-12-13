# S2 private Submission review-solve binding

This component is unselected. Render it after `on-demand`, `auth-private`, and
`kafka-authenticated` when preparing the S2 release. It uses the existing Kafka
component's Pod supplemental group for the read-only mode 0440 TLS projections.
It supplies Problem's client bindings for both authorities. Auth uses the existing
private listener at `auth-service.astracode-app.svc:9092` and verifies the same
Problem workload identity as Submission. The owning release must provision both
trust roots and verify the dedicated certificate against both authorities.
This component leaves `PROBLEM_COMMUNITY_ENABLED` unset.

Submission listens on TCP 9092 through its existing ClusterIP Service. The
paired policies allow only the Problem workload in `astracode-app` to reach that
listener. Problem verifies the server name `submission-service.astracode-app.svc`.
Submission verifies the client certificate and authorizes the configured Problem
SPIFFE URI for the review-solve RPC.

Provision these existing-role and certificate bindings through the protected
operator path before selecting the component.

| Secret | Keys and required inputs |
| --- | --- |
| `submission-review-solve-runtime` | `SUBMISSION_PRIVATE_REVIEW_DATABASE_URL` uses the dedicated read-only `submission_review_solve_service` login on `submission_db`, `sslmode=verify-full` and `sslrootcert=/run/astra/pg-ca/ca.crt`. `SUBMISSION_PRIVATE_PROBLEM_URI` is the exact SPIFFE URI in the Problem Community client certificate. `tls.crt` and `tls.key` are Submission's server chain and key. The chain covers the pinned Service DNS name. `client-ca.crt` trusts that Problem client. |
| `problem-community-client-tls` | `tls.crt` and `tls.key` are Problem's dedicated Community client chain and key. `auth-ca.crt` trusts the Auth private server and `submission-ca.crt` trusts the Submission review-solve server. |
| `postgres-public-ca` | The existing `ca.crt` key mounts read-only into Submission at `/run/astra/pg-ca/ca.crt`. |

The release must also provide the role's existing managed grants and the
separately reviewed Auth bindings before enabling the complete Community flow.
