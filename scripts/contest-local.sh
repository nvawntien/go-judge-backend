#!/usr/bin/env bash
# Isolated local Compose project. Does not reuse or delete ordinary development volumes.
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
dir=environment/.contest
combined=false
if [[ ${1:-} == --with-learning ]]; then
  combined=true
  dir=environment/.learning/competition
  [[ -f environment/.learning/base.yml ]] || { echo 'Prepare and start Learning first.' >&2; exit 1; }
fi
mkdir -p "$dir"
if ! "$combined"; then
  for f in postgres redis service; do
    [[ -f environment/$f.env ]] || cp "environment/$f.env.example" "environment/$f.env"
  done
  (
    unset JWT_ACCESS_SECRET
    set -a
    source environment/service.env
    JWK_OUTPUT_PATH=envoy/symmetric.json go run envoy/gen_jwk.go
  )
fi
if [[ ! -f $dir/database.env ]]; then
  printf 'GOOSE_DBSTRING=postgres://contest_app:%s@postgres:5432/contest_db?sslmode=disable\n' "$(openssl rand -hex 24)" >"$dir/database.env"
fi
(
  source "$dir/database.env"
  if "$combined"; then source environment/.learning/redis.env; else source environment/service.env; fi
  if [[ ! -f $dir/release.env ]]; then
    printf 'CONTEST_POLICY_START=%s\nCONTEST_POLICY_END=%s\n' "$(date -u +%FT%TZ)" "$(date -u -d '+30 days' +%FT%TZ)" >"$dir/release.env"
  fi
  cat "$dir/release.env"
  printf 'CONTEST_DATABASE_URL=%s\n' "$GOOSE_DBSTRING"
  REDIS_PASSWORD="$REDIS_PASSWORD" python3 -c 'import os,urllib.parse;print("REDIS_URL=redis://:"+urllib.parse.quote(os.environ["REDIS_PASSWORD"],safe="")+"@redis:6379/0")'
) >"$dir/runtime.env"
if [[ ! -s $dir/submission/cert.pem || ! -s $dir/auth/cert.pem || ! -s $dir/ca.pem ]] || ! openssl x509 -in "$dir/ca.pem" -checkend 86400 -noout >/dev/null; then
  openssl req -x509 -nodes -newkey ec -pkeyopt ec_paramgen_curve:P-256 -days 30 -subj /CN=local-contest-ca -keyout "$dir/ca.key" -out "$dir/ca.pem"
  for service in contest problem auth submission; do
    target=$dir/$service
    mkdir -p "$target"
    cp "$dir/ca.pem" "$target/"
    openssl req -nodes -newkey ec -pkeyopt ec_paramgen_curve:P-256 -subj "/CN=$service-service" -keyout "$target/key.pem" -out "$dir/request"
    printf 'subjectAltName=DNS:%s-service,URI:spiffe://astracode.local/%s\n' "$service" "$service" >"$dir/extensions"
    openssl x509 -req -in "$dir/request" -CA "$dir/ca.pem" -CAkey "$dir/ca.key" -days 30 -extfile "$dir/extensions" -out "$target/cert.pem"
    uid=100
    [[ $service == contest ]] && uid=65532
    setfacl -m "u:$uid:rx" "$target"
    setfacl -m "u:$uid:r" "$target"/*.pem
  done
fi
if "$combined"; then
  python3 envoy/generate.py --learning --membership --contest --output-dir "$dir/envoy"
  chmod 644 "$dir/envoy/envoy.yaml"
  sed -i 's@http://localhost:3000@http://127.0.0.1:3100@g' "$dir/envoy/envoy.yaml"
  python3 - "$dir" <<'PYTHON'
import sys, yaml
from pathlib import Path
d=Path(sys.argv[1])
text=Path("environment/contest.compose.yml").read_text()
overlay=yaml.safe_load(text.replace("environment/.contest",str(d)).replace('172.30.247.', '172.30.246.'))
services=overlay['services']
del services['problem-service']['build']
del services['contest-service']['build']['args']
env=services['contest-service']['environment']
del env['CONTEST_LOCAL_UNSUPPORTED_F22_AND_DQ'],env['CONTEST_LOCAL_REMINDER_FACTS']
env.update(CONTEST_DQ_POLICY='unsupported-disqualification-release-v1',
           CONTEST_F22_POLICY='unsupported-f22-release-v1',CONTEST_REMINDER_FACTS='false')
(d/'overlay.yml').write_text(yaml.safe_dump(overlay))
PYTHON
else
  python3 envoy/generate.py --contest --output-dir "$dir/envoy"
  chmod 644 "$dir/envoy/envoy.yaml"
  sed 's/container_name: judge_/container_name: contest_local_/;s/"8080:8080"/"127.0.0.1:8080:8080"/' docker-compose.yml >"$dir/base.yml"
fi
if [[ ! -f $dir/auth.env ]]; then
  printf 'LOCAL_AUTH_RUNTIME_PASSWORD=%s\nLOCAL_AUTH_RATING_PASSWORD=%s\n' "$(openssl rand -hex 24)" "$(openssl rand -hex 24)" >"$dir/auth.env"
fi
if "$combined"; then
  compose=(scripts/learning-local.sh --env-file "$dir/auth.env" -f "$dir/overlay.yml")
  # Never select a different mapping on a retained registry.
  [[ $("${compose[@]}" exec -T postgres sh -ec 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d submission_db -At' <<'SQL'
SELECT NOT EXISTS (SELECT FROM outbox_streams WHERE mapping_version <> 'submission-judged.v2')
 AND NOT EXISTS (SELECT FROM outbox_publications WHERE state <> 'PUBLISHED')
 AND NOT EXISTS (SELECT FROM submissions WHERE status='PENDING');
SQL
  ) == t ]] || { echo 'Drain and reconcile the existing registry and pending submissions first.' >&2; exit 1; }
else
  compose=(docker compose --env-file "$dir/auth.env" --project-directory "$PWD" -p contest -f "$dir/base.yml" -f environment/contest.compose.yml --profile dev --profile worker)
fi
"${compose[@]}" up -d --wait postgres
# Only provision the owning database and role. Goose owns the entire schema.
(
  source "$dir/database.env"
  password=${GOOSE_DBSTRING#*contest_app:}
  printf "\\set password '%s'\n" "${password%%@*}"
  cat <<'SQL'
SELECT format('CREATE ROLE contest_app LOGIN PASSWORD %L', :'password') WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname='contest_app') \gexec
SELECT 'CREATE DATABASE contest_db OWNER contest_app' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname='contest_db') \gexec
REVOKE CONNECT ON DATABASE contest_db FROM PUBLIC;
SQL
) | "${compose[@]}" exec -T postgres sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d postgres'
"${compose[@]}" build migrate
"${compose[@]}" run --rm --no-deps migrate
(
  source "$dir/auth.env"
  printf "\\set runtime '%s'\n\\set reader '%s'\n" "$LOCAL_AUTH_RUNTIME_PASSWORD" "$LOCAL_AUTH_RATING_PASSWORD"
  cat <<'SQL'
SELECT format('CREATE ROLE auth_contest_runtime LOGIN PASSWORD %L', :'runtime') WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname='auth_contest_runtime') \gexec
SELECT format('CREATE ROLE auth_rating_reader LOGIN PASSWORD %L', :'reader') WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname='auth_rating_reader') \gexec
GRANT CONNECT ON DATABASE auth_db TO auth_contest_runtime, auth_rating_reader;
GRANT USAGE ON SCHEMA public TO auth_contest_runtime, auth_rating_reader;
GRANT SELECT ON goose_db_version TO auth_contest_runtime, auth_rating_reader;
GRANT SELECT, INSERT, UPDATE, DELETE ON users TO auth_contest_runtime;
GRANT SELECT, INSERT ON membership_audit TO auth_contest_runtime;
GRANT SELECT (id, is_active, is_suspended) ON users TO auth_rating_reader;
GRANT SELECT ON auth_account_state_coverage, auth_account_state_facts, auth_rating_account_snapshots TO auth_rating_reader;
GRANT INSERT ON auth_rating_account_snapshots TO auth_rating_reader;
SQL
) | "${compose[@]}" exec -T postgres sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d auth_db'
if "$combined"; then
  "${compose[@]}" build contest-migrate contest-service submission-service problem-service learning-service
  "${compose[@]}" up -d --wait envoy judge-worker
  exit
fi
"${compose[@]}" up -d --build
"${compose[@]}" up -d --no-deps --force-recreate envoy
if [[ ! -e $dir/accounts.json ]]; then
  [[ $("${compose[@]}" port postgres 5432) == 127.0.0.1:5432 ]] || { echo 'Expected isolated PostgreSQL on localhost:5432' >&2; exit 1; }
  (
    source "$dir/auth.env"
    LOCAL_CONTEST_BOOTSTRAP=contest PGPASSWORD="$LOCAL_AUTH_RUNTIME_PASSWORD" go run -tags contestdemo ./services/auth/cmd/contest-local
  )
fi
