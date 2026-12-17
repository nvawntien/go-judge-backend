#!/usr/bin/env bash
set -euo pipefail
umask 077

if [[ ${GITHUB_ACTIONS:-} != true || ${RUNNER_ENVIRONMENT:-} != github-hosted ||
      ${CONTEST_DISPOSABLE_SQL_FIXTURE:-} != 1 || ! ${CONTEST_SOURCE_SHA:-} =~ ^[0-9a-f]{40}$ ]]; then
    printf '%s\n' 'Requires an authorized GitHub-hosted run and its exact Contest source SHA.' >&2
    exit 2
fi

root=$(git -C "$(dirname -- "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)
cd "$root"
if [[ $(git rev-parse HEAD) != "$CONTEST_SOURCE_SHA" || -n $(git status --porcelain) ]]; then
    printf '%s\n' 'Contest source does not match the expected clean checkout.' >&2
    exit 2
fi

image='postgres@sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec'
scratch=$(mktemp -d /tmp/astracode-contest-sql.XXXXXXXX)
socket="$scratch/socket"
container="contest-fixture-${scratch##*.}"
label="org.astracode.contest.fixture=$container"
docker_cmd=(env -i PATH="$PATH" HOME="$scratch" docker --host unix:///var/run/docker.sock)
cleanup() {
    local result=$? remaining
    timeout 10s "${docker_cmd[@]}" rm -f "$container" >/dev/null 2>&1 || true
    rm -rf -- "$scratch" || result=1
    if remaining=$(timeout 10s "${docker_cmd[@]}" ps -aq --filter "label=$label") && [[ -z $remaining && ! -e $scratch ]]; then
        printf '%s\n' 'Disposable Contest container and socket cleanup verified.'
    else
        printf '%s\n' 'Could not verify disposable Contest fixture cleanup.' >&2
        result=1
    fi
    exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

mkdir "$socket"
# The database user can create its socket inside the bind mount. The
# host-side parent directory remains private to the runner.
chmod 733 "$socket"
cat >"$scratch/pg_hba.conf" <<'HBA'
local   all               postgres                 peer
local   contest_fixture   contest_fixture_client    trust
local   all               all                      reject
host    all               all     0.0.0.0/0        reject
host    all               all     ::/0             reject
HBA
chmod 644 "$scratch/pg_hba.conf"
timeout 90s "${docker_cmd[@]}" run -d --name "$container" --label "$label" --network none --user 70:70 --read-only \
    --cap-drop ALL --security-opt no-new-privileges --pids-limit 80 --memory 256m --cpus 1 \
    --tmpfs /tmp:rw,nosuid,nodev,mode=1777 \
    --tmpfs /var/run/postgresql:rw,nosuid,nodev,uid=70,gid=70,mode=0750 \
    --tmpfs /var/lib/postgresql/data:rw,nosuid,nodev,uid=70,gid=70,mode=0700 \
    --mount "type=bind,source=$socket,target=/contest-socket" \
    --mount "type=bind,source=$scratch/pg_hba.conf,target=/contest-hba.conf,readonly" \
    -e POSTGRES_HOST_AUTH_METHOD=trust -e PGDATA=/var/lib/postgresql/data/pgdata \
    "$image" -c listen_addresses= -c unix_socket_directories=/var/run/postgresql,/contest-socket \
    -c hba_file=/contest-hba.conf -c log_statement=none -c log_min_error_statement=panic \
    -c max_connections=20 -c shared_buffers=32MB -c statement_timeout=15000 >/dev/null

admin() {
    timeout 5s "${docker_cmd[@]}" exec -i "$container" env -i PATH=/usr/local/bin:/usr/bin:/bin \
        psql -X -h /var/run/postgresql -U postgres -d postgres -v ON_ERROR_STOP=1 "$@"
}
ready=
for ((attempt = 0; attempt < 30; attempt++)); do
    # The temporary init server is a child of the entrypoint, not PID 1.
    if [[ -S "$socket/.s.PGSQL.5432" ]] &&
       [[ $(timeout 3s "${docker_cmd[@]}" exec "$container" cat /proc/1/comm 2>/dev/null) == postgres ]] &&
       admin -qAtc 'SELECT 1' >/dev/null 2>&1; then
        ready=1
        break
    fi
    sleep 1
done
if [[ -z $ready ]]; then
    printf '%s\n' 'Disposable PostgreSQL did not become ready.' >&2
    timeout 5s "${docker_cmd[@]}" inspect --format 'status={{.State.Status}} image={{.Image}} network={{.HostConfig.NetworkMode}}' "$container"
    exit 1
fi

admin -q <<'SQL'
CREATE ROLE contest_fixture_client LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE
    NOINHERIT NOREPLICATION NOBYPASSRLS CONNECTION LIMIT 12;
CREATE DATABASE contest_fixture;
REVOKE ALL ON DATABASE contest_fixture FROM PUBLIC;
GRANT CONNECT, CREATE ON DATABASE contest_fixture TO contest_fixture_client;
SQL

printf 'source %s\nimage %s\n' "$CONTEST_SOURCE_SHA" "$image"
timeout 5s "${docker_cmd[@]}" inspect --format 'resolved_image={{.Image}} network={{.HostConfig.NetworkMode}}' "$container"
admin -qAtc "SELECT current_setting('server_version'), current_setting('listen_addresses') = ''"
git ls-tree -r --name-only "$CONTEST_SOURCE_SHA" -- services/contest pkg/outbox pkg/go.mod pkg/go.sum go.work go.work.sum |
    while IFS= read -r path; do
        digest=$(git show "$CONTEST_SOURCE_SHA:$path" | sha256sum)
        printf '%s  %s\n' "${digest%% *}" "$path"
    done

cd services/contest
if [[ $(env -i PATH="$PATH" HOME="$HOME" GOTOOLCHAIN=local GOWORK=off go env GOVERSION) != go1.25.8 ]]; then
    printf '%s\n' 'The Contest campaign requires Go 1.25.8.' >&2
    exit 2
fi
timeout --kill-after=10s 6m env -i PATH="$PATH" HOME="$HOME" GOTOOLCHAIN=local GOWORK=off \
    CONTEST_DISPOSABLE_SQL_FIXTURE=1 CONTEST_SQL_SOCKET="$socket" \
    go test -mod=readonly -race -count=1 -timeout=5m -v -tags contest_sql \
    -run '^Test(Authority|Scheduler)PostgreSQL' ./internal/adapter/outbound/postgres
