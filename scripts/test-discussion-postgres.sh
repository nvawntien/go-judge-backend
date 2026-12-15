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
docker --context default exec -i "$fixture" psql -U postgres -v ON_ERROR_STOP=1 <<'SQL'
CREATE ROLE discussion_test LOGIN;
CREATE DATABASE discussion_test OWNER discussion_test;
SQL
docker --context default run --rm --network "container:$fixture" --entrypoint goose \
 -v "$PWD/services/discussion/migrations:/sql:ro" "$image" -dir /sql postgres "host=127.0.0.1 user=discussion_test dbname=discussion_test sslmode=disable" up
docker --context default cp "$work/discussion.test" "$fixture:/tmp/discussion.test"
docker --context default exec -u postgres -e ASTRA_DISCUSSION_FIXTURE=1 "$fixture" /tmp/discussion.test -test.run '^TestDiscussionPostgres$' -test.v
