package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// Reuses the parent's existing review_lifecycle_test fixture contract. The
// operator preinstalls released 00001/2 and candidates 00004/5/6/7. These tests
// install no schema, bypass no triggers and clear no other test's retained rows.
func communityLookupSQLDatabase(t *testing.T) *sql.DB {
	t.Helper()
	if os.Getenv("ASTRACODE_REVIEW_LIFECYCLE_SQL") != "1" {
		t.Skip("requires separately authorized disposable lifecycle fixture")
	}
	port, err := strconv.ParseUint(os.Getenv("ASTRACODE_REVIEW_LIFECYCLE_TEST_PGPORT"), 10, 16)
	if err != nil || port < 1024 {
		t.Fatal("explicit unprivileged fixture port required")
	}
	t.Setenv("PGSERVICE", "")
	config, err := pgx.ParseConfig(fmt.Sprintf("host=127.0.0.1 port=%d user=problem_fixture password=problem_fixture dbname=review_lifecycle_test sslmode=disable connect_timeout=2", port))
	if err != nil {
		t.Fatal("fixture configuration rejected")
	}
	config.Host, config.Port = "127.0.0.1", uint16(port)
	config.Database, config.User, config.Password = "review_lifecycle_test", "problem_fixture", "problem_fixture"
	config.TLSConfig, config.Fallbacks = nil, nil
	config.ConnectTimeout = 2 * time.Second
	config.RuntimeParams = map[string]string{"application_name": "community_review_lookup_fixture", "statement_timeout": "5000", "lock_timeout": "4000"}
	db := sql.OpenDB(stdlib.GetConnector(*config))
	db.SetMaxOpenConns(4)
	t.Cleanup(func() { db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var database, user, address, marker string
	if err := db.QueryRowContext(ctx, `SELECT current_database(),current_user,host(inet_server_addr()),shobj_description(oid,'pg_database') FROM pg_database WHERE datname=current_database()`).Scan(&database, &user, &address, &marker); err != nil {
		t.Fatal("fixture identity unavailable")
	}
	ip := net.ParseIP(address)
	if database != "review_lifecycle_test" || user != "problem_fixture" || ip == nil || !ip.IsLoopback() || marker != "AstraCode disposable review lifecycle fixture" {
		t.Fatal("refusing unexpected fixture identity")
	}
	lock, err := db.Conn(ctx)
	if err != nil {
		t.Fatal("fixture serialization unavailable")
	}
	var acquired bool
	if err := lock.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(7900601)`).Scan(&acquired); err != nil || !acquired {
		lock.Close()
		t.Fatal("refusing concurrent lifecycle fixture use")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := lock.ExecContext(ctx, `SELECT pg_advisory_unlock(7900601)`); err != nil {
			t.Error("fixture serialization release failed")
		}
		lock.Close()
	})
	var ready bool
	if err := db.QueryRowContext(ctx, `SELECT to_regclass('public.content_reviews') IS NOT NULL AND to_regclass('public.problem_review_revisions') IS NOT NULL AND to_regclass('public.quiz_revisions') IS NOT NULL AND to_regclass('public.review_publication_facts') IS NOT NULL AND to_regclass('public.review_legacy_publications') IS NOT NULL`).Scan(&ready); err != nil || !ready {
		t.Fatal("required preinstalled lifecycle fixture schema unavailable")
	}
	return db
}

type communityLookupSQLCase struct {
	review, content, revision, author, quiz, dataset, reference string
	problem                                                     int64
}

func seedCommunityLookupSQL(t *testing.T, db *sql.DB, kind string) communityLookupSQLCase {
	t.Helper()
	return seedLookupWithAttempt(t, db, kind, "")
}
func seedLookupWithAttempt(t *testing.T, db *sql.DB, kind, attempt string) communityLookupSQLCase {
	return seedTrackFixture(t, db, kind, attempt, "dsa")
}
func seedTrackFixture(t *testing.T, db *sql.DB, kind, attempt, track string) communityLookupSQLCase {
	t.Helper()
	f := communityLookupSQLCase{review: uuid.NewString(), content: uuid.NewString(), revision: uuid.NewString(), author: uuid.NewString(), quiz: uuid.NewString(), dataset: uuid.NewString(), reference: uuid.NewString()}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			t.Fatal("synthetic lookup fixture write rejected:", err)
		}
	}
	exec(`INSERT INTO public.review_author_admission_locks(author_id) VALUES($1)`, f.author)
	if kind == "quiz" {
		exec(`INSERT INTO public.quizzes(id,author_id,track) VALUES($1,$2,'dsa')`, f.quiz, f.author)
		exec(`INSERT INTO public.review_contents(id,kind,quiz_id,author_id,track) VALUES($1,'quiz',$2,$3,'dsa')`, f.content, f.quiz, f.author)
		exec(`INSERT INTO public.content_revisions(id,content_id,kind,revision_number) VALUES($1,$2,'quiz',1)`, f.revision, f.content)
		exec(`INSERT INTO public.quiz_revisions(revision_id,validator_revision,question,options,correct_option,explanation) VALUES($1,'quiz-v1','Synthetic private question',ARRAY['a','b','c','d'],1,'Synthetic private explanation')`, f.revision)
	} else {
		if err := tx.QueryRowContext(ctx, `INSERT INTO public.problems(title_slug,title,description,difficulty,time_limit,memory_limit,author_id,is_hidden,track) VALUES($1,'Synthetic','Private statement','easy',1,128,$2,true,$3) RETURNING id`, "lookup-"+f.content, f.author, track).Scan(&f.problem); err != nil {
			t.Fatal("synthetic Problem fixture rejected:", err)
		}
		exec(`INSERT INTO public.review_contents(id,kind,problem_id,author_id,track) VALUES($1,'problem',$2,$3,$4)`, f.content, f.problem, f.author, track)
		exec(`INSERT INTO public.content_revisions(id,content_id,kind,revision_number) VALUES($1,$2,'problem',1)`, f.revision, f.content)
		exec(`INSERT INTO public.problem_testcase_revisions(id,problem_id,object_key,checksum,test_count,policy_version) VALUES($1,$2,$3,$4,1,'reference-v1')`, f.dataset, f.problem, "private/"+f.dataset, strings.Repeat("a", 64))
		if attempt == "" {
			exec(`INSERT INTO public.reference_solution_revisions(id,content_id,problem_id,language,source,source_sha256,policy_version) VALUES($1,$2,$3,'go','Synthetic private source',$4,'fixture')`, f.reference, f.content, f.problem, strings.Repeat("b", 64))
			exec(`INSERT INTO public.problem_review_revisions(revision_id,content_id,problem_id,statement,metadata,dataset_id,reference_solution_revision_id) VALUES($1,$2,$3,'Synthetic private statement','{}'::jsonb,$4,$5)`, f.revision, f.content, f.problem, f.dataset, f.reference)
		} else {
			exec(`INSERT INTO public.reference_solution_revisions(id,content_id,problem_id,language,source,source_sha256,policy_version) VALUES($1,$2,$3,'go','Synthetic private source',encode(sha256(convert_to('Synthetic private source','UTF8')),'hex'),'reference-v1')`, f.reference, f.content, f.problem)
			exec(`INSERT INTO public.problem_review_revisions(revision_id,content_id,problem_id,statement,metadata,dataset_id,reference_solution_revision_id) SELECT $1,$2,$3,p.description,jsonb_build_object('reference_attempt_id',$6::text,'dataset_version',1,'publication',`+codingPublicFields+`),$4,$5 FROM public.problems p WHERE p.id=$3`, f.revision, f.content, f.problem, f.dataset, f.reference, attempt)
			exec(`INSERT INTO public.test_cases(problem_id,zip_object_key,test_count,version) VALUES($1,$2,1,1)`, f.problem, "private/"+f.dataset)
		}
	}
	exec(`UPDATE public.review_contents SET draft_revision_id=$2 WHERE id=$1`, f.content, f.revision)
	if attempt == "" {
		seedCommunityLookupReview(t, ctx, tx, f, kind)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal("synthetic lookup commit rejected:", err)
	}
	return f
}
func seedCommunityLookupReview(t *testing.T, ctx context.Context, tx *sql.Tx, f communityLookupSQLCase, kind string) {
	t.Helper()
	admission := uuid.NewString()
	var dataset, reference, validator any
	if kind == "problem" {
		dataset, reference = f.dataset, f.reference
	} else {
		validator = reviewlifecycle.QuizValidatorRevision
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			t.Fatal("synthetic review write rejected:", err)
		}
	}
	// Synthetic witnesses test storage bindings only; they establish no real
	// Auth, accepted-solve, TrackAccess or Judge precheck authority.
	exec(`INSERT INTO public.content_reviews(id,content_id,revision_id,author_id,kind,dataset_id,reference_solution_revision_id,validator_revision,admission_id,state,submitted_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'precheck',clock_timestamp())`, f.review, f.content, f.revision, f.author, kind, dataset, reference, validator, admission)
	exec(`INSERT INTO public.review_admissions(id,review_id,content_id,revision_id,author_id,auth_receipt,submission_receipt,track_receipt,observed_at,valid_until) VALUES($1,$2,$3,$4,$5,decode('01','hex'),decode('02','hex'),decode('03','hex'),clock_timestamp()-interval '1 minute',clock_timestamp()+interval '1 hour')`, admission, f.review, f.content, f.revision, f.author)
	exec(`UPDATE public.review_contents SET current_review_id=$2 WHERE id=$1`, f.content, f.review)
	exec(`INSERT INTO public.review_reservations(review_id,author_id,slot) VALUES($1,$2,1)`, f.review, f.author)
}
func TestCommunityReviewLookupPostgres(t *testing.T) {
	db := communityLookupSQLDatabase(t)
	repo := NewCommunityReviewLookup(db)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, kind := range []string{"problem", "quiz"} {
		t.Run(kind, func(t *testing.T) {
			f := seedCommunityLookupSQL(t, db, kind)
			got, err := repo.Get(ctx, f.review)
			if err != nil {
				t.Fatal("current lookup failed:", err)
			}
			subject := f.quiz
			if kind == "problem" {
				subject = strconv.FormatInt(f.problem, 10)
			}
			if got.Binding.ReviewID != f.review || got.Binding.ContentID != f.content || got.Binding.RevisionID != f.revision || got.AuthorID != f.author || got.Subject != subject || got.Subject == got.Binding.ContentID || got.Deleted {
				t.Fatalf("incorrect canonical metadata: %+v", got)
			}
			if kind == "problem" && (got.Binding.DatasetID != f.dataset || got.Binding.ReferenceSolutionRevisionID != f.reference) {
				t.Fatal("lost exact frozen Problem inputs")
			}
			if kind == "quiz" && (got.Binding.DatasetID != "" || got.Binding.ReferenceSolutionRevisionID != "" || got.Binding.ValidatorRevision != reviewlifecycle.QuizValidatorRevision) {
				t.Fatal("incorrect typed Quiz inputs")
			}
			// Retire one complete cycle and retain a new current cycle without deleting
			// any immutable inputs or overriding the owning lifecycle triggers.
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err := tx.ExecContext(ctx, `UPDATE public.content_reviews SET state='superseded' WHERE id=$1`, f.review); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM public.review_reservations WHERE review_id=$1`, f.review); err != nil {
				t.Fatal(err)
			}
			newer := f
			newer.review = uuid.NewString()
			seedCommunityLookupReview(t, ctx, tx, newer, kind)
			if err := tx.Commit(); err != nil {
				t.Fatal("new current cycle rejected:", err)
			}
			if _, err := repo.Get(ctx, f.review); err != domain.ErrProblemNotFound {
				t.Fatalf("stale review: %v", err)
			}
			if _, err := repo.Get(ctx, newer.review); err != nil {
				t.Fatalf("replacement review: %v", err)
			}
			// A definitive failed precheck retires the slot before canonical deletion,
			// so the fixture remains valid for the parent's other lifecycle observers.
			deleteTx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer deleteTx.Rollback()
			precheck := uuid.NewString()
			var dataset, reference, validator any
			if kind == "problem" {
				dataset, reference = f.dataset, f.reference
			} else {
				validator = reviewlifecycle.QuizValidatorRevision
			}
			if _, err := deleteTx.ExecContext(ctx, `INSERT INTO public.review_prechecks(id,attempt_id,review_id,content_id,revision_id,outcome,dataset_id,reference_solution_revision_id,validator_revision,authority_receipt,completed_at) VALUES($1,$2,$3,$4,$5,'failed',$6,$7,$8,decode('04','hex'),clock_timestamp())`, precheck, uuid.NewString(), newer.review, f.content, f.revision, dataset, reference, validator); err != nil {
				t.Fatal("synthetic failed precheck rejected:", err)
			}
			if _, err := deleteTx.ExecContext(ctx, `UPDATE public.content_reviews SET state='precheck_failed',terminal_precheck_id=$2 WHERE id=$1`, newer.review, precheck); err != nil {
				t.Fatal(err)
			}
			if _, err := deleteTx.ExecContext(ctx, `DELETE FROM public.review_reservations WHERE review_id=$1`, newer.review); err != nil {
				t.Fatal(err)
			}
			var query string
			var id any
			if kind == "problem" {
				query = `UPDATE public.problems SET deleted_at=clock_timestamp() WHERE id=$1`
				id = f.problem
			} else {
				query = `UPDATE public.quizzes SET deleted_at=clock_timestamp() WHERE id=$1`
				id = f.quiz
			}
			if _, err := deleteTx.ExecContext(ctx, query, id); err != nil {
				t.Fatal("synthetic soft delete rejected:", err)
			}
			if err := deleteTx.Commit(); err != nil {
				t.Fatal("synthetic deletion commit rejected:", err)
			}

			if _, err := repo.Get(ctx, newer.review); err != domain.ErrProblemNotFound {
				t.Fatalf("deleted canonical subject: %v", err)
			}
		})
	}
	if _, err := repo.Get(ctx, uuid.NewString()); err != domain.ErrProblemNotFound {
		t.Fatalf("missing review: %v", err)
	}
}
