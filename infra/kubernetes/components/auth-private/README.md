# Auth private authorities on S2

Select this component only in the S2 staging overlay after the protected
provisioning flow has created the dedicated roles and installed the
release-bound `auth-private-runtime` Secret. The checked-in staging and
testing overlays do not select it. The profile uses the existing Auth
private gRPC listener and adds port 9092 to the existing Auth ClusterIP.
Problem and Notification are the allowed workload paths to that port.
Public HTTP and gRPC keep their existing service ports and credentials.

The protected Secret holds the following environment keys.

| Key | Owning credential or identity |
| --- | --- |
| `AUTH_PRIVATE_REVIEW_DATABASE_URL` | `auth_review_account_service`, read-only ReviewAccount |
| `AUTH_PRIVATE_DIRECTORY_DATABASE_URL` | `auth_directory_service`, writable-primary Directory |
| `AUTH_PRIVATE_DATABASE_URL` | `auth_email_recipient_service`, read-only Email recipient |
| `AUTH_PRIVATE_PROBLEM_URI` | Verified Problem workload SPIFFE URI |
| `AUTH_PRIVATE_NOTIFICATION_URI` | Verified Notification workload SPIFFE URI |

All three DSNs target `auth_db` and use verified PostgreSQL TLS with
`/run/astra/pg-ca/ca.crt` from the existing `postgres-public-ca` Secret.
Each runtime login requires its own credentials and its existing owning
grants. Provision the logins before applying the Auth managed grant step.

The same protected Secret projects only `tls.crt`, `tls.key`, `client-ca.crt`
and `directory-signing-key` under `/run/astra/auth-private`. The Auth server
certificate must cover `auth-service.astracode-app.svc`. Problem and
Notification use their respective client certificates and verify that server
identity. The Directory key is a base64-encoded 32-byte value that stays
stable across restarts and replicas. The Auth container stays non-root and
reads these group-owned files through the Pod's supplemental group 2000.

Select and roll out this component through the existing staging release and
admission path. Both the Auth Deployment and its approved PodTemplate receive
the same private bindings. Validate the three private authorities with the
actual running executable before using them in Problem or Notification. This
profile leaves Digest scheduling and Email delivery to their owning selection.
