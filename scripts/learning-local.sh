#!/usr/bin/env bash
# Isolated local development only. No managed credentials, ports or volumes.
set -euo pipefail
cd "$(dirname "$0")/.."
d=environment/.learning
project=learning
schema=2
web_port=3100
if [[ ${1:-} == prepare-premium || -e $d/migrations/submission/00004_practice_tracks.sql ]]; then
  project=learning-premium
  web_port=3200
fi
if [[ ${1:-} == prepare-activity || -e $d/migrations/learning/00003_activity.sql ]]; then
  project=learning-activity
  web_port=3300
  schema=3
  if [[ ${1:-} == prepare-activity && -e $d/owner.env && ! -e $d/migrations/learning/00003_activity.sql ]] ||
     [[ ${1:-} == prepare-premium || ${1:-} == prepare ]]; then
    echo "Use a fresh worktree for the activity fixture." >&2
    exit 1
  fi
fi
design=0
if [[ ${LEARNING_DESIGN_LOCAL:-0} == 1 || -e $d/migrations/learning/00004_design.sql ]]; then
  [[ $project == learning-activity ]] || { echo "Use prepare-activity in a fresh design workspace." >&2; exit 1; }
  if [[ -e $d/owner.env && ! -e $d/migrations/learning/00004_design.sql ]]; then
    echo "Refusing to reuse a different fixture." >&2; exit 1
  fi
  project=learning-design
  schema=4
  web_port=4100
  design=1
fi
mkdir -p "$d"
chmod 700 "$d"
if [[ ${1:-} == prepare || ${1:-} == prepare-premium || ${1:-} == prepare-activity ]]; then
  if [[ $1 == prepare-premium && -e $d/owner.env && ! -e $d/migrations/submission/00004_practice_tracks.sql ]]; then
    echo "Use a fresh worktree for the Premium fixture." >&2
    exit 1
  fi
  # Never switch an existing disposable project back to older owner schemas.
  if [[ $1 == prepare && -e $d/migrations/submission/00004_practice_tracks.sql ]]; then
    echo "Use prepare-premium for this workspace." >&2
    exit 1
  fi
  if [[ -n $(docker ps -q --filter label=com.docker.compose.project="$project") ]]; then
    echo "Stop the local Learning project before changing its fixture identities." >&2
    exit 1
  fi
  umask 077
  for f in service postgres redis; do
    test -e "$d/$f.env" || cp "environment/$f.env.example" "$d/$f.env"
  done
  if [[ ! -f $d/owner.env ]]; then
    for name in JWT_ACCESS_SECRET JWT_REFRESH_SECRET SSE_TICKET_SECRET; do
      sed -i "s/^$name=.*/$name=$(openssl rand -hex 32)/" "$d/service.env"
    done
    sed -i "s@http://localhost:3000@http://127.0.0.1:$web_port@g" "$d/service.env"
    echo "ASTRA_LEARNING_DB_PASSWORD=$(openssl rand -hex 24)" > "$d/owner.env"
    echo "RUNTIME_PASSWORD=$(openssl rand -hex 24)" >> "$d/owner.env"
  fi
  source "$d/owner.env"
  export JWT_ACCESS_SECRET="$(sed -n 's/^JWT_ACCESS_SECRET=//p' "$d/service.env")"
  JWK_OUTPUT_PATH="$d/jwk.json" go run envoy/gen_jwk.go
  unset JWT_ACCESS_SECRET
  cat > "$d/runtime.env" <<ENV
LEARNING_DATABASE_URL=postgres://learning_runtime:$RUNTIME_PASSWORD@postgres/learning_db?sslmode=verify-full&sslrootcert=/run/practice/ca.pem
LEARNING_REDIS_URL=redis://:$(sed -n 's/^REDIS_PASSWORD=//p' "$d/redis.env")@redis:6379/0
LEARNING_LISTEN_ADDR=0.0.0.0:8086
LEARNING_HEALTH_ADDR=127.0.0.1:9186
LEARNING_GATEWAY_URI=spiffe://astracode.local/gateway
LEARNING_TLS_CERT_FILE=/run/practice/cert.pem
LEARNING_TLS_KEY_FILE=/run/practice/key.pem
LEARNING_CLIENT_CA_FILE=/run/practice/ca.pem
LEARNING_SCHEMA_VERSION=$schema
LEARNING_PRACTICE_TLS_DIR=/run/practice
LEARNING_SUBMISSION_HISTORY=submission-service:9100
LEARNING_QUIZ_HISTORY=problem-service:9100
KAFKA_BROKERS=kafka:9092
ENV
  # Ephemeral local test root. Discard its signing key immediately.
  (
    cd "$d"
    trap 'rm -f local.key local.csr' EXIT
    openssl req -new -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout local.key -out local.pem -days 30 -subj /CN=learning-local-test
    for service in problem submission learning gateway postgres; do
      mkdir -p "$service"
      dns=$service-service
      [[ $service != postgres ]] || dns=postgres
      openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout "$service/key.pem" -out local.csr -subj "/CN=$service"
      openssl x509 -req -in local.csr -CA local.pem -CAkey local.key -days 30 -out "$service/cert.pem" \
        -extfile <(printf 'basicConstraints=critical,CA:FALSE\nsubjectAltName=DNS:%s,URI:spiffe://astracode.local/%s\n' "$dns" "$service")
      cp local.pem "$service/ca.pem"
      chmod 755 "$service"
      chmod 644 "$service"/{ca,cert}.pem
      case "$service" in
        gateway) uid=101 ;;
        learning) uid=65532 ;;
        postgres) continue ;;
        *) uid=100 ;;
      esac
      setfacl -m "u:$uid:r" "$service/key.pem"
    done
  )
  umask 022
  cat > "$d/init-learning.sql" <<'SQL'
\getenv owner_password ASTRA_LEARNING_DB_PASSWORD
\getenv runtime_password RUNTIME_PASSWORD
CREATE ROLE learning_app LOGIN PASSWORD :'owner_password';
CREATE ROLE learning_runtime LOGIN PASSWORD :'runtime_password';
CREATE DATABASE learning_db OWNER learning_app;
REVOKE CONNECT ON DATABASE learning_db FROM PUBLIC;
GRANT CONNECT ON DATABASE learning_db TO learning_runtime;
SQL
  for service in auth problem submission learning; do
    mkdir -p "$d/migrations/$service"
    cp services/"$service"/migrations/*.sql "$d/migrations/$service/"
    if [[ $service != auth ]]; then
      cp services/"$service"/migrations-learning/*.sql "$d/migrations/$service/"
    fi
  done
  if [[ $1 == prepare-activity ]]; then
    for service in problem learning; do
      cp services/"$service"/migrations-gamification/*.sql "$d/migrations/$service/"
    done
  fi
  if [[ $1 == prepare-premium || $1 == prepare-activity ]]; then
    for service in problem submission; do
      cp services/"$service"/migrations-premium/*.sql "$d/migrations/$service/"
    done
  fi
  cp infra/postgres/migrate.sh "$d/migrate.sh"
  echo 'migrate learning "$ASTRA_LEARNING_DB_PASSWORD"' >> "$d/migrate.sh"
  cp infra/kafka/kafka-init.sh "$d/topics.sh"
  cat >> "$d/topics.sh" <<'SH'
for topic in astracode.submission.events astracode.problem.events astracode.learning.events; do
  kafka_topics --create --if-not-exists --topic "$topic" --partitions 1 --replication-factor 1
done
SH
  extra=()
  if [[ $design == 1 ]]; then
    cp services/learning/migrations-design/*.sql "$d/migrations/learning/"
    extra+=(--system-design)
  fi
  python3 envoy/generate.py "${extra[@]}" --learning --membership --ai --output-dir "$d"
  sed -i "s@http://localhost:3000@http://127.0.0.1:$web_port@g" "$d/envoy.yaml"
  python3 - "$d" "$1" "$design" <<'PY'
import sys,yaml
base=yaml.safe_load(open('docker-compose.yml'))
services=base['services']
for service in services.values():
    service.pop('container_name',None)
    service.pop('ports',None)
if sys.argv[2] in ('prepare-premium','prepare-activity'):
    for name in ('problem-service', 'submission-service'):
        services[name].setdefault('environment', {})['PREMIUM_PRACTICE_ENABLED'] = 'true'
if sys.argv[2] == 'prepare-activity':
    services['problem-service']['environment']['QUIZ_DIFFICULTY_ENABLED'] = 'true'
    services['submission-service']['environment']['LEARNING_CONTEST_ACTIVITY_ENABLED'] = 'true'
offset = {'prepare': 0, 'prepare-premium': 100, 'prepare-activity': 200}[sys.argv[2]]
if sys.argv[3]=='1': offset=1000
services['envoy']['ports']=[f'127.0.0.1:{8180+offset}:8080']
services['mailhog']['ports']=[f'127.0.0.1:{8125+offset}:8025']
with open(sys.argv[1]+'/base.yml','w') as out:
    yaml.safe_dump(base,out)
PY
  exit
fi
for secret in ai-vector-password ai-vector-owner-password; do
  if [[ ! -s $d/$secret ]]; then
    (umask 077 && openssl rand -hex 32 > "$d/$secret")
  fi
done
AI_VECTOR_DB_PASSWORD=$(<"$d/ai-vector-password")
AI_VECTOR_OWNER_PASSWORD=$(<"$d/ai-vector-owner-password")
export AI_VECTOR_DB_PASSWORD AI_VECTOR_OWNER_PASSWORD
export POSTGRES_ENV_FILE="./$d/postgres.env" REDIS_ENV_FILE="./$d/redis.env" SERVICE_ENV_FILE="./$d/service.env" GATEWAY_JWK_FILE="./$d/jwk.json"
compose=(docker compose --project-directory "$PWD" -p "$project" --profile worker --profile dev -f "$d/base.yml" -f environment/learning.compose.yml -f environment/ai.compose.yml)
if [[ ${1:-} == start ]]; then
  "${compose[@]}" up -d --wait postgres redis kafka minio mailhog
  "${compose[@]}" run --rm --no-deps migrate
  "${compose[@]}" exec -T postgres sh -ec 'exec psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d learning_db' <<'SQL'
GRANT USAGE ON SCHEMA public TO learning_runtime;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO learning_runtime;
GRANT INSERT,UPDATE,DELETE ON learning_roadmaps,learning_progress,learning_solved_items TO learning_runtime;
GRANT INSERT ON learning_practice_event_receipts,learning_node_completions TO learning_runtime;
GRANT INSERT(roadmap_id,node_id),UPDATE(retired) ON learning_node_identities TO learning_runtime;
GRANT INSERT,UPDATE ON outbox_registry_versions,outbox_streams,outbox_facts,outbox_publications,outbox_recovery_actions TO learning_runtime;
SQL
  if [[ $schema -ge 3 ]]; then
    "${compose[@]}" exec -T postgres sh -ec 'exec psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d learning_db' <<'SQL'
GRANT INSERT ON learning_activity_receipts,learning_active_days,learning_first_awards TO learning_runtime;
GRANT UPDATE(owner,event_id) ON learning_first_awards TO learning_runtime;
SQL
  fi
  if [[ $design == 1 ]]; then
    "${compose[@]}" exec -T postgres sh -ec 'exec psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d learning_db' <<'SQL'
GRANT INSERT, UPDATE(brief,status,reviewer_id,reason) ON design_challenges TO learning_runtime;
GRANT INSERT, UPDATE(reviewer_id,grade,score,graded_at) ON design_answers TO learning_runtime;
SQL
    exec "${compose[@]}" up -d --wait envoy ai-service
  fi
  exec "${compose[@]}" up -d --wait envoy judge-worker ai-service
fi
exec "${compose[@]}" "$@"
