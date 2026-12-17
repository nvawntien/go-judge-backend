#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

work=$(mktemp -d)
project="ai-vector-test-${work##*.}"
export REDIS_ENV_FILE="$work/redis.env"
touch "$REDIS_ENV_FILE"
AI_VECTOR_DB_PASSWORD=$(openssl rand -hex 32)
AI_VECTOR_OWNER_PASSWORD=$(openssl rand -hex 32)
export AI_VECTOR_DB_PASSWORD AI_VECTOR_OWNER_PASSWORD
cat > "$work/test.yml" <<'YAML'
services:
  redis:
    image: redis:7.2-alpine
  ai-vector-db:
    ports: ["127.0.0.1::5432"]
networks:
  judge_internal: {}
  ai_vectors:
    internal: false
YAML
compose=(docker compose --project-directory "$PWD" -p "${project,,}" -f environment/ai.compose.yml -f "$work/test.yml")
cleanup() {
  "${compose[@]}" down --volumes
  rm -f "$work/test.yml" "$REDIS_ENV_FILE"
  rmdir "$work"
}
trap cleanup EXIT
"${compose[@]}" up -d --wait ai-vector-db
"${compose[@]}" run --rm --no-deps ai-vector-migrate
port=$("${compose[@]}" port ai-vector-db 5432)
export AI_VECTOR_TEST_URL="postgres://ai:$AI_VECTOR_DB_PASSWORD@$port/ai?sslmode=disable"
go test -race -count=1 -run '^TestPersistentEmbeddings$' -v ./services/ai/internal/provider
