#!/usr/bin/env bash
# Disposable owning-database fixture only. No database URL or managed context.
set -euo pipefail
set +x
cd "$(dirname "$0")/.."
[[ -z "${DOCKER_HOST:-}" && -z "${DOCKER_TLS_VERIFY:-}" &&
    $(docker context inspect default --format '{{.Endpoints.docker.Host}}') == unix:///var/run/docker.sock ]] || exit 1
fixture=
cleanup() {
    [[ -z "$fixture" ]] || docker --context default stop "$fixture" >/dev/null
}
trap cleanup EXIT
docker --context default build -q -f infra/postgres/migrations.Dockerfile -t astracode-migrations:integration . >/dev/null
fixture=$(docker --context default run -d --rm --network none --tmpfs /var/lib/postgresql/data \
    -e POSTGRES_HOST_AUTH_METHOD=trust --label astracode.disposable.content-tracks=true postgres:15.6-alpine)
for _ in {1..60}; do
    if docker --context default exec "$fixture" pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1; then break; fi
    sleep .5
done
# The retained inventory verifier is evidence for the original content-track
# cutover's exact Problem v2 and Submission v1 schemas.
for owner in problem submission; do
    case "$owner" in
        problem) version=2 ;;
        submission) version=1 ;;
    esac
    docker --context default exec "$fixture" createdb -U postgres "${owner}_inventory_fixture"
    docker --context default run --rm --network "container:$fixture" --entrypoint goose astracode-migrations:integration \
        -dir "/migrations/$owner" postgres "host=127.0.0.1 user=postgres dbname=${owner}_inventory_fixture sslmode=disable" up-to "$version"
done
python3 scripts/content-track-inventory/test_fixture.py "$fixture"
