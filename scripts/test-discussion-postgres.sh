#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ -z ${DOCKER_HOST:-} && $(docker context inspect default --format '{{.Endpoints.docker.Host}}') == unix:///var/run/docker.sock ]]
work=$(mktemp -d)
fixture=
cleanup() {
  [[ -z $fixture ]] || docker --context default stop "$fixture" >/dev/null
  rm -rf "$work"
}
trap cleanup EXIT
CGO_ENABLED=0 go test -c -o "$work/discussion.test" ./services/discussion/internal/adapter/outbound/postgres
chmod 755 "$work/discussion.test"
image=$(docker --context default build -q -f infra/postgres/migrations.Dockerfile .)
fixture=$(docker --context default run --rm -d --network none --tmpfs /var/lib/postgresql/data -e POSTGRES_HOST_AUTH_METHOD=trust postgres:15.6-alpine)
for _ in {1..60}; do
  if docker --context default exec "$fixture" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
  sleep .5
done
docker --context default cp infra/postgres/managed "$fixture:/tmp/managed"
docker --context default exec -i "$fixture" psql -U postgres -v ON_ERROR_STOP=1 <<'SQL'
CREATE ROLE astra_fencer NOLOGIN;
SELECT system_identifier AS expected_system_id FROM pg_control_system() \gset
\i /tmp/managed/discussion-bootstrap.sql
CREATE ROLE discussion_test LOGIN IN ROLE discussion_owner;
CREATE ROLE discussion_service LOGIN IN ROLE discussion_runtime;
SQL
docker --context default run --rm --network "container:$fixture" --entrypoint goose \
 -v "$PWD/services/discussion/migrations:/sql:ro" "$image" -dir /sql postgres "host=127.0.0.1 user=discussion_test dbname=discussion_db options='-c role=discussion_owner' sslmode=disable" up
docker --context default exec -i "$fixture" psql -U postgres -d discussion_db -v ON_ERROR_STOP=1 <<'SQL'
SELECT astra_control.allow_runtime();
DO $$ BEGIN
  IF has_table_privilege('discussion_service','discussion_posts','UPDATE')
     OR has_table_privilege('discussion_service','outbox_recovery_actions','INSERT')
     OR has_column_privilege('discussion_service','discussion_comments','body','UPDATE')
     OR has_schema_privilege('discussion_service','astra_control','USAGE')
  THEN RAISE EXCEPTION 'unexpected runtime grant'; END IF;
END $$;
SQL
docker --context default cp "$work/discussion.test" "$fixture:/tmp/discussion.test"
docker --context default exec -u postgres -e ASTRA_DISCUSSION_FIXTURE=1 "$fixture" /tmp/discussion.test -test.run '^TestDiscussionPostgres$' -test.v

# Exercise the actual Notification decoder and receipt transaction separately.
CGO_ENABLED=0 go test -c -o "$work/community.test" ./services/notification/internal/adapter/inbound/kafka
chmod 755 "$work/community.test"
docker --context default exec -i "$fixture" psql -U postgres -v ON_ERROR_STOP=1 <<'SQL'
CREATE ROLE notification_runtime NOLOGIN;
CREATE ROLE notification_service LOGIN IN ROLE notification_runtime;
CREATE ROLE notification_owner LOGIN;
CREATE DATABASE notification_db OWNER notification_owner;
SQL
mkdir "$work/migrations"
cp services/notification/migrations/*.sql services/notification/migrations/admission/*.sql services/notification/migrations-social/*.sql services/notification/migrations-community/*.sql "$work/migrations/"
chmod 755 "$work/migrations"
docker --context default run --rm --network "container:$fixture" --entrypoint goose \
 -v "$work/migrations:/sql:ro" "$image" -dir /sql postgres "host=127.0.0.1 user=notification_owner dbname=notification_db sslmode=disable" up
docker --context default exec -i "$fixture" psql -U postgres -d notification_db -v ON_ERROR_STOP=1 <<'SQL'
REVOKE TEMPORARY ON DATABASE notification_db FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO notification_runtime;
GRANT SELECT ON goose_db_version,notification_email_candidate_state,attempt_evidence TO notification_runtime;
GRANT INSERT(attempt_id), UPDATE(decision,outcome) ON notification_email_candidate_state TO notification_runtime;
GRANT UPDATE(outcome_revision,contest_committed_at,report_pending,report_next_at) ON attempt_evidence TO notification_runtime;
GRANT EXECUTE ON FUNCTION notification_lock_position(text,integer,bigint) TO notification_runtime;
GRANT SELECT ON event_conflict_incidents,event_conflict_recoveries TO notification_runtime;
GRANT SELECT,INSERT ON event_receipts,effect_receipts,inbox_items,transport_dispositions,recipient_state TO notification_runtime;
GRANT UPDATE(category) ON transport_dispositions TO notification_runtime;
GRANT UPDATE(version,followers_enabled,discussions_enabled,publications_enabled) ON recipient_state TO notification_runtime;
GRANT SELECT ON channel_deliveries,reminder_fact_aliases TO notification_runtime;
SQL
docker --context default cp docs/architecture/contracts/events "$fixture:/tmp/events"
docker --context default cp "$work/community.test" "$fixture:/tmp/community.test"
docker --context default exec -u postgres -e ASTRA_COMMUNITY_FIXTURE=1 "$fixture" /tmp/community.test -test.run '^TestCommunityPostgres$' -test.v

# Upgrade the retained Inbox in place, keeping synthetic SMTP disabled.
cp services/notification/migrations-notices/*.sql services/notification/migrations-premium-mail/00010_premium_mail.sql services/notification/migrations-design/*.sql "$work/migrations/"
docker --context default run --rm --network "container:$fixture" --entrypoint goose \
 -v "$work/migrations:/sql:ro" "$image" -dir /sql postgres "host=127.0.0.1 user=notification_owner dbname=notification_db sslmode=disable" up
docker --context default exec "$fixture" psql -U postgres -d notification_db -v ON_ERROR_STOP=1 -c "GRANT UPDATE(premium_enabled) ON recipient_state TO notification_runtime;"
if [[ ${ASTRA_LOCAL_GRADE:-0} == 1 ]]; then
  [[ -f environment/.learning/migrations/learning/00004_design.sql ]]
  scripts/learning-local.sh exec -T kafka /opt/bitnami/kafka/bin/kafka-console-consumer.sh \
    --bootstrap-server kafka:9092 --topic astracode.learning.events --partition 0 --offset earliest \
    --timeout-ms 4000 --property print.key=true 2>/dev/null |
    python3 -c 'import sys,json
for line in sys.stdin:
    if json.loads(line.split("\t",1)[1])["type"]=="astracode.learning.design-graded.v1":
        print(line,end="")' |
    docker --context default exec -i -u postgres -e ASTRA_COMMUNITY_FIXTURE=1 -e ASTRA_LOCAL_GRADE=1 "$fixture" /tmp/community.test -test.run '^TestDesignGradePostgres$' -test.v
else
  docker --context default exec -u postgres -e ASTRA_COMMUNITY_FIXTURE=1 "$fixture" /tmp/community.test -test.run '^TestDesignGradePostgres$' -test.v
fi
