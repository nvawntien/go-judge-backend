#!/usr/bin/env bash
# Disposable owning-database evidence only. Never accepts a database URL.
set -euo pipefail
set +x
cd "$(dirname "$0")/.."
[[ -z "${DOCKER_HOST:-}" && -z "${DOCKER_TLS_VERIFY:-}" &&
    $(docker context inspect default --format '{{.Endpoints.docker.Host}}') == unix:///var/run/docker.sock ]] || exit 1
work=$(mktemp -d /tmp/m103-migration.XXXXXXXX)
image="astracode-content-tracks-migration:fixture-$$"
fixture=
cleanup() {
    [[ -z "$fixture" ]] || docker --context default stop "$fixture" >/dev/null
    docker --context default image rm "$image" >/dev/null 2>&1 || true
    rm -rf "$work"
}
trap cleanup EXIT
docker --context default build -q -f infra/postgres/migrations.Dockerfile -t "$image" . >/dev/null
fixture=$(docker --context default run -d --rm --network none --tmpfs /var/lib/postgresql/data \
    -e POSTGRES_HOST_AUTH_METHOD=trust --label astracode.disposable.content-tracks=true postgres:15.6-alpine)
for _ in {1..60}; do
    if docker --context default exec "$fixture" pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1; then break; fi
    sleep .5
done
# A private shared network namespace has loopback only; no published listener.
psql() { docker --context default exec -i "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d problem_fixture "$@"; }
goose() {
    docker --context default run --rm --network "container:$fixture" --entrypoint goose "$image" \
        -dir /migrations/problem postgres 'host=127.0.0.1 user=postgres dbname=problem_fixture sslmode=disable' "$@"
}
docker --context default exec "$fixture" createdb -U postgres problem_fixture
goose up-to 1
psql <<'SQL'
INSERT INTO problems(title_slug,title,description,difficulty,time_limit,memory_limit,author_id,is_hidden,deleted_at)
SELECT 'fixture-'||n,'Fixture','Synthetic statement','easy',2.5,128,'synthetic-author',n%2=0,CASE WHEN n>2 THEN now() END FROM generate_series(1,4) n;
INSERT INTO tags(name,slug) VALUES ('Fixture','fixture');
INSERT INTO problem_tags VALUES (1,1);
INSERT INTO test_cases(problem_id,zip_object_key,test_count,version) VALUES (1,'synthetic/immutable.zip',1,1);
SQL
before=$(psql -Atc "SELECT md5(string_agg(to_jsonb(p)::text,',' ORDER BY id)) FROM problems p")
packages=$(psql -Atc "SELECT md5(string_agg(to_jsonb(t)::text,',' ORDER BY id)) FROM test_cases t")
goose up
[[ $(psql -Atc "SELECT md5(string_agg((to_jsonb(p)-'track')::text,',' ORDER BY id)) FROM problems p") == "$before" ]]
[[ $(psql -Atc "SELECT md5(string_agg(to_jsonb(t)::text,',' ORDER BY id)) FROM test_cases t") == "$packages" ]]
psql <<'SQL'
DO $$ BEGIN
 IF (SELECT count(*) FROM problems WHERE track='dsa') <> 4 THEN RAISE EXCEPTION 'backfill'; END IF;
 IF (SELECT count(*) FROM pg_constraint WHERE conname IN ('problems_track_supported','problems_track_dsa_only')) <> 2 THEN RAISE EXCEPTION 'missing CHECK'; END IF;
 BEGIN UPDATE problems SET track='beyond-leetcode' WHERE id=1; RAISE EXCEPTION 'premium stored'; EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN UPDATE problems SET track='system-design' WHERE id=1; RAISE EXCEPTION 'unknown stored'; EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN UPDATE problems SET track=NULL WHERE id=1; RAISE EXCEPTION 'null stored'; EXCEPTION WHEN not_null_violation THEN NULL; END;
END $$;
SQL
ledger=$(psql -Atc 'SELECT md5(string_agg(to_jsonb(g)::text,'"'"','"'"' ORDER BY id)) FROM goose_db_version g')
goose up
[[ $(psql -Atc 'SELECT md5(string_agg(to_jsonb(g)::text,'"'"','"'"' ORDER BY id)) FROM goose_db_version g') == "$ledger" ]]
# Test-only fixture exception: never available to runtime/seed tooling.
psql -c "ALTER TABLE problems DROP CONSTRAINT problems_track_dsa_only; UPDATE problems SET track='beyond-leetcode' WHERE id=1;" >/dev/null
if goose down >"$work/down.log" 2>&1; then echo 'unsafe rollback succeeded' >&2; exit 1; fi
psql -c "UPDATE problems SET track='dsa'; ALTER TABLE problems ADD CONSTRAINT problems_track_dsa_only CHECK(track='dsa');" >/dev/null
goose down
[[ $(psql -Atc "SELECT md5(string_agg(to_jsonb(p)::text,',' ORDER BY id)) FROM problems p") == "$before" ]]
goose up
# Failed later SQL rolls back both DDL and ledger, leaving the owning version intact.
cp services/problem/migrations/*.sql "$work/"
cat > "$work/00003_fixture_failure.sql" <<'SQL'
-- +goose Up
CREATE TABLE fixture_must_rollback(id int);
SELECT 1/0;
-- +goose Down
DROP TABLE fixture_must_rollback;
SQL
if docker --context default run --rm --network "container:$fixture" -v "$work:/fixture:ro" --entrypoint goose "$image" -dir /fixture postgres 'host=127.0.0.1 user=postgres dbname=problem_fixture sslmode=disable' up >"$work/failure.log" 2>&1; then exit 1; fi
[[ $(psql -Atc "SELECT to_regclass('fixture_must_rollback') IS NULL") == t ]]
[[ $(psql -Atc 'SELECT max(version_id) FROM goose_db_version WHERE is_applied') == 2 ]]
# Fresh startup, repeat and old writer omission: classification fence is not author intent.
psql -c 'DROP DATABASE IF EXISTS fresh_fixture;' >/dev/null
docker --context default exec "$fixture" createdb -U postgres fresh_fixture
docker --context default run --rm --network "container:$fixture" --entrypoint goose "$image" -dir /migrations/problem postgres 'host=127.0.0.1 user=postgres dbname=fresh_fixture sslmode=disable' up
psql -c "INSERT INTO problems(title_slug,title,description,difficulty,time_limit,memory_limit,author_id) VALUES('old-writer','Fixture','Synthetic','easy',1,128,'synthetic-author');" >/dev/null
[[ $(psql -Atc "SELECT track FROM problems WHERE title_slug='old-writer'") == dsa ]]
echo 'PASS content-track migration: existing/fresh, preserved rows/packages, CHECKs, repeat, failure rollback, guarded down and old-writer omission.'
