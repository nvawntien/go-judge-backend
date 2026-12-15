#!/usr/bin/env bash
# Disposable, loopback-only PostgreSQL. No supplied connection strings or volumes.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ -z ${DOCKER_HOST:-} && $(docker context inspect default --format '{{.Endpoints.docker.Host}}') == unix:///var/run/docker.sock ]]
work=$(mktemp -d)
fixture=
cleanup() {
  if [[ -n $fixture ]]; then docker --context default rm -fv "$fixture" >/dev/null; fi
  rm -rf "$work"
}
trap cleanup EXIT
for owner in problem submission; do
  mkdir "$work/$owner"
  cp services/"$owner"/{migrations,migrations-learning,migrations-premium}/*.sql "$work/$owner/"
done
(cd services/problem && CGO_ENABLED=0 go test -c -o "$work/review.test" ./internal/adapter/outbound/persistence/postgres)
chmod 755 "$work/review.test"
image=$(docker --context default build -q -f infra/postgres/migrations.Dockerfile .)
fixture=$(docker --context default run -d --network none --tmpfs /var/lib/postgresql/data \
  -e POSTGRES_HOST_AUTH_METHOD=trust postgres:15.6-alpine)
for _ in {1..60}; do
  if docker --context default exec "$fixture" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
  sleep .5
done
sql() { docker --context default exec -i "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d "$1"; }
sql postgres <<'SQL'
CREATE ROLE problem_fixture LOGIN;
CREATE DATABASE review_lifecycle_test OWNER problem_fixture;
COMMENT ON DATABASE review_lifecycle_test IS 'AstraCode disposable review lifecycle fixture';
CREATE ROLE submission_fixture LOGIN;
CREATE DATABASE submission_test OWNER submission_fixture;
SQL
migrate() {
  docker --context default run --rm --network "container:$fixture" --entrypoint goose \
    -v "$work/$1:/sql:ro" "$image" -dir /sql postgres "host=127.0.0.1 user=${1}_fixture dbname=$2 sslmode=disable" up
}
cp services/problem/{migrations-gamification,migrations-reference}/*.sql "$work/problem/"
migrate problem review_lifecycle_test
docker --context default cp "$work/review.test" "$fixture:/tmp/review.test"
docker --context default exec -u postgres -e ASTRACODE_PREMIUM_QUIZ_SQL=1 \
  -e ASTRACODE_REVIEW_LIFECYCLE_SQL=1 -e ASTRACODE_REVIEW_LIFECYCLE_TEST_PGPORT=5432 \
  "$fixture" /tmp/review.test -test.run '^(TestPremiumQuizPostgres|TestQuizAdmissionPostgres|TestCodingPrecheckPostgres|TestCodingAdmissionRejectsStalePostgres|TestReferenceSealPostgres|TestInterviewAdmissionPostgres)$' -test.v
sql review_lifecycle_test <<'SQL'
SET ROLE problem_fixture;
INSERT INTO problems(title_slug,title,description,difficulty,time_limit,memory_limit,author_id,track)
 VALUES ('premium','Fixture','Synthetic','easy',1,64,gen_random_uuid(),'beyond-leetcode');
DO $$ BEGIN
 BEGIN
  UPDATE problems SET track='dsa' WHERE title_slug='premium';
  RAISE EXCEPTION 'changed Premium problem track';
 EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN
  UPDATE problems SET author_id=gen_random_uuid() WHERE title_slug='premium';
  RAISE EXCEPTION 'transferred problem';
 EXCEPTION WHEN check_violation THEN NULL; END;
END $$;
SQL
migrate submission submission_test
sql submission_test <<'SQL'
SET ROLE submission_fixture;
INSERT INTO submissions(problem_id,problem_name,user_id,username,language,source_code,status,practice_track)
 SELECT 1,'Synthetic','fixture','fixture','go','fixture','PENDING',track
 FROM (VALUES (NULL),('dsa'),('beyond-leetcode')) AS tracks(track);
UPDATE submissions SET status='JUDGING';
DO $$ BEGIN
 BEGIN
  UPDATE submissions SET practice_track=NULL WHERE practice_track='beyond-leetcode';
  RAISE EXCEPTION 'dropped Premium submission track';
 EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN
  UPDATE submissions SET practice_track='dsa' WHERE practice_track IS NULL;
  RAISE EXCEPTION 'reclassified legacy submission';
 EXCEPTION WHEN check_violation THEN NULL; END;
END $$;
SQL
