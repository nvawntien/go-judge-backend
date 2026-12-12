package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"go-judge-system/pkg/schema"
)

// The supervisor runs Goose and installs the managed grants between stages.
// This reuses the marked review lifecycle fixture on problem_db, the database
// name required by the production startup check. Only the v2 seed commits data.
func TestCommunityRuntimeSchemaPostgres(t *testing.T) {
	stage := os.Getenv("ASTRACODE_COMMUNITY_RUNTIME_SCHEMA_STAGE")
	if os.Getenv("PROBLEM_PREFIX_FIXTURE_ALLOW") != "1" || stage == "" {
		t.Skip("requires the isolated review lifecycle fixture and an explicit community runtime schema stage")
	}
	var version int
	switch stage {
	case "seed-v2":
		version = 2
	case "rolled-back-v6":
		version = 6
	case "verify-v8":
		version = 8
	default:
		t.Fatal("unknown community runtime schema fixture stage")
	}

	port, err := strconv.ParseUint(os.Getenv("PROBLEM_PREFIX_TEST_PORT"), 10, 16)
	if err != nil || port < 1024 {
		t.Fatal("explicit unprivileged loopback fixture port required")
	}
	t.Setenv("PGSERVICE", "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	owner := communityRuntimeFixtureLogin(t, ctx, uint16(port), "problem_fixture")
	lock, err := owner.Conn(ctx)
	if err != nil {
		t.Fatal("fixture serialization connection unavailable")
	}
	defer lock.Close()
	requireCommunityFixtureSQL(t, ctx, lock, "fixture serialization", `SELECT pg_try_advisory_lock(7900601)`)
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := lock.ExecContext(releaseCtx, `SELECT pg_advisory_unlock(7900601)`); err != nil {
			t.Error("fixture serialization lock release failed")
		}
	}()

	requireCommunityFixtureSQL(t, ctx, owner, "exact applied Goose prefix", `
SELECT array_agg(version_id ORDER BY id) = ARRAY(SELECT generate_series(0, $1::bigint))
       AND bool_and(is_applied)
FROM public.goose_db_version`, version)

	switch stage {
	case "seed-v2":
		seedCommunityLegacyV2(t, ctx, owner)
		verifyCommunityLegacySource(t, ctx, owner, false)
	case "rolled-back-v6":
		verifyCommunityLegacySource(t, ctx, owner, true)
		requireCommunityFixtureSQL(t, ctx, owner, "v7 objects and replacement anchor guard rolled back", `
SELECT to_regclass('public.review_legacy_publications') IS NULL
   AND to_regprocedure('public.review_legacy_snapshot(bigint)') IS NULL
   AND to_regprocedure('public.guard_review_legacy_publication()') IS NULL
   AND strpos(pg_get_functiondef('public.guard_review_content_identity()'::regprocedure),
              'published revision requires approved owning decision') > 0
   AND strpos(pg_get_functiondef('public.guard_review_content_identity()'::regprocedure),
              'review_legacy_publications') = 0
   AND NOT EXISTS (SELECT FROM pg_attribute WHERE attrelid='public.quizzes'::regclass
                    AND attname='is_hidden' AND NOT attisdropped)
   AND NOT EXISTS (SELECT FROM public.review_contents)
   AND NOT EXISTS (SELECT FROM public.content_revisions)
   AND NOT EXISTS (SELECT FROM public.review_author_admission_locks)`)
		runtime := communityRuntimeFixtureLogin(t, ctx, uint16(port), "problem_service")
		if err := schema.VerifyVersion(ctx, runtime, "problem_db", 6); err != nil {
			t.Fatalf("runtime needs a readable v6 ledger before checking startup rejection: %v", err)
		}
		if err := VerifyCommunityRuntimeSchema(ctx, runtime); err != errCommunityRuntimeSchema {
			t.Fatalf("startup schema guard on v6 = %v, want schema rejection", err)
		}
	case "verify-v8":
		verifyCommunityLegacySource(t, ctx, owner, false)
		verifyCommunityRetainedBackfill(t, ctx, owner)
		runtime := communityRuntimeFixtureLogin(t, ctx, uint16(port), "problem_service")
		verifyCommunityRuntimePrivileges(t, ctx, runtime)
	}
}

func communityRuntimeFixtureLogin(t *testing.T, ctx context.Context, port uint16, role string) *sql.DB {
	t.Helper()
	config, err := pgx.ParseConfig(fmt.Sprintf(
		"host=127.0.0.1 port=%d dbname=problem_db user=%s password=%s sslmode=disable connect_timeout=2",
		port, role, role,
	))
	if err != nil {
		t.Fatal("fixture configuration rejected")
	}
	config.Host, config.Port = "127.0.0.1", port
	password := os.Getenv("PROBLEM_PREFIX_TEST_PASSWORD")
	if role == "problem_fixture" {
		password = os.Getenv("PROBLEM_PREFIX_TEST_OWNER_PASSWORD")
	}
	source := os.Getenv("PROBLEM_PREFIX_TEST_SOURCE")
	if len(source) != 40 || len(password) != 64 {
		t.Fatal("missing source-bound disposable fixture credentials")
	}
	config.User, config.Password, config.Database = role, password, "problem_db"
	config.TLSConfig, config.Fallbacks, config.ConnectTimeout = nil, nil, 2*time.Second
	config.RuntimeParams = map[string]string{
		"application_name":  "community_runtime_schema_fixture",
		"statement_timeout": "5000",
		"lock_timeout":      "4000",
		"TimeZone":          "UTC",
		"DateStyle":         "ISO, YMD",
	}
	db := sql.OpenDB(stdlib.GetConnector(*config))
	db.SetMaxOpenConns(2)
	t.Cleanup(func() { _ = db.Close() })
	var database, user, sessionUser string
	var address, marker sql.NullString
	err = db.QueryRowContext(ctx, `
SELECT current_database(), current_user, session_user, host(inet_server_addr()),
       shobj_description(oid, 'pg_database')
FROM pg_database WHERE datname=current_database()`).Scan(&database, &user, &sessionUser, &address, &marker)
	if err != nil {
		t.Fatal("PostgreSQL fixture identity query failed")
	}
	databaseOK := database == "problem_db"
	currentRoleOK, sessionRoleOK := user == role, sessionUser == role
	loopbackOK := address.Valid && net.ParseIP(address.String).IsLoopback()
	markerOK := marker.Valid && marker.String == "astra-problem-prefix:"+source
	if !databaseOK || !currentRoleOK || !sessionRoleOK || !loopbackOK || !markerOK {
		t.Fatalf("PostgreSQL fixture identity mismatch: database=%t current_role=%t session_role=%t server_loopback=%t source_marker=%t",
			databaseOK, currentRoleOK, sessionRoleOK, loopbackOK, markerOK)
	}
	return db
}

func seedCommunityLegacyV2(t *testing.T, ctx context.Context, owner *sql.DB) {
	t.Helper()
	tx, err := owner.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	requireCommunityFixtureSQL(t, ctx, tx, "empty v2 source", `
SELECT NOT EXISTS (SELECT FROM public.problems) AND NOT EXISTS (SELECT FROM public.tags)
   AND NOT EXISTS (SELECT FROM public.problem_tags) AND NOT EXISTS (SELECT FROM public.test_cases)
   AND to_regclass('public.review_contents') IS NULL`)

	for _, statement := range []string{
		`INSERT INTO public.problems(id,title_slug,title,description,difficulty,time_limit,memory_limit,author_id,is_hidden,track,deleted_at)
 VALUES (900000071,'legacy-fixture-published','Legacy published','Statement','easy',1,128,'55555555-5555-4555-8555-555555555555',false,'dsa',NULL),
        (900000072,'legacy-fixture-hidden','Legacy hidden','Draft','easy',1,128,'55555555-5555-4555-8555-555555555555',true,'dsa',NULL),
        (900000073,'legacy-fixture-deleted','Legacy deleted','Deleted statement','easy',1,128,'55555555-5555-4555-8555-555555555555',false,'dsa','2020-01-02T03:04:05Z')`,
		`INSERT INTO public.tags(id,name,slug,is_active,deleted_at)
 VALUES(900000071,'Retained tag','legacy-fixture-tag',false,'2020-01-02T03:04:06Z')`,
		`INSERT INTO public.problem_tags(problem_id,tag_id) VALUES(900000071,900000071)`,
		`INSERT INTO public.test_cases(id,problem_id,zip_object_key,test_count,version)
 VALUES(900000071,900000071,'fixture/actual-old-package.zip',3,7)`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			t.Fatalf("v2 fixture seed failed: %v", err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("v2 fixture seed commit failed: %v", err)
	}
}

func verifyCommunityLegacySource(t *testing.T, ctx context.Context, db *sql.DB, ambiguous bool) {
	t.Helper()
	requireCommunityFixtureSQL(t, ctx, db, "retained v2 source rows", `
WITH expected(id, suffix, title, description, hidden, deleted_at) AS (VALUES
 (900000071, 'published', 'Legacy published', 'Statement', CASE WHEN $1::boolean THEN NULL ELSE false END, NULL::timestamptz),
 (900000072, 'hidden', 'Legacy hidden', 'Draft', true, NULL::timestamptz),
 (900000073, 'deleted', 'Legacy deleted', 'Deleted statement', false, '2020-01-02T03:04:05Z'::timestamptz)
)
SELECT (SELECT count(*) FROM public.problems)=3
   AND (SELECT count(*) FROM public.problems p JOIN expected e USING(id)
        WHERE (p.title_slug,p.title,p.description,p.is_hidden,p.deleted_at)
              IS NOT DISTINCT FROM ('legacy-fixture-'||e.suffix,e.title,e.description,e.hidden,e.deleted_at)
          AND p.author_id='55555555-5555-4555-8555-555555555555' AND p.track='dsa'
          AND p.difficulty='easy' AND p.time_limit=1 AND p.memory_limit=128)=3
   AND (SELECT count(*) FROM public.tags)=1
   AND EXISTS (SELECT FROM public.tags WHERE id=900000071 AND name='Retained tag'
                AND slug='legacy-fixture-tag' AND NOT is_active AND deleted_at='2020-01-02T03:04:06Z')
   AND (SELECT count(*) FROM public.problem_tags)=1
   AND EXISTS (SELECT FROM public.problem_tags WHERE problem_id=900000071 AND tag_id=900000071)
   AND (SELECT count(*) FROM public.test_cases)=1
   AND EXISTS (SELECT FROM public.test_cases WHERE id=900000071 AND problem_id=900000071
                AND zip_object_key='fixture/actual-old-package.zip' AND test_count=3 AND version=7)`, ambiguous)

	var fingerprint string
	if err := db.QueryRowContext(ctx, `
SELECT md5(jsonb_build_array(
  (SELECT jsonb_agg(to_jsonb(p) || CASE WHEN p.id=900000071 THEN '{"is_hidden":false}'::jsonb ELSE '{}'::jsonb END ORDER BY p.id)
   FROM public.problems p),
  (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.id) FROM public.tags t),
  (SELECT jsonb_agg(to_jsonb(pt) ORDER BY pt.problem_id,pt.tag_id) FROM public.problem_tags pt),
  (SELECT jsonb_agg(to_jsonb(tc) ORDER BY tc.id) FROM public.test_cases tc)
)::text)`).Scan(&fingerprint); err != nil {
		t.Fatal("legacy source fingerprint unavailable")
	}
	// The staged NULL is asserted above. Normalize only that deliberate
	// difference so the supervisor can compare the entire source across stages.
	t.Logf("legacy source fingerprint %s", fingerprint)
}

func verifyCommunityRetainedBackfill(t *testing.T, ctx context.Context, owner *sql.DB) {
	t.Helper()
	requireCommunityFixtureSQL(t, ctx, owner, "exact legacy publications, anchors, revision pointers and provenance", `
SELECT (SELECT count(*) FROM public.review_author_admission_locks)=1
   AND EXISTS (SELECT FROM public.review_author_admission_locks WHERE author_id='55555555-5555-4555-8555-555555555555')
   AND (SELECT count(*) FROM public.review_contents)=3
   AND (SELECT count(*) FROM public.content_revisions)=2
   AND (SELECT count(*) FROM public.review_legacy_publications)=2
   AND (SELECT count(*)
        FROM public.problems p
        JOIN public.review_contents c ON c.problem_id=p.id
        LEFT JOIN public.review_legacy_publications l ON l.content_id=c.id AND l.problem_id=p.id
        LEFT JOIN public.content_revisions r ON r.id=l.revision_id AND r.content_id=c.id
        LEFT JOIN public.test_cases tc ON tc.problem_id=p.id
        WHERE c.kind='problem' AND c.author_id::text=p.author_id AND c.track=p.track AND c.quiz_id IS NULL
          AND c.draft_revision_id IS NULL AND c.current_review_id IS NULL
          AND ((p.is_hidden AND c.public_revision_id IS NULL AND l.content_id IS NULL)
            OR (NOT p.is_hidden AND c.public_revision_id=l.revision_id
              AND r.kind='problem' AND r.revision_number=1 AND l.provenance='pre-lifecycle-publication'
              AND l.snapshot=jsonb_build_object('problem',to_jsonb(p),'tags',COALESCE((
                SELECT jsonb_agg(to_jsonb(t) ORDER BY t.id) FROM public.problem_tags pt
                JOIN public.tags t ON t.id=pt.tag_id WHERE pt.problem_id=p.id), '[]'::jsonb))
              AND (l.testcase_object_key,l.testcase_version,l.testcase_count)
                  IS NOT DISTINCT FROM (tc.zip_object_key,tc.version,tc.test_count)
              AND l.captured_at >= (SELECT tstamp AT TIME ZONE 'UTC' FROM public.goose_db_version WHERE version_id=7)
              AND l.captured_at <= clock_timestamp())))=3
   AND NOT EXISTS (SELECT FROM public.content_reviews)
   AND NOT EXISTS (SELECT FROM public.review_admissions)
   AND NOT EXISTS (SELECT FROM public.review_prechecks)
   AND NOT EXISTS (SELECT FROM public.review_decisions)
   AND NOT EXISTS (SELECT FROM public.problem_review_revisions)
   AND NOT EXISTS (SELECT FROM public.problem_testcase_revisions)
   AND NOT EXISTS (SELECT FROM public.reference_solution_revisions)
   AND NOT EXISTS (SELECT FROM public.review_publication_facts)
   AND NOT EXISTS (SELECT FROM public.outbox_facts)
   AND NOT EXISTS (SELECT FROM public.outbox_publications)`)

	requireCommunityFixtureSQL(t, ctx, owner, "legacy trigger definitions", `
WITH expected(name, proc, event_mask) AS (VALUES
 ('review_legacy_owner_insert', 'public.guard_review_legacy_publication()', 7),
 ('review_legacy_immutable', 'public.deny_review_revision_mutation()', 27),
 ('review_legacy_no_truncate', 'public.deny_review_revision_mutation()', 34)
)
SELECT count(*)=3 FROM expected e JOIN pg_trigger t ON t.tgname=e.name
WHERE t.tgrelid='public.review_legacy_publications'::regclass
  AND t.tgfoid=to_regprocedure(e.proc) AND t.tgtype=e.event_mask
  AND t.tgenabled IN ('O','A') AND NOT t.tgisinternal`)

	for _, statement := range []string{
		`UPDATE public.review_legacy_publications SET snapshot='{}'::jsonb WHERE problem_id=900000071`,
		`DELETE FROM public.review_legacy_publications WHERE problem_id=900000071`,
	} {
		requireCommunityFixtureRejection(t, ctx, owner, statement, "P0001", "review revision identity and payload are immutable")
	}
	requireCommunityFixtureRejection(t, ctx, owner,
		`UPDATE public.review_contents SET public_revision_id=NULL WHERE problem_id=900000071`,
		"P0001", "published revision requires approved decision or initial immutable legacy provenance")
	requireCommunityFixtureRejection(t, ctx, owner,
		`UPDATE public.review_contents SET author_id='66666666-6666-4666-8666-666666666666' WHERE problem_id=900000071`,
		"P0001", "review content identity immutable")

	var fingerprint string
	if err := owner.QueryRowContext(ctx, `
SELECT md5(jsonb_agg(to_jsonb(l) ORDER BY l.problem_id)::text) FROM public.review_legacy_publications AS l`).Scan(&fingerprint); err != nil {
		t.Fatal("retained publication fingerprint unavailable")
	}
	t.Logf("retained publication fingerprint %s", fingerprint)
}

func verifyCommunityRuntimePrivileges(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	if err := VerifyCommunityRuntimeSchema(ctx, db); err != nil {
		t.Fatalf("production startup schema guard rejected v8 as problem_service: %v", err)
	}
	requireCommunityFixtureSQL(t, ctx, db, "runtime cannot assume owners or bypass triggers", `
SELECT NOT pg_has_role(current_user, d.datdba, 'MEMBER')
   AND NOT pg_has_role(current_user, n.nspowner, 'MEMBER')
   AND NOT EXISTS (SELECT FROM pg_proc p WHERE p.pronamespace=n.oid AND pg_has_role(current_user,p.proowner,'MEMBER'))
   AND NOT has_parameter_privilege(current_user,'session_replication_role','SET')
   AND NOT has_sequence_privilege(current_user,'public.goose_db_version_id_seq','SELECT,USAGE,UPDATE')
FROM pg_database d CROSS JOIN pg_namespace n WHERE d.datname=current_database() AND n.nspname='public'`)

	requireCommunityFixtureSQL(t, ctx, db, "runtime can read retained object references", `
SELECT EXISTS (SELECT FROM public.review_legacy_publications WHERE problem_id=900000071
                AND testcase_object_key='fixture/actual-old-package.zip')`)
	for _, statement := range []string{
		`INSERT INTO public.review_legacy_publications(content_id,revision_id,problem_id,provenance,snapshot)
 VALUES('11111111-1111-4111-8111-111111111111','22222222-2222-4222-8222-222222222222',900000074,'pre-lifecycle-publication','{}'::jsonb)`,
		`UPDATE public.review_legacy_publications SET snapshot='{}'::jsonb WHERE problem_id=900000071`,
		`DELETE FROM public.review_legacy_publications WHERE problem_id=900000071`,
	} {
		requireCommunityFixtureRejection(t, ctx, db, statement, "42501", "permission denied for table review_legacy_publications")
	}
	for _, statement := range []string{
		`INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(9,true)`,
		`UPDATE public.goose_db_version SET is_applied=false WHERE version_id=8`,
		`DELETE FROM public.goose_db_version WHERE version_id=8`,
	} {
		requireCommunityFixtureRejection(t, ctx, db, statement, "42501", "permission denied for table goose_db_version")
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	const quizID = "77777777-7777-4777-8777-777777777777"
	requireCommunityFixtureSQL(t, ctx, tx, "v8 quiz defaults to visible on a runtime insert", `
INSERT INTO public.quizzes(id,author_id,track)
VALUES($1,'55555555-5555-4555-8555-555555555555','dsa') RETURNING NOT is_hidden`, quizID)
	requireCommunityFixtureSQL(t, ctx, tx, "runtime can update quiz visibility", `
UPDATE public.quizzes SET is_hidden=true WHERE id=$1 RETURNING is_hidden`, quizID)
	requireCommunityFixtureSQL(t, ctx, tx, "v8 quiz visibility is non-null", `
SELECT attnotnull FROM pg_attribute WHERE attrelid='public.quizzes'::regclass
  AND attname='is_hidden' AND atttypid='boolean'::regtype AND NOT attisdropped`)
}

func requireCommunityFixtureSQL(t *testing.T, ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, label, query string, args ...any) {
	t.Helper()
	var pass bool
	if err := queryer.QueryRowContext(ctx, query, args...).Scan(&pass); err != nil || !pass {
		t.Fatalf("%s: check=%v, error=%v", label, pass, err)
	}
}

func requireCommunityFixtureRejection(t *testing.T, ctx context.Context, db *sql.DB, statement, code, message string) {
	t.Helper()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, statement)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code || pgErr.Message != message {
		t.Fatalf("%s: got %v, want SQLSTATE %s (%s)", statement, err, code, message)
	}
}
