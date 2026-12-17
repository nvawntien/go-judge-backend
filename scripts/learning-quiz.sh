#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
d=environment/.learning
project=learning
if [[ -e $d/migrations/submission/00004_practice_tracks.sql ]]; then
  project=learning-premium
fi
if [[ -e $d/migrations/learning/00003_activity.sql ]]; then
  project=learning-activity
fi
if [[ -e $d/migrations/learning/00004_design.sql ]]; then
  project=learning-design
fi
quiz=0
args=()
if [[ ${1:-} == premium ]]; then
  [[ $project == learning-premium || $project == learning-design ]]
  quiz=1
elif [[ ${1:-} == pilot ]]; then
  [[ $project == learning-premium || $project == learning-design ]]
  args=(-i)
  quiz=pilot
fi
CGO_ENABLED=0 go test -tags learninglocal -c -o "$d/quiz.test" ./services/problem/internal/adapter/outbound/persistence/postgres
chmod 755 "$d/quiz.test"
export PGPASSWORD="${ASTRA_PROBLEM_DB_PASSWORD:-local-problem-password}"
docker run --rm "${args[@]}" --network "${project}_judge_internal" --read-only --cap-drop ALL \
  -v "$PWD/$d/quiz.test:/quiz.test:ro" -e PGPASSWORD -e PREMIUM_QUIZ_FIXTURE="$quiz" \
  --entrypoint /quiz.test "$project-migrate" -test.run '^TestLocalLearningQuiz$' -test.v
