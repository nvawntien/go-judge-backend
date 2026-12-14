#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
d=environment/.learning
CGO_ENABLED=0 go test -tags learninglocal -c -o "$d/quiz.test" ./services/problem/internal/adapter/outbound/persistence/postgres
chmod 755 "$d/quiz.test"
export PGPASSWORD="${ASTRA_PROBLEM_DB_PASSWORD:-local-problem-password}"
docker run --rm --network learning_judge_internal --read-only --cap-drop ALL \
  -v "$PWD/$d/quiz.test:/quiz.test:ro" -e PGPASSWORD \
  --entrypoint /quiz.test learning-migrate -test.run '^TestLocalLearningQuiz$' -test.v
