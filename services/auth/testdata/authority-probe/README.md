# Protected Auth authority acceptance

Build from the reviewed release tree, using the existing Go workspace and
generated Auth clients. This is an operator test binary under testdata.
It is not packaged in Auth and does not change runtime registration.

```sh
GOTOOLCHAIN=go1.25.8 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -buildvcs=false \
  -o "$AUTH_PROBE_BIN" ./services/auth/testdata/authority-probe
```

Run each invocation inside the existing approved protected workload path.
Mount only the approved client identity for that invocation and the Auth server
trust root. The target and verified server name are fixed to
`auth-service.astracode-app.svc:9092` and `auth-service.astracode-app.svc`.
The operator supplies owner-private JSON input files. Account UUIDs, mailbox
addresses, credentials, recipient identifiers and continuation tokens must
never be reported in a campaign comment or an unprotected log.

| Probe mode | Caller | Owner-private inputs and required evidence |
| --- | --- | --- |
| `review` | Problem | `cases` has two distinct approved accounts, one eligible and one ineligible. Each entry supplies `author_id`, `review_id`, `revision_id`, `eligible`. Verify eligibility, request binding and fresh source time. The same Problem certificate is denied at Directory and EmailRecipient. |
| `recipient` | Notification | `cases` has two distinct approved `user_id` and `eligible` pairs. The eligible case also supplies the exact `expected_address`. Compare the mailbox in memory and check the explicit ineligible result. The same Notification certificate is denied at D01. This probe cannot send email. |
| `directory-first` | Notification | `directory_population` is the complete expected sorted UUID population from approved owning evidence, with at least two entries. Verify exact multi-page membership and store only stable request binding and page digests in a new owner-private state file. |
| `directory-replay` | Notification | Same input and owner-private state file. Run after a separately authorized restart in the same 09:00–09:15 Asia/Ho_Chi_Minh recovery window. Identical page digests prove the stable signing key and immutable pagination across restart. Record old and new pod identity and the same image externally through protected readback. |

```sh
"$AUTH_PROBE_BIN" -mode review -ca "$AUTH_CA" -cert "$WORKLOAD_CERT" \
  -key "$WORKLOAD_KEY" -input "$APPROVED_REVIEW_INPUT"
"$AUTH_PROBE_BIN" -mode recipient -ca "$AUTH_CA" -cert "$WORKLOAD_CERT" \
  -key "$WORKLOAD_KEY" -input "$APPROVED_RECIPIENT_INPUT"
"$AUTH_PROBE_BIN" -mode directory-first -ca "$AUTH_CA" -cert "$WORKLOAD_CERT" \
  -key "$WORKLOAD_KEY" -input "$APPROVED_DIRECTORY_INPUT" -state "$PRIVATE_REPLAY_STATE"
"$AUTH_PROBE_BIN" -mode directory-replay -ca "$AUTH_CA" -cert "$WORKLOAD_CERT" \
  -key "$WORKLOAD_KEY" -input "$APPROVED_DIRECTORY_INPUT" -state "$PRIVATE_REPLAY_STATE"
```

Switch protected workload identity between the first and second commands.
The last command must follow the authorized restart. The probe does not change
the clock, fabricate any eligibility or retry failed calls. It exercises the
existing RPCs without activating a Digest scheduler or an Email worker.

## SQL readback

Use the protected, TLS-verified connection profile for each actual login. Run
`privileges.sql` with `psql -X -v ON_ERROR_STOP=1 -v expected_login=APPROVED_LOGIN`
and `-f` set to this file. Supply the connection through the protected profile,
never argv or output. For example, use the operator's existing non-secret libpq
service selector. Repeat under `auth_review_account_service`,
`auth_email_recipient_service` and `auth_directory_service`. The check returns a
fixed PASS line and reads no account or snapshot records. Preserve the actual
profile's read-only/read-write settings. Review and Email must stay read-only,
and Directory must use the writable Auth primary.

## Protected operation sequence

1. Pin the paired integration heads, release/image digest, official Auth
   migration input hashes and the reviewed bootstrap, grant, Secret loader and
   selected-component source. Bind the target's system ID, protected operator,
   workload certificate references, approved account/census fixtures and
   Directory witness window in the owner authorization. Confirm the existing
   public login and Membership smoke baseline without taking account data out
   of the protected environment.
2. Use the reviewed Auth-private mode of the existing managed bootstrap helper
   with the exact target system ID and private credential directory. Provision
   the three independent logins before the existing managed grant step.
   Confirm exact role names and no owner, public runtime or peer memberships.
3. Apply the reviewed migration and grant phase through the existing protected
   path. Preserve released migrations 00001–00002. Verify Goose 3 and run the
   readback above as each actual private login. The Directory signing key is
   retained across rollout, replica changes and restart.
4. Confirm the approved `auth-private-runtime` Secret object and named loader
   access before provisioning. Use the existing App Secret loader's reviewed
   Auth-private operation to populate it. Select the reviewed
   S2 component and normal GitOps release through the protected operator.
   Verify observed image digest, process readiness, the exact private listener
   and absence of public routing. Keep Digest scheduling and Email sending off.
5. Run the workload probes and the existing authenticated public Auth/login
   and Membership smoke under their own approved test identities. Preserve
   immutable input references, timestamps, PASS/FAIL and exact observed image
   and rollout references. Retain the protected replay-state file privately.
   The authorized restart must not rotate signing material or create a
   replacement request after expiry.

This packet supplies no managed authorization, role credential or policy bypass.
The completed five-group local Auth SQL/mTLS receipt is separate.
