#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
fixture=$(docker run --rm -d --publish 127.0.0.1::5432 --tmpfs /var/lib/postgresql/data:rw,nosuid,nodev \
    --label astracode.disposable.postgres-suite=analytics -e POSTGRES_PASSWORD -e POSTGRES_DB=analytics_fixture postgres:15.6-alpine)
trap 'docker stop "$fixture" >/dev/null' EXIT
for _ in {1..60}; do
    if docker exec "$fixture" pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1; then break; fi
    sleep .5
done
goose=ghcr.io/pressly/goose:v3.30.0@sha256:be517314f6a530e7e8eb2b026e3607b05ca92742a791e64fb79901d9618f2236
PGPASSWORD=$POSTGRES_PASSWORD docker run --rm --network "container:$fixture" -e PGPASSWORD \
    -v "$PWD/services/analytics/migrations:/migrations:ro" --entrypoint goose "$goose" -dir /migrations postgres \
    "host=127.0.0.1 user=postgres dbname=analytics_fixture sslmode=disable" up
password=$(openssl rand -hex 24)
docker exec -i "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d analytics_fixture <<SQL
CREATE ROLE analytics_test LOGIN PASSWORD '$password';
GRANT SELECT,INSERT ON analytics_receipts,analytics_activity TO analytics_test;
SQL
port=$(docker port "$fixture" 5432/tcp)
ASTRA_ANALYTICS_FIXTURE="postgres://analytics_test:$password@$port/analytics_fixture?sslmode=disable" \
    go test -count=1 -v ./services/analytics/internal/adapter/outbound/postgres -run '^TestActivityPostgres$'
