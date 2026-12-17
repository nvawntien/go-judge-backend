#!/usr/bin/env bash
# Actual disposable owning-DB + Kafka integration; no application env or live host.
set -euo pipefail
set +x
umask 077
cd "$(dirname "$0")/.."
[[ -z "${DOCKER_HOST:-}" && -z "${DOCKER_TLS_VERIFY:-}" &&
  $(docker context inspect default --format '{{.Endpoints.docker.Host}}') == unix:///var/run/docker.sock ]] ||
  { echo 'Requires local default Docker engine.' >&2; exit 1; }
work=$(mktemp -d "${TMPDIR:-/tmp}/m014-durable.XXXXXXXX")
postgres_fixture=
kafka_fixture=
cleanup() {
  [[ -z "$kafka_fixture" ]] || docker rm -f "$kafka_fixture" >/dev/null
  [[ -z "$postgres_fixture" ]] || docker rm -f "$postgres_fixture" >/dev/null
}
trap cleanup EXIT
migration_image=astracode-migrations:integration
docker build -f infra/postgres/migrations.Dockerfile -t "$migration_image" . >"$work/migration-build.log" 2>&1
# All credentials below are disposable fixture values, never live credentials.
postgres_fixture=$(docker run -d --rm --publish 127.0.0.1::5432 --tmpfs /var/lib/postgresql/data:rw,nosuid,nodev \
  -e POSTGRES_PASSWORD=disposable_observability_bootstrap postgres:15.6-alpine)
ready=false
for _ in {1..60}; do
  if docker exec "$postgres_fixture" pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1; then ready=true; break; fi
  sleep .5
done
[[ "$ready" == true ]] || { echo 'PostgreSQL readiness failed.' >&2; exit 1; }
pgport=$(docker port "$postgres_fixture" 5432/tcp)
[[ "$pgport" =~ ^127\.0\.0\.1:([0-9]+)$ ]] || exit 1
export ASTRACODE_OBSERVABILITY_TEST_PGPORT=${BASH_REMATCH[1]}
docker exec "$postgres_fixture" createdb -U postgres submission_detail_test
PGPASSWORD=disposable_observability_bootstrap docker run --rm --network "container:$postgres_fixture" -e PGPASSWORD \
  --entrypoint goose "$migration_image" -dir /migrations/submission postgres \
  'host=127.0.0.1 user=postgres dbname=submission_detail_test sslmode=disable' up >"$work/migrations.log" 2>&1
docker exec -i "$postgres_fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d submission_detail_test >"$work/fixture-role.log" <<'SQL'
CREATE ROLE detail_fixture LOGIN PASSWORD 'detail_fixture';
COMMENT ON DATABASE submission_detail_test IS 'AstraCode disposable integration fixture';
REVOKE ALL ON DATABASE submission_detail_test FROM PUBLIC;
GRANT CONNECT ON DATABASE submission_detail_test TO detail_fixture;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO detail_fixture;
REVOKE INSERT, UPDATE, DELETE ON public.goose_db_version FROM detail_fixture;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA public TO detail_fixture;
SQL
kafka_port=$(python - <<'PY'
import socket
with socket.socket() as listener:
    listener.bind(('127.0.0.1', 0))
    print(listener.getsockname()[1])
PY
)
kafka_fixture=$(docker run -d --rm --hostname kafka -p "127.0.0.1:$kafka_port:9094" \
  -e KAFKA_KRAFT_CLUSTER_ID=MkU3OEVBNTcwNTJENDM2Qk \
  -e KAFKA_CFG_NODE_ID=1 -e KAFKA_CFG_PROCESS_ROLES=controller,broker \
  -e KAFKA_CFG_CONTROLLER_QUORUM_VOTERS=1@localhost:9093 \
  -e KAFKA_CFG_LISTENERS=INTERNAL://:9092,EXTERNAL://:9094,CONTROLLER://:9093 \
  -e "KAFKA_CFG_ADVERTISED_LISTENERS=INTERNAL://kafka:9092,EXTERNAL://127.0.0.1:$kafka_port" \
  -e KAFKA_CFG_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,INTERNAL:PLAINTEXT,EXTERNAL:PLAINTEXT \
  -e KAFKA_CFG_CONTROLLER_LISTENER_NAMES=CONTROLLER -e KAFKA_CFG_INTER_BROKER_LISTENER_NAME=INTERNAL \
  -e KAFKA_CFG_AUTO_CREATE_TOPICS_ENABLE=false -e KAFKA_CFG_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
  -e KAFKA_CFG_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 -e KAFKA_CFG_TRANSACTION_STATE_LOG_MIN_ISR=1 \
  -e KAFKA_HEAP_OPTS='-Xms256m -Xmx512m' bitnamilegacy/kafka:4.0.0-debian-12-r10)
ready=false
for _ in {1..60}; do
  if docker exec "$kafka_fixture" /opt/bitnami/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --list >"$work/kafka-readiness.log" 2>&1; then ready=true; break; fi
  sleep .5
done
[[ "$ready" == true ]] || { docker logs "$kafka_fixture" >"$work/kafka.log" 2>&1; echo "Kafka readiness failed: $work" >&2; exit 1; }
for topic in judge.submission.jobs judge.submission.results judge.submission.jobs.dlt judge.submission.results.dlt; do
  docker exec "$kafka_fixture" /opt/bitnami/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --create --topic "$topic" --partitions 1 --replication-factor 1 >>"$work/topics.log" 2>&1
done
export M014_DURABLE_KAFKA="127.0.0.1:$kafka_port"
export M014_DURABLE_EVIDENCE="$work"
GOTOOLCHAIN=go1.25.8 go -C services/submission test -race ./internal/adapter/outbound/persistence/postgres -run '^TestObservabilityDurablePostgresFlow$' -count=1 -v >"$work/test.log" 2>&1 ||
  { cat "$work/test.log"; echo "Fixture failed: $work" >&2; exit 1; }
if grep -q -- '--- SKIP' "$work/test.log" || ! grep -q -- '--- PASS: TestObservabilityDurablePostgresFlow ' "$work/test.log"; then echo 'Required integration was skipped.' >&2; exit 1; fi
ASTRACODE_JUDGE_DISPOSABLE_KAFKA="$M014_DURABLE_KAFKA" GOTOOLCHAIN=go1.25.8 go -C workers/judge test -race ./internal/adapter/inbound/kafka -run '^TestJudgeJobKafkaDLTCommitAndRedelivery$' -count=1 -v >"$work/dlt-test.log" 2>&1 ||
  { cat "$work/dlt-test.log"; echo "DLT integration failed: $work" >&2; exit 1; }
if grep -q -- '--- SKIP' "$work/dlt-test.log" || ! grep -q -- '--- PASS: TestJudgeJobKafkaDLTCommitAndRedelivery ' "$work/dlt-test.log"; then echo 'Required DLT integration was skipped.' >&2; exit 1; fi
cat "$work/test.log"
cat "$work/dlt-test.log"
printf 'Durable integration evidence: %s\n' "$work"
