# Contest staging candidate

Run `python3 scripts/release/contest_candidate.py` from the repository root
with the repository's kustomize on PATH. It renders the existing S2 overlay
with the standard Envoy generator, Auth private services, authenticated Kafka,
Notification moderation and Contest. This is an offline check. The unselected
image and zero replicas deliberately prevent rollout. Keep the existing
release checks and Argo ownership. The protected publisher builds the
v4 inventory from exact-source CI. The staging updater verifies the receipt
and returns `selected=false` before requesting a write token. Keep the current
GitOps snapshot until a separately authorized S2 selection binds the protected
source and tested digests. Preserve the
previously selected Quiz and membership routes. Do not apply this output.

For protected publisher preparation run
`python3 -B scripts/release/contest_candidate.py --package /path/to/extracted/migrations`
in the exact source checkout. Supply the extracted `/migrations` directory
from the candidate image. This also checks the render, all owner SQL hashes,
target versions, catalog inventory and build inputs. The JSON describes
additional build arguments for the existing publisher. It grants no authority
to publish or deploy. Compare the retained catalog prefixes with the previous
verified package before promotion.

Use the managed migration image with `RELEASE_PROFILE=4`. The default v3
inventory is unchanged. V4 includes Auth 4, Problem 9, Submission 2,
Notification 6 and Contest 2. Use protected bootstrap-host with version 4
and its separate private selections for auth and notification. Deliver
auth-rating and notification-admission through the existing private credential
loader. Verify cluster identity, fingerprints, quiescence and the fenced
Goose job before activation. Use the existing migration role and grant checks.

The runtime secret supplies CONTEST_DATABASE_URL with verified PostgreSQL
TLS and REDIS_URL for revocation. Mount competition identities with cert.pem,
key.pem and ca.pem. Server SANs must match the service DNS names. Bind the
five URI references to issued workload identities. Supply the two approved
UTC bounds and exact Envoy peer CIDRs through competition-release. Preserve
the paired ingress and egress rules. Provision kafka-contest-tls and authorize
Contest to publish astracode.contest.events and consume astracode.submission.events
as contest-standings-v1. Allow Submission to publish the latter and the dedicated
judge.submission.jobs.contest topic. Keep the existing Judge consumer group and
one shared Worker pool. Allow notification-reminder-v1 to read only its Contest
topic for this integration. Verify topic metadata and ACLs before producers start.

## One authorized S2 campaign

1. Confirm the deployment revision, operational grant, synthetic accounts,
   resources, traffic caps, stop thresholds and isolated SMTP sink. Restrict
   delivery to an isolated synthetic population and a sink-only relay. Do not
   select execution on a database with unreviewed pending obligations.
2. Select the standard scheduler and independently authorize Notification
   email and InApp admission. Use the existing SMTP helper and Auth recipient
   identity. Mount NOTIFICATION_ADMISSION_DATABASE_URL for the separate
   execute-only login. NOTIFICATION_ADMISSION_CLOCK_FILE must come from a trusted
   primary clock monitor with RFC3339 CheckedAt and ValidUntil fields, lifetime
   at most 30 seconds and positive Skew in nanoseconds. Missing or stale
   observations block admission. Keep reports running through recovery.
3. Schedule one 90-minute round with four reserved exercises. Register the
   synthetic cohort. Confirm Inbox entries and sink messages for eligible
   recipients and both durable channel acknowledgements. Check replay and a
   denied recipient. Verify the pre-start statement boundary.
4. During the round run tools/benchmark/api/contest.js once with k6 in the
   approved environment. Supply S2_LOAD_APPROVAL, CONTEST_ID, ARRIVALS_PER_SECOND,
   DURATION_SECONDS, MAX_VUS, MAX_POLLS, MAX_SUBMISSIONS, MAX_REQUESTS and
   DRAIN_SECONDS explicitly. SYNTHETIC_FIXTURE names a private JSON file with
   synthetic set to true, contest_id and one users entry per arrival. Each
   has cookies.access_token, lane (practice or contest), numeric problem_id,
   language, source_code and expected (ACCEPTED or WRONG_ANSWER). Interleave
   the two lanes. Use green and failing submissions. Keep tokens out of logs.
   Compare arrivals, dropped iterations, accepted requests, terminal results,
   latency by lane, sandbox saturation, lag, outbox drain and practice progress.
   Stop on approved thresholds or any authorization or isolation failure.
5. Check standings and penalties, close denial, one rating application and
   matching profile history after restart. Compare eligible recipients with
   frozen Auth history and both policy bindings. Verify no duplicate effects.
   Stop new admissions and scheduling on failure. Drain authorized work,
   retain evidence and offsets, and recover with compatible images. Never
   downgrade the forward-only schemas. Remove synthetic access and temporary
   delivery permissions after the campaign.
