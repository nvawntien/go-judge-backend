package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	producer "go-judge-system/services/problem/internal/adapter/outbound/outbox"
	"go-judge-system/services/problem/internal/application/port/outbound"
	digest "go-judge-system/services/problem/internal/domain/reviewdigest"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// Actual PostgreSQL conformance PREPARATION, never automatic provisioning.
// Admission/precheck bytes below are SYNTHETIC fixture witnesses, not accepted
// external Auth/Submission/TrackAccess/Judge evidence or production coverage.
// The controlled operator installs released00001/2 plus reviewed candidates
// 00004/5/6/7 before invocation, then removes the complete disposable database.
// Tests install no schema, clear no foreign rows and leave immutable own rows.
func reviewPublicationSQLDatabase(t *testing.T) *sql.DB {
	t.Helper()
	if os.Getenv("ASTRACODE_REVIEW_LIFECYCLE_SQL") != "1" {
		t.Skip("requires separately authorized isolated lifecycle fixture")
	}
	port, err := strconv.ParseUint(os.Getenv("ASTRACODE_REVIEW_LIFECYCLE_TEST_PGPORT"), 10, 16)
	if err != nil || port < 1024 {
		t.Fatal("explicit unprivileged fixture port required")
	}
	// An empty service parameter still triggers pgx service-file lookup. Clear
	// the inherited service instead; endpoint and credentials remain explicit.
	t.Setenv("PGSERVICE", "")
	config, err := pgx.ParseConfig(fmt.Sprintf("host=127.0.0.1 port=%d user=problem_fixture password=problem_fixture dbname=review_lifecycle_test sslmode=disable connect_timeout=2", port))
	if err != nil {
		t.Fatal("fixture configuration rejected")
	}
	config.Host, config.Port = "127.0.0.1", uint16(port)
	config.Database, config.User, config.Password = "review_lifecycle_test", "problem_fixture", "problem_fixture"
	config.TLSConfig, config.Fallbacks = nil, nil
	config.ConnectTimeout = 2 * time.Second
	config.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	config.RuntimeParams = map[string]string{"application_name": "review_lifecycle_fixture", "statement_timeout": "5000", "lock_timeout": "4000"}
	db := sql.OpenDB(stdlib.GetConnector(*config))
	db.SetMaxOpenConns(6)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var database, user, address, marker string
	if err = db.QueryRowContext(ctx, `SELECT current_database(),current_user,host(inet_server_addr()),shobj_description(oid,'pg_database') FROM pg_database WHERE datname=current_database()`).Scan(&database, &user, &address, &marker); err != nil {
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
	if err = lock.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(7900601)`).Scan(&acquired); err != nil || !acquired {
		_ = lock.Close()
		t.Fatal("refusing concurrent lifecycle fixture use")
	}
	t.Cleanup(func() {
		c, done := context.WithTimeout(context.Background(), 2*time.Second)
		defer done()
		if _, e := lock.ExecContext(c, `SELECT pg_advisory_unlock(7900601)`); e != nil {
			t.Error("fixture serialization release failed")
		}
		_ = lock.Close()
	})
	var ready bool
	if err = db.QueryRowContext(ctx, `SELECT to_regclass('public.quizzes') IS NOT NULL AND to_regclass('public.content_reviews') IS NOT NULL AND to_regclass('public.review_admissions') IS NOT NULL AND to_regclass('public.review_prechecks') IS NOT NULL AND to_regclass('public.review_publication_facts') IS NOT NULL AND to_regclass('public.outbox_publications') IS NOT NULL`).Scan(&ready); err != nil || !ready {
		t.Fatal("required preinstalled fixture schema unavailable")
	}
	return db
}

type publicationSQLCase struct {
	db                                                 *sql.DB
	author, quiz, content, revision, review, admission string
	command                                            reviewlifecycle.Command
	input                                              outbound.ReviewPublication
}

func newPublicationSQLCase(t *testing.T, db *sql.DB) *publicationSQLCase {
	t.Helper()
	return publicationDraft(t, db, "Synthetic fixture question", "Synthetic fixture explanation")
}
func publicationDraft(t *testing.T, db *sql.DB, question, explanation string) *publicationSQLCase {
	t.Helper()
	f := &publicationSQLCase{db: db, author: uuid.NewString(), quiz: uuid.NewString(), content: uuid.NewString(), revision: uuid.NewString(), review: uuid.NewString(), admission: uuid.NewString()}
	f.command = reviewlifecycle.Command{ID: uuid.NewString(), AuthorID: f.author, ActorID: f.author, ContentID: f.content, RevisionID: f.revision, Purpose: "submit", PayloadSHA256: strings.Repeat("a", 64)}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal("fixture draft transaction unavailable")
	}
	defer tx.Rollback()
	writes := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO public.review_author_admission_locks(author_id) VALUES($1)`, []any{f.author}},
		{`INSERT INTO public.quizzes(id,author_id,track) VALUES($1,$2,'dsa')`, []any{f.quiz, f.author}},
		{`INSERT INTO public.review_contents(id,kind,quiz_id,author_id,track) VALUES($1,'quiz',$2,$3,'dsa')`, []any{f.content, f.quiz, f.author}},
		{`INSERT INTO public.content_revisions(id,content_id,kind,revision_number) VALUES($1,$2,'quiz',1)`, []any{f.revision, f.content}},
		{`INSERT INTO public.quiz_revisions(revision_id,validator_revision,question,options,correct_option,explanation) VALUES($1,'quiz-v1',$2,ARRAY['one','two','three','four'],1,$3)`, []any{f.revision, question, explanation}},
		{`UPDATE public.review_contents SET draft_revision_id=$2 WHERE id=$1`, []any{f.content, f.revision}},
	}
	for _, w := range writes {
		if _, err = tx.ExecContext(ctx, w.query, w.args...); err != nil {
			t.Fatal("synthetic draft write rejected")
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal("synthetic draft commit rejected")
	}
	return f
}
func (f *publicationSQLCase) unit(t *testing.T) (*ReviewUnitOfWork, *ReviewPublicationWriter) {
	t.Helper()
	u, err := NewReviewUnitOfWork(f.db)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewReviewPublicationWriter(f.db)
	if err != nil {
		t.Fatal(err)
	}
	return u, w
}
func (f *publicationSQLCase) submit(ctx context.Context, unit outbound.ReviewTransaction, w *ReviewPublicationWriter) (reviewlifecycle.Outcome, error) {
	tx, err := owningReviewSQLTx(ctx)
	if err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	var submitted time.Time
	err = tx.QueryRowContext(ctx, `INSERT INTO public.content_reviews(id,content_id,revision_id,author_id,kind,validator_revision,admission_id,state,submitted_at) VALUES($1,$2,$3,$4,'quiz','quiz-v1',$5,'precheck',clock_timestamp()) RETURNING submitted_at`, f.review, f.content, f.revision, f.author, f.admission).Scan(&submitted)
	if err != nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
	}
	// Synthetic finite witnesses only. The database clock sets submitted_at.
	if _, err = tx.ExecContext(ctx, `INSERT INTO public.review_admissions(id,review_id,content_id,revision_id,author_id,auth_receipt,submission_receipt,track_receipt,observed_at,valid_until) VALUES($1,$2,$3,$4,$5,$6,$6,$6,$7,$8)`, f.admission, f.review, f.content, f.revision, f.author, []byte("synthetic lifecycle fixture witness"), submitted.Add(-time.Minute), submitted.Add(time.Hour)); err != nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
	}
	if _, err = tx.ExecContext(ctx, `UPDATE public.review_contents SET current_review_id=$2 WHERE id=$1`, f.content, f.review); err != nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
	}
	if err = unit.Reserve(ctx, reviewlifecycle.FrozenBinding{ReviewID: f.review, ContentID: f.content, RevisionID: f.revision, Kind: reviewlifecycle.Quiz, ValidatorRevision: reviewlifecycle.QuizValidatorRevision}); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	f.input = outbound.ReviewPublication{OccurrenceID: f.command.ID, ReviewID: f.review, ContentID: f.content, Kind: "quiz", Subject: f.quiz, UserID: f.author, Type: producer.Submitted, OccurredAt: submitted, Origin: "unknown"}
	if err = w.Publish(ctx, []outbound.ReviewPublication{f.input}); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	// Explicit journal replay inside the same actual business transaction.
	if err = w.Publish(ctx, []outbound.ReviewPublication{f.input}); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	return reviewlifecycle.Outcome{ID: f.review}, nil
}
func (f *publicationSQLCase) snapshot(t *testing.T) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := f.db.QueryContext(ctx, `SELECT j.event_id,j.publication_id,encode(j.payload,'hex'),f.sequence::text FROM public.review_publication_facts j JOIN public.outbox_facts f ON f.id=j.event_id JOIN public.outbox_publications p ON p.id=j.publication_id AND p.fact_id=f.id WHERE j.content_id=$1 AND p.payload=j.payload ORDER BY f.sequence`, f.content)
	if err != nil {
		t.Fatal("publication snapshot failed")
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var a, b, c, d string
		if rows.Scan(&a, &b, &c, &d) != nil {
			t.Fatal("publication snapshot invalid")
		}
		result = append(result, a+"/"+b+"/"+c+"/"+d)
	}
	if rows.Err() != nil {
		t.Fatal("publication snapshot unavailable")
	}
	return result
}
func samePublicationSnapshot(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
func (f *publicationSQLCase) assertCounts(t *testing.T, facts, commands int, state string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var n, m int
	var got string
	if f.db.QueryRowContext(ctx, `SELECT count(*) FROM public.review_publication_facts WHERE content_id=$1`, f.content).Scan(&n) != nil || f.db.QueryRowContext(ctx, `SELECT count(*) FROM public.review_commands WHERE content_id=$1`, f.content).Scan(&m) != nil {
		t.Fatal("fixture count unavailable")
	}
	if n != facts || m != commands {
		t.Fatalf("unexpected owning fact/command count %d/%d", n, m)
	}
	if state != "" {
		if f.db.QueryRowContext(ctx, `SELECT state FROM public.content_reviews WHERE id=$1`, f.review).Scan(&got) != nil || got != state {
			t.Fatal("unexpected owning review state")
		}
	}
}

func (f *publicationSQLCase) binding() reviewlifecycle.FrozenBinding {
	return reviewlifecycle.FrozenBinding{ReviewID: f.review, ContentID: f.content, RevisionID: f.revision, Kind: reviewlifecycle.Quiz, ValidatorRevision: reviewlifecycle.QuizValidatorRevision}
}
func (f *publicationSQLCase) precheck(ctx context.Context, w *ReviewPublicationWriter, id string, secondWriteFailure bool) (reviewlifecycle.Outcome, error) {
	tx, err := owningReviewSQLTx(ctx)
	if err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	var completed, pending time.Time
	// Trusted authority is NOT asserted by these fixture-only receipt bytes.
	err = tx.QueryRowContext(ctx, `INSERT INTO public.review_prechecks(id,attempt_id,review_id,content_id,revision_id,outcome,validator_revision,authority_receipt,completed_at) VALUES($1,$2,$3,$4,$5,'passed','quiz-v1',$6,clock_timestamp()) RETURNING completed_at`, id, uuid.NewString(), f.review, f.content, f.revision, []byte("synthetic precheck fixture witness")).Scan(&completed)
	if err != nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
	}
	err = tx.QueryRowContext(ctx, `UPDATE public.content_reviews SET state='pending',successful_precheck_id=$2 WHERE id=$1 AND state='precheck' RETURNING pending_at`, f.review, id).Scan(&pending)
	if err != nil || pending.Before(completed) {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
	}
	if secondWriteFailure {
		// Deliberately uncommitted fixture corruption: deferred FKs permit this
		// marker until rollback. It collides only with the SECOND batch journal
		// INSERT's single-Pending-per-review unique index. No trigger/DDL bypass,
		// deleted foreign row or committed malformed fixture history is involved.
		_, err = tx.ExecContext(ctx, `INSERT INTO public.review_publication_facts(review_id,full_type,occurrence_id,content_id,event_id,publication_id,origin,payload) VALUES($1,$2,$3,$4,$5,$6,'unknown',$7)`, f.review, producer.Pending, uuid.NewString(), f.content, uuid.NewString(), uuid.NewString(), []byte("synthetic uncommitted uniqueness marker"))
		if err != nil {
			return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
		}
	}
	pass := f.input
	pass.Type = producer.PrecheckCompleted
	pass.OccurrenceID = id
	pass.Outcome = "passed"
	pass.OccurredAt = completed
	next := pass
	next.Type = producer.Pending
	next.Outcome = ""
	next.OccurredAt = pending
	if err = w.Publish(ctx, []outbound.ReviewPublication{pass, next}); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	return reviewlifecycle.Outcome{ID: id}, nil
}
func (f *publicationSQLCase) submitCommitted(t *testing.T) (*ReviewUnitOfWork, *ReviewPublicationWriter) {
	t.Helper()
	u, w := f.unit(t)
	if _, err := u.Execute(context.Background(), f.command, func(ctx context.Context, unit outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
		return f.submit(ctx, unit, w)
	}); err != nil {
		t.Fatal("owning fixture submission rejected")
	}
	return u, w
}
func (f *publicationSQLCase) commandFor(purpose, actor string) reviewlifecycle.Command {
	c := f.command
	c.ID = uuid.NewString()
	c.Purpose = purpose
	c.ActorID = actor
	return c
}

// Audited counts remain a private fixture observation. This function does not
// register the observer or enable the public constructor's unavailable branch.
func publicationSQLCounts(t *testing.T, db *sql.DB) (int64, int64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelReadCommitted})
	if err != nil {
		t.Fatal("read-only queue observation transaction unavailable")
	}
	defer tx.Rollback()
	observed, err := observeReviewLifecycleQueue(ctx, tx, digest.Binding{})
	if err != nil {
		t.Fatal("audited fixture queue observation unavailable")
	}
	return observed.ProblemCount, observed.QuizCount
}

func TestReviewLifecycleSQLProducerConformance(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	t.Run("commit-and-stable-replay", func(t *testing.T) {
		f := newPublicationSQLCase(t, db)
		u, w := f.unit(t)
		var calls int
		work := func(ctx context.Context, unit outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			calls++
			return f.submit(ctx, unit, w)
		}
		for i := 0; i < 2; i++ {
			o, err := u.Execute(context.Background(), f.command, work)
			if err != nil || o.ID != f.review {
				t.Fatal("owning submission/replay rejected")
			}
			if i == 0 {
				f.assertCounts(t, 1, 1, "precheck")
			}
		}
		before := f.snapshot(t)
		o, err := u.Recover(context.Background(), f.command)
		if err != nil || o.ID != f.review || calls != 1 || len(before) != 1 || !samePublicationSnapshot(before, f.snapshot(t)) {
			t.Fatal("stable primary recovery failed")
		}
	})
	t.Run("same-command-concurrency", func(t *testing.T) {
		f := newPublicationSQLCase(t, db)
		u, w := f.unit(t)
		var calls atomic.Int32
		start := make(chan struct{})
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				o, err := u.Execute(context.Background(), f.command, func(ctx context.Context, unit outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
					calls.Add(1)
					return f.submit(ctx, unit, w)
				})
				if err == nil && o.ID != f.review {
					err = reviewlifecycle.ErrConflict
				}
				errs <- err
			}()
		}
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal("concurrent owning command failed")
			}
		}
		if calls.Load() != 1 {
			t.Fatal("same command executed twice")
		}
		f.assertCounts(t, 1, 1, "precheck")
	})
	t.Run("changed-command-binding-rolls-back", func(t *testing.T) {
		f := newPublicationSQLCase(t, db)
		u, w := f.unit(t)
		if _, err := u.Execute(context.Background(), f.command, func(ctx context.Context, unit outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			return f.submit(ctx, unit, w)
		}); err != nil {
			t.Fatal("owning submission rejected")
		}
		before := f.snapshot(t)
		changed := f.command
		changed.PayloadSHA256 = strings.Repeat("b", 64)
		if _, err := u.Execute(context.Background(), changed, func(context.Context, outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			t.Error("changed command ran mutation")
			return reviewlifecycle.Outcome{}, nil
		}); err != reviewlifecycle.ErrConflict {
			t.Fatal("changed command was accepted")
		}
		f.assertCounts(t, 1, 1, "precheck")
		if !samePublicationSnapshot(before, f.snapshot(t)) {
			t.Fatal("replay changed committed bytes")
		}
		driftCommand := f.commandFor("complete-precheck", f.author)
		if _, err := u.Execute(context.Background(), driftCommand, func(ctx context.Context, _ outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			drift := f.input
			drift.UserID = uuid.NewString()
			return reviewlifecycle.Outcome{ID: f.review}, w.Publish(ctx, []outbound.ReviewPublication{drift})
		}); err != reviewlifecycle.ErrConflict {
			t.Fatal("changed publication binding accepted")
		}
		f.assertCounts(t, 1, 1, "precheck")
		if !samePublicationSnapshot(before, f.snapshot(t)) {
			t.Fatal("changed binding rewrote committed publication")
		}

	})
	t.Run("ignored-invalid-batch-poisons-transaction", func(t *testing.T) {
		f := newPublicationSQLCase(t, db)
		u, w := f.unit(t)
		_, err := u.Execute(context.Background(), f.command, func(ctx context.Context, _ outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			tx, e := owningReviewSQLTx(ctx)
			if e != nil {
				return reviewlifecycle.Outcome{}, e
			}
			if _, e = tx.ExecContext(ctx, `UPDATE public.review_contents SET draft_revision_id=NULL WHERE id=$1`, f.content); e != nil {
				return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
			}
			_ = w.Publish(ctx, []outbound.ReviewPublication{{Type: producer.Pending}})
			return reviewlifecycle.Outcome{ID: f.review}, nil
		})
		if err != reviewlifecycle.ErrInvalid {
			t.Fatal("ignored invalid publication committed")
		}
		f.assertCounts(t, 0, 0, "")
		var draft string
		if db.QueryRow(`SELECT draft_revision_id::text FROM public.review_contents WHERE id=$1`, f.content).Scan(&draft) != nil || draft != f.revision {
			t.Fatal("ignored publication error committed draft mutation")
		}
	})
	t.Run("pass-pending-order-and-second-write-rollback", func(t *testing.T) {
		for _, fail := range []bool{false, true} {
			t.Run(map[bool]string{false: "commit", true: "second-write-failure"}[fail], func(t *testing.T) {
				f := newPublicationSQLCase(t, db)
				u, w := f.submitCommitted(t)
				before := f.snapshot(t)
				c := f.commandFor("complete-precheck", f.author)
				id := uuid.NewString()
				_, err := u.Execute(context.Background(), c, func(ctx context.Context, _ outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
					return f.precheck(ctx, w, id, fail)
				})
				if fail {
					if err != reviewlifecycle.ErrUnavailable {
						t.Fatal("controlled second-write failure was not refused")
					}
					f.assertCounts(t, 1, 1, "precheck")
					if !samePublicationSnapshot(before, f.snapshot(t)) {
						t.Fatal("failed pair changed committed bytes")
					}
					var receipts int
					if db.QueryRow(`SELECT count(*) FROM public.review_prechecks WHERE review_id=$1`, f.review).Scan(&receipts) != nil || receipts != 0 {
						t.Fatal("failed pair retained precheck receipt")
					}
				} else {
					if err != nil {
						t.Fatal("owning pass/Pending pair rejected")
					}
					f.assertCounts(t, 3, 2, "pending")
					rows, e := db.Query(`SELECT p.full_type,f.sequence FROM public.outbox_facts f JOIN public.outbox_publications p ON p.fact_id=f.id WHERE f.aggregate_key=$1 ORDER BY f.sequence`, f.quiz)
					if e != nil {
						t.Fatal("ordered pair unavailable")
					}
					defer rows.Close()
					expected := []string{producer.Submitted, producer.PrecheckCompleted, producer.Pending}
					i := 0
					for rows.Next() {
						var typ string
						var sequence int
						if rows.Scan(&typ, &sequence) != nil || i >= len(expected) || typ != expected[i] || sequence != i+1 {
							t.Fatal("cross-type sequence lost")
						}
						i++
					}
					if rows.Err() != nil || i != 3 || len(f.snapshot(t)) != 3 {
						t.Fatal("incomplete ordered pair")
					}
				}
			})
		}
	})
	t.Run("decision-category-proof-composed", func(t *testing.T) {
		cases := []struct {
			name, decision, storedCategory, wireCategory string
			commit                                       bool
		}{
			{"rejected-quality-matches", "rejected", "quality", "quality", true},
			{"rejected-category-mismatch", "rejected", "quality", "policy", false},
			{"changes-requested-null-category", "changes_requested", "", "", true},
			{"changes-requested-spurious-category", "changes_requested", "", "policy", false},
		}
		for _, test := range cases {
			t.Run(test.name, func(t *testing.T) {
				f := newPublicationSQLCase(t, db)
				u, w := f.submitCommitted(t)
				precheckCommand := f.commandFor("complete-precheck", f.author)
				precheckID := uuid.NewString()
				if _, err := u.Execute(context.Background(), precheckCommand, func(ctx context.Context, _ outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
					return f.precheck(ctx, w, precheckID, false)
				}); err != nil {
					t.Fatal("synthetic pending fixture rejected")
				}
				staff := uuid.NewString()
				claimCommand := f.commandFor("claim", staff)
				if _, err := u.Execute(context.Background(), claimCommand, func(ctx context.Context, unit outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
					if err := unit.Claim(ctx, f.binding()); err != nil {
						return reviewlifecycle.Outcome{}, err
					}
					return reviewlifecycle.Outcome{ID: f.review}, nil
				}); err != nil {
					t.Fatal("synthetic claimed fixture rejected")
				}
				before := f.snapshot(t)
				decisionID := uuid.NewString()
				decisionCommand := f.commandFor("decide", staff)
				reason, comment := "Synthetic private fixture reason", "Synthetic private fixture comment"
				decision := reviewlifecycle.Decision{ID: decisionID, Type: test.decision, Category: test.storedCategory}
				if test.decision == "rejected" {
					decision.Reason = &reason
				} else {
					decision.Comment = &comment
				}
				_, err := u.Execute(context.Background(), decisionCommand, func(ctx context.Context, unit outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
					receipt, e := unit.Decide(ctx, f.binding(), decision)
					if e != nil {
						return reviewlifecycle.Outcome{}, e
					}
					item := f.input
					item.Type = producer.Decided
					item.OccurrenceID = decision.ID
					item.DecisionID = decision.ID
					item.Decision = decision.Type
					item.ReasonCategory = test.wireCategory
					item.OccurredAt = receipt.DecidedAt
					if e = w.Publish(ctx, []outbound.ReviewPublication{item}); e != nil {
						return reviewlifecycle.Outcome{}, e
					}
					return reviewlifecycle.Outcome{ID: decision.ID}, nil
				})
				var slots, decisions int
				if db.QueryRow(`SELECT count(*) FROM public.review_reservations WHERE review_id=$1`, f.review).Scan(&slots) != nil || db.QueryRow(`SELECT count(*) FROM public.review_decisions WHERE review_id=$1`, f.review).Scan(&decisions) != nil {
					t.Fatal("decision rollback witness unavailable")
				}
				if test.commit {
					if err != nil || slots != 0 || decisions != 1 {
						t.Fatal("matching decision proof did not commit")
					}
					f.assertCounts(t, 4, 4, "decided")
					var minimized bool
					if db.QueryRow(`SELECT bool_and(strpos(convert_from(payload,'UTF8'),'Synthetic private fixture')=0) FROM public.review_publication_facts WHERE content_id=$1`, f.content).Scan(&minimized) != nil || !minimized {
						t.Fatal("private decision text entered publication")
					}
				} else {
					if err != reviewlifecycle.ErrUnavailable || slots != 1 || decisions != 0 {
						t.Fatal("mismatched category did not roll back decision and reservation")
					}
					f.assertCounts(t, 3, 3, "claimed")
					if !samePublicationSnapshot(before, f.snapshot(t)) {
						t.Fatal("mismatched decision changed original publication bytes")
					}
				}
			})
		}
	})

	t.Run("audited-queue-transitions", func(t *testing.T) {
		// Prior subtests retain their own immutable fixture history; compare both
		// audited populations relative to this actual single-statement baseline.
		baselineProblem, baselineQuiz := publicationSQLCounts(t, db)
		assertCounts := func(quizDelta int64) {
			t.Helper()
			problems, quizzes := publicationSQLCounts(t, db)
			if problems != baselineProblem || quizzes != baselineQuiz+quizDelta {
				t.Fatal("audited queue population changed incorrectly")
			}
		}
		f := newPublicationSQLCase(t, db)
		u, w := f.submitCommitted(t)
		assertCounts(0) // Admitted precheck reservation is not Pending membership.
		precheckCommand := f.commandFor("complete-precheck", f.author)
		precheckID := uuid.NewString()
		if _, err := u.Execute(context.Background(), precheckCommand, func(ctx context.Context, _ outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			return f.precheck(ctx, w, precheckID, false)
		}); err != nil {
			t.Fatal("synthetic audited Pending transition rejected")
		}
		assertCounts(1)
		staff := uuid.NewString()
		claimCommand := f.commandFor("claim", staff)
		if _, err := u.Execute(context.Background(), claimCommand, func(ctx context.Context, unit outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			if err := unit.Claim(ctx, f.binding()); err != nil {
				return reviewlifecycle.Outcome{}, err
			}
			return reviewlifecycle.Outcome{ID: f.review}, nil
		}); err != nil {
			t.Fatal("synthetic audited claim rejected")
		}
		assertCounts(1) // A claim retains waiting-review membership.
		decisionID := uuid.NewString()
		decisionCommand := f.commandFor("decide", staff)
		comment := "Synthetic private queue fixture comment"
		decision := reviewlifecycle.Decision{ID: decisionID, Type: "changes_requested", Comment: &comment}
		if _, err := u.Execute(context.Background(), decisionCommand, func(ctx context.Context, unit outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			receipt, e := unit.Decide(ctx, f.binding(), decision)
			if e != nil {
				return reviewlifecycle.Outcome{}, e
			}
			item := f.input
			item.Type = producer.Decided
			item.OccurrenceID = decision.ID
			item.DecisionID = decision.ID
			item.Decision = decision.Type
			item.OccurredAt = receipt.DecidedAt
			if e = w.Publish(ctx, []outbound.ReviewPublication{item}); e != nil {
				return reviewlifecycle.Outcome{}, e
			}
			return reviewlifecycle.Outcome{ID: decision.ID}, nil
		}); err != nil {
			t.Fatal("synthetic audited final decision rejected")
		}
		assertCounts(0)
		f.assertCounts(t, 4, 4, "decided")
	})

}
