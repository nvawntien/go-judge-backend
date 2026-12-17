#!/usr/bin/env bash
set -euo pipefail
set +x
umask 077
cd "$(dirname "$0")/.."

# Notification's separately authorized window includes all its preparation and cleanup.
# Dispatch before any generic image build, fixture or engine command; never mix suites.
if [[ ${1:-} == TestFoundationSchemaInvariants ]]; then
    [[ $# == 1 ]] || { echo 'Notification fixture requires an exclusive bounded invocation.' >&2; exit 2; }
    exec bash scripts/test-notification-postgres.sh
fi
for suite in "$@"; do
    [[ $suite != TestFoundationSchemaInvariants ]] || { echo 'Notification fixture cannot be mixed with other suites.' >&2; exit 2; }
done

[[ -z "${DOCKER_HOST:-}" && -z "${DOCKER_TLS_VERIFY:-}" &&
    $(docker context inspect default --format '{{.Endpoints.docker.Host}}') == unix:///var/run/docker.sock ]] ||
    { echo "PostgreSQL fixture tests require the local default Docker engine." >&2; exit 1; }
docker_cmd=(docker --context default)
work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/astracode-postgres.XXXXXXXX")
fixture=
redis_fixture=
trap '[[ -z "$fixture" ]] || "${docker_cmd[@]}" stop "$fixture" >/dev/null; [[ -z "$redis_fixture" ]] || "${docker_cmd[@]}" stop "$redis_fixture" >/dev/null' EXIT
image=astracode-migrations:integration
"${docker_cmd[@]}" build -f infra/postgres/migrations.Dockerfile -t "$image" .

run_suite() {
    local suite=$1 owner database password port variable state
    case "$suite" in
        TestPremiumTermsPostgres|TestFollowPostgres|TestMembershipPostgresFlow|TestKPISourcePostgresCounts|TestReviewAccountObservationPostgres)
            owner=auth database=auth_membership_test password=membership_fixture
            variable=ASTRACODE_MEMBERSHIP_TEST_PGPORT ;;
        TestProblemMutationPostgresConcurrency|TestTestcaseMutationPostgresConcurrency|TestContentTrackPostgresAccessMatrix)
            owner=problem database=problem_mutation_test password=problem_fixture
            variable=ASTRACODE_PROBLEM_MUTATION_TEST_PGPORT ;;
        TestPracticeJudgedPostgres)
            owner=submission database=submission_detail_test password=detail_fixture
            variable=ASTRACODE_PRACTICE_TEST_PGPORT ;;
        TestGetCurrentDetailPostgresSnapshots)
            owner=submission database=submission_detail_test password=detail_fixture
            variable=ASTRACODE_DETAIL_TEST_PGPORT ;;
        TestAuthAccountStateHistoryPostgres)
            owner=auth database=auth_membership_test password=membership_fixture
            variable=ASTRACODE_MEMBERSHIP_TEST_PGPORT ;;
        *) echo "Unknown PostgreSQL integration suite." >&2; return 1 ;;
    esac
    state="$work/$suite"
    mkdir "$state"
    local POSTGRES_PASSWORD
    POSTGRES_PASSWORD=$(openssl rand -hex 32)
    export POSTGRES_PASSWORD
    fixture=$("${docker_cmd[@]}" run -d --rm --publish 127.0.0.1::5432 \
        --tmpfs /var/lib/postgresql/data:rw,nosuid,nodev \
        --label astracode.disposable.postgres-suite="$suite" -e POSTGRES_PASSWORD postgres:15.6-alpine)
    local ready=false
    for _ in {1..60}; do
        if "${docker_cmd[@]}" exec "$fixture" pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1; then
            ready=true
            break
        fi
        sleep .5
    done
    [[ "$ready" == true ]] || { echo "Disposable PostgreSQL did not become ready." >&2; return 1; }
    port=$("${docker_cmd[@]}" port "$fixture" 5432/tcp)
    [[ "$port" =~ ^127\.0\.0\.1:([0-9]+)$ ]] || { echo "Expected one loopback PostgreSQL port." >&2; return 1; }
    port=${BASH_REMATCH[1]}
    "${docker_cmd[@]}" exec "$fixture" createdb -U postgres "$database"
    local -a migrate=(up) extra=()
    if [[ "$suite" == TestFollowPostgres || "$suite" == TestPremiumTermsPostgres ]]; then
        extra=(-v "$PWD/services/auth/migrations-social/00005_follow.sql:/migrations/auth/00005_follow.sql:ro")
        if [[ "$suite" == TestPremiumTermsPostgres ]]; then
            extra+=(-v "$PWD/services/auth/migrations-notices/00006_premium_terms.sql:/migrations/auth/00006_premium_terms.sql:ro")
            extra+=(-v "$PWD/services/auth/migrations-signup/00008_signup.sql:/migrations/auth/00008_signup.sql:ro")
            extra+=(-v "$PWD/services/auth/migrations-notices/00007_verification_source.sql:/migrations/auth/00007_verification_source.sql:ro")
        fi
    fi
    if [[ "$suite" == TestPracticeJudgedPostgres ]]; then
        extra=(-v "$PWD/services/submission/migrations-learning/00003_practice.sql:/migrations/submission/00003_practice.sql:ro")
    fi
    if [[ "$suite" == TestAuthAccountStateHistoryPostgres ]]; then migrate=(up-to 3); fi
    if [[ "$owner" == auth ]]; then
        PGPASSWORD="$POSTGRES_PASSWORD" "${docker_cmd[@]}" run --rm --network "container:$fixture" -e PGPASSWORD \
            "${extra[@]}" --entrypoint goose "$image" -dir /migrations/auth postgres \
            "host=127.0.0.1 user=postgres dbname=$database sslmode=disable" up-to 1 >"$state/legacy-migration.log" 2>&1
        "${docker_cmd[@]}" exec "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d "$database" -c \
            "INSERT INTO users(id,username,email,password,role,is_active,is_suspended) VALUES ('00000000-0000-4000-8000-000000000001','legacy-fixture','legacy@example.invalid','fixture-hash','user',true,false)" >/dev/null
        # Exercise the v2 guard before the forward-only history migration.
        PGPASSWORD="$POSTGRES_PASSWORD" "${docker_cmd[@]}" run --rm --network "container:$fixture" -e PGPASSWORD \
            "${extra[@]}" --entrypoint goose "$image" -dir /migrations/auth postgres \
            "host=127.0.0.1 user=postgres dbname=$database sslmode=disable" up-to 2 >"$state/membership.log" 2>&1
        "${docker_cmd[@]}" exec "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d "$database" -c \
            "UPDATE users SET premium_until=now() WHERE username='legacy-fixture' AND premium_until IS NULL" | grep -qx 'UPDATE 1'
        if PGPASSWORD="$POSTGRES_PASSWORD" "${docker_cmd[@]}" run --rm --network "container:$fixture" -e PGPASSWORD \
            "${extra[@]}" --entrypoint goose "$image" -dir /migrations/auth postgres \
            "host=127.0.0.1 user=postgres dbname=$database sslmode=disable" down-to 1 >"$state/membership-down.log" 2>&1; then
            echo "Membership downgrade unexpectedly reached schema 1." >&2
            return 1
        fi
        grep -q 'membership data exists; use a forward fix' "$state/membership-down.log"
        "${docker_cmd[@]}" exec "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d "$database" -c \
            "UPDATE users SET premium_until=NULL WHERE username='legacy-fixture'" >/dev/null
    fi
    if [[ "$suite" == TestPremiumTermsPostgres ]]; then
        # Exercise the real Goose boundary with a retained Follow publication.
        upgrade_auth() {
            PGPASSWORD="$POSTGRES_PASSWORD" "${docker_cmd[@]}" run --rm --network "container:$fixture" -e PGPASSWORD \
                "${extra[@]}" --entrypoint goose "$image" -dir /migrations/auth postgres \
                "host=127.0.0.1 user=postgres dbname=$database sslmode=disable" up-to "$1"
        }
        upgrade_auth 5
        "${docker_cmd[@]}" exec -i "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d "$database" <<'SQL'
INSERT INTO outbox_registry_versions VALUES
 ('auth-follow-v1','8aeb101f0621d8da4d38ef7905502f933dc755cec658e27103d6bd9c6810c927');
INSERT INTO outbox_streams
 SELECT 'auth','user',id::text,version,fingerprint,1 FROM outbox_registry_versions CROSS JOIN users WHERE username='legacy-fixture';
INSERT INTO outbox_facts
 SELECT 'prior','prior',producer,kind,aggregate_key,'astracode/auth-service','2026-01-01T00:00:00Z',1,mapping_version,mapping_fingerprint FROM outbox_streams;
INSERT INTO outbox_publications(id,fact_id,full_type,destination,message_key,lane,payload)
 SELECT 'prior','prior','astracode.auth.user-followed.v1','astracode.auth.events',aggregate_key,'user-follow','{}' FROM outbox_streams;
SQL
        if upgrade_auth 6 >"$state/undrained.log" 2>&1; then
            echo "Auth upgraded before Follow drain" >&2
            return 1
        fi
        grep -q 'ERROR: drain and verify Auth follow registry' "$state/undrained.log" || { tail -3 "$state/undrained.log"; return 1; }
        "${docker_cmd[@]}" exec "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d "$database" -c \
            "UPDATE outbox_publications SET state='PUBLISHED', dispatch_generation=0, outcome_generation=0,
             partition=0, broker_offset=1, published_at=now() WHERE id='prior' AND state='PENDING'" | grep -qx 'UPDATE 1'
        # Check the existing v7 downgrade boundary before advancing to v8.
        upgrade_auth 7
        if PGPASSWORD="$POSTGRES_PASSWORD" "${docker_cmd[@]}" run --rm --network "container:$fixture" -e PGPASSWORD \
            "${extra[@]}" --entrypoint goose "$image" -dir /migrations/auth postgres \
            "host=127.0.0.1 user=postgres dbname=$database sslmode=disable" down-to 1 >"$state/verification-down.log" 2>&1; then
            echo "Verification downgrade unexpectedly succeeded." >&2
            return 1
        fi
        grep -q "forward-only verification history" "$state/verification-down.log"
    fi
    PGPASSWORD="$POSTGRES_PASSWORD" "${docker_cmd[@]}" run --rm --network "container:$fixture" -e PGPASSWORD \
        "${extra[@]}" --entrypoint goose "$image" -dir "/migrations/$owner" postgres \
        "host=127.0.0.1 user=postgres dbname=$database sslmode=disable" "${migrate[@]}" 2>&1 |
        tee "$state/migration.log"
    if [[ "$owner" == auth ]]; then
        "${docker_cmd[@]}" exec -i "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d "$database" <<'SQL'
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM users WHERE id='00000000-0000-4000-8000-000000000001'
        AND username='legacy-fixture' AND password='fixture-hash' AND role='user'
        AND is_active AND NOT is_suspended AND premium_until IS NULL) THEN
        RAISE EXCEPTION 'Membership migration changed the existing account';
    END IF;
END $$;
DELETE FROM users WHERE id='00000000-0000-4000-8000-000000000001';
SQL
        PGPASSWORD="$POSTGRES_PASSWORD" "${docker_cmd[@]}" run --rm --network "container:$fixture" -e PGPASSWORD \
            "${extra[@]}" --entrypoint goose "$image" -dir /migrations/auth postgres \
            "host=127.0.0.1 user=postgres dbname=$database sslmode=disable" "${migrate[@]}" >"$state/repeat-migration.log" 2>&1
    fi
    "${docker_cmd[@]}" exec -i "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d "$database" \
        -v role="$password" <<'SQL'
CREATE ROLE :"role" LOGIN PASSWORD :'role';
COMMENT ON DATABASE :"DBNAME" IS 'AstraCode disposable integration fixture';
REVOKE ALL ON DATABASE :"DBNAME" FROM PUBLIC;
GRANT CONNECT ON DATABASE :"DBNAME" TO :"role";
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO :"role";
REVOKE INSERT, UPDATE, DELETE ON public.goose_db_version FROM :"role";
GRANT USAGE ON ALL SEQUENCES IN SCHEMA public TO :"role";
SQL
    if [[ "$suite" == TestAuthAccountStateHistoryPostgres ]]; then
        # Preserve the existing EMPTY fixture guard before the only synthetic seed.
        (
            export "$variable=$port"
            cd services/auth
            go test ./internal/adapter/outbound/persistence/postgres \
                -run '^TestAuthAccountHistoryPrepareFixture$' -count=1 -v
        ) | tee "$state/history-prepare.log"
        if grep -q -- '--- SKIP' "$state/history-prepare.log" ||
           ! grep -q -- '--- PASS: TestAuthAccountHistoryPrepareFixture ' "$state/history-prepare.log"; then
            echo 'History fixture preparation was skipped or did not pass.' >&2
            return 1
        fi
        # Enroll the observed legacy users in one owning Goose transaction.
        PGPASSWORD="$POSTGRES_PASSWORD" "${docker_cmd[@]}" run --rm --network "container:$fixture" -e PGPASSWORD \
            "${extra[@]}" --entrypoint goose "$image" -dir /migrations/auth postgres \
            "host=127.0.0.1 user=postgres dbname=$database sslmode=disable" up | tee -a "$state/migration.log"
        "${docker_cmd[@]}" exec -i "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d "$database" \
            < services/auth/testdata/account_state_history/grants.sql >"$state/history-grants.log" 2>&1
    fi
    if [[ "$suite" == TestContentTrackPostgresAccessMatrix ]]; then
        redis_fixture=$("${docker_cmd[@]}" run -d --rm --publish 127.0.0.1::6379 \
            --label astracode.disposable.content-tracks=true redis:7.2-alpine)
        for _ in {1..40}; do
            if "${docker_cmd[@]}" exec "$redis_fixture" redis-cli ping >/dev/null 2>&1; then break; fi
            sleep .25
        done
        content_redis_addr=$("${docker_cmd[@]}" port "$redis_fixture" 6379/tcp)
        export ASTRACODE_CONTENT_TRACK_REDIS_ADDR="$content_redis_addr"
        # ONLY this fresh, labeled disposable fixture permits premium/corrupt rows.
        # The supported migration retains both CHECKs (tested separately).
        "${docker_cmd[@]}" exec "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d "$database" \
            -c 'ALTER TABLE problems DROP CONSTRAINT problems_track_dsa_only; ALTER TABLE problems DROP CONSTRAINT problems_track_supported;'
    fi
    (
        export "$variable=$port"
        cd "services/$owner"
        go test ./internal/adapter/outbound/persistence/postgres -run "^${suite}\$" -count=1 -v
    ) | tee "$state/test.log"
    if grep -q -- '--- SKIP' "$state/test.log" || ! grep -q -- "--- PASS: ${suite} " "$state/test.log"; then
        echo "$suite was skipped or did not pass." >&2
        return 1
    fi
    if [[ "$suite" == TestKPISourcePostgresCounts ]]; then
        # Exercise the real connector's strict auth_db identity on the same
        # disposable server; keep the original fixture for its downgrade guard.
        "${docker_cmd[@]}" exec -i "$fixture" psql -X -v ON_ERROR_STOP=1 -U postgres -d postgres \
            -v role="$password" <<'SQL'
CREATE DATABASE auth_db TEMPLATE auth_membership_test;
REVOKE ALL ON DATABASE auth_db FROM PUBLIC;
GRANT CONNECT ON DATABASE auth_db TO :"role";
ALTER ROLE :"role" IN DATABASE auth_db SET default_transaction_read_only = on;
SQL
        (
            cd services/auth
            DATABASE_HOST=127.0.0.1 DATABASE_PORT="$port" DATABASE_USER="$password" \
                DATABASE_PASSWORD="$password" DATABASE_DBNAME=auth_db DATABASE_SSLMODE=disable \
                go run ./cmd/kpi-auth-report --config-dir ./config --month 2026-12
        ) >"$state/report.json"
        python3 - "$state/report.json" <<'PYREPORT'
import json, sys
with open(sys.argv[1]) as report_file:
    report = json.load(report_file)
assert report["coverage"] == "observed_retained_records"
assert report["accounts_created"] == 1
assert report["first_qualifying_mock_checkouts"] == 1
for key in ("verified_registrations", "d7_retention", "premium_conversion"):
    assert report[key]["available"] is False
    assert set(report[key]) == {"available", "reason"} and report[key]["reason"]
print("KPI read-only CLI smoke passed: December retained counts 1/1; missing metrics unavailable.")
PYREPORT
    fi
    if [[ "$owner" == auth ]]; then
        if PGPASSWORD="$POSTGRES_PASSWORD" "${docker_cmd[@]}" run --rm --network "container:$fixture" -e PGPASSWORD \
            "${extra[@]}" --entrypoint goose "$image" -dir /migrations/auth postgres \
            "host=127.0.0.1 user=postgres dbname=$database sslmode=disable" down-to 1 >"$state/guarded-down.log" 2>&1; then
            echo "Membership downgrade unexpectedly reached schema 1." >&2
            return 1
        fi
        if [[ "$suite" == TestPremiumTermsPostgres ]]; then
            grep -q "forward-only signup history" "$state/guarded-down.log"
        elif [[ "$suite" == TestFollowPostgres ]]; then
            grep -q 'Follow history requires forward recovery' "$state/guarded-down.log"
        else
            grep -q 'account history is retained; use an approved forward fix' "$state/guarded-down.log"
        fi
        echo "Membership existing-account preservation, repeat up and guarded down passed."
    fi
    "${docker_cmd[@]}" stop "$fixture" >/dev/null
    fixture=
    if [[ -n "$redis_fixture" ]]; then "${docker_cmd[@]}" stop "$redis_fixture" >/dev/null; redis_fixture=; fi
}

if (( $# > 0 )); then
    for suite in "$@"; do run_suite "$suite"; done
else
    run_suite TestPremiumTermsPostgres
    run_suite TestFollowPostgres
    run_suite TestMembershipPostgresFlow
    run_suite TestProblemMutationPostgresConcurrency
    run_suite TestTestcaseMutationPostgresConcurrency
    run_suite TestGetCurrentDetailPostgresSnapshots
    run_suite TestPracticeJudgedPostgres
    run_suite TestContentTrackPostgresAccessMatrix
    bash scripts/test-content-tracks-inventory.sh
    echo 'Notification owning SQL not executed: use its exclusive separately authorized entry point; no automatic enrollment.'
fi
echo "PostgreSQL fixture evidence written to $work."
