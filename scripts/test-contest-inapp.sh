#!/usr/bin/env bash
# Synthetic, disposable Notification 6. No external listener or delivery service.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
work=$(mktemp -d /tmp/contest-inapp.XXXXXXXX)
db=
cleanup() {
  if [[ -n "$db" ]]; then docker stop "$db" >/dev/null; fi
  if [[ -d "$work" ]]; then find "$work" -depth -delete; fi
}
trap cleanup EXIT
mkdir "$work/socket" "$work/sql"
# Parent directory stays private while the container creates its socket.
chmod 0777 "$work/socket"
cp services/notification/migrations/*.sql services/notification/migrations/admission/*.sql "$work/sql/"
db=$(docker run -d --rm --network none --memory 384m --cpus 1 --pids-limit 128 \
  -v "$work/socket:/var/run/postgresql" -v "$work/sql:/sql:ro" \
  -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=notification_db \
  postgres:15.6-alpine@sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec \
  -c listen_addresses='')
for _ in {1..45}; do
  if docker exec "$db" sh -c 'test "$(cat /proc/1/comm)" = postgres && pg_isready -U postgres -d notification_db' >/dev/null; then break; fi
  sleep 1
done
docker run --entrypoint /usr/local/bin/goose --rm --network none --user "$(id -u):$(id -g)" --cap-drop ALL --security-opt=no-new-privileges \
  -v "$work/socket:/var/run/postgresql" -v "$work/sql:/sql:ro" \
  ghcr.io/pressly/goose@sha256:be517314f6a530e7e8eb2b026e3607b05ca92742a791e64fb79901d9618f2236 \
  -dir /sql postgres 'host=/var/run/postgresql user=postgres dbname=notification_db sslmode=disable' up-to 6
docker exec -i "$db" psql -X -v ON_ERROR_STOP=1 -U postgres -d notification_db <<'SQL'
CREATE ROLE contest_inapp_test LOGIN;
CREATE ROLE contest_writer_test LOGIN;
GRANT SELECT,INSERT,UPDATE ON event_receipts,effect_receipts,transport_dispositions,recipient_state,
 channel_deliveries,delivery_attempts,reminder_fact_aliases,attempt_evidence TO contest_inapp_test;
GRANT SELECT ON inbox_items,notification_inapp_admissions,event_conflict_recoveries,event_conflict_incidents TO contest_inapp_test;
GRANT EXECUTE ON FUNCTION notification_lock_position(text,integer,bigint) TO contest_inapp_test;
GRANT EXECUTE ON FUNCTION notification_admit_inapp TO contest_writer_test;
SQL
CONTEST_INAPP_SOCKET="$work/socket" go test -race -count=1 -timeout=60s -run '^TestInAppRuntimeRecovery$' -v ./services/notification/internal/container
