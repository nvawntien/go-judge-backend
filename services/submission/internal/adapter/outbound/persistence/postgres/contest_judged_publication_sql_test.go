package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	judge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/outbox"
	shared "go-judge-system/pkg/outbox/postgres"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/submission/internal/application/port/outbound"
	contestuc "go-judge-system/services/submission/internal/application/usecase/contest"
	resultuc "go-judge-system/services/submission/internal/application/usecase/result"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type judgedSQLPublisherFunc func(context.Context, int64, string) error

func (f judgedSQLPublisherFunc) PublishJudged(ctx context.Context, id int64, attempt string) error {
	return f(ctx, id, attempt)
}

type judgedSQLHub struct{ events []entity.SubmissionEvent }

func (h *judgedSQLHub) Publish(e entity.SubmissionEvent) { h.events = append(h.events, e) }
func (h *judgedSQLHub) Subscribe(int64) (<-chan entity.SubmissionEvent, func()) {
	return make(chan entity.SubmissionEvent), func() {}
}

// Uses only the existing enrolled fixture, candidate tables and unchanged shared
// outbox fixture schema. All installation remains outside this runtime test.
func testContestJudgedPublicationSQL(t *testing.T, db *gorm.DB, contest *contestuc.Operations) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	registry, err := outbox.NewRegistry("submission-contest-judged.v1", []outbox.Mapping{ContestJudgedMapping()})
	check(err)
	primary, err := db.DB()
	check(err)
	store, err := shared.New(primary, registry)
	check(err)
	publication := NewContestJudgedPublisher(store, registry)
	submissions, attempts, results, tx := NewSubmissionRepository(db), NewSubmissionAttemptRepository(db), NewSubmissionResultRepository(db), NewTransactionManager(db)
	hub := &judgedSQLHub{}
	apply := func(p outbound.JudgedPublisher) interface {
		Execute(context.Context, judge.ResultMessage) error
	} {
		return resultuc.NewApplyJudgeResultUseCaseWithJudgedPublisher(submissions, results, tx, hub, nil, nil, p, attempts)
	}
	user := uuid.NewString()
	claims := auth.Claims{UserID: user, Username: "synthetic-judged", Role: rbac.RoleUser}
	req := op.Request{OperationID: uuid.NewString(), ContestID: uuid.NewString(), UserID: user, ProblemID: 42, Language: entity.LanguageGo, SourceCode: "SOURCE_PRIVACY_SENTINEL"}
	submission, err := contest.Execute(ctx, claims, req)
	check(err)
	prepared, err := NewContestOperationRepository(db).Get(ctx, req.OperationID)
	check(err)
	originalAttempt, err := attempts.GetByAttemptID(ctx, submission.CurrentAttemptID)
	check(err)
	secret := "OFFICIAL_PRIVATE_SENTINEL"
	msg := judge.ResultMessage{CorrelationID: uuid.Nil.String(), SubmissionID: submission.ID, AttemptID: submission.CurrentAttemptID, Status: "ACCEPTED", TestCases: []judge.TestCaseResultItem{{Index: 1, Status: "ACCEPTED", Input: &secret, ExpectedOutput: &secret, ActualOutput: &secret}}}
	countEvents := func(id int64) int {
		t.Helper()
		var n int
		check(primary.QueryRowContext(ctx, `SELECT count(*) FROM outbox_facts WHERE producer='submission' AND kind='submission' AND aggregate_key=$1`, strconv.FormatInt(id, 10)).Scan(&n))
		return n
	}
	// Fail after the real shared event was enqueued: verdict, testcase rows,
	// attempt and event must all roll back, with no postcommit SSE.
	failing := judgedSQLPublisherFunc(func(c context.Context, id int64, attempt string) error {
		if err := publication.PublishJudged(c, id, attempt); err != nil {
			return err
		}
		return outbox.ErrStorage
	})
	if err := apply(failing).Execute(ctx, msg); !errors.Is(err, outbox.ErrStorage) {
		t.Fatalf("expected injected publication failure: %v", err)
	}
	pending, err := submissions.GetByID(ctx, submission.ID)
	check(err)
	attempt, err := attempts.GetByAttemptID(ctx, submission.CurrentAttemptID)
	check(err)
	var testcaseRows int64
	check(db.WithContext(ctx).Model(&SubmissionResultDAO{}).Where("submission_id=?", submission.ID).Count(&testcaseRows).Error)
	if pending.Status != entity.StatusPending || attempt.Status != entity.StatusPending || testcaseRows != 0 || countEvents(submission.ID) != 0 || len(hub.events) != 0 {
		t.Fatal("publication failure left partial verdict/attempt/results/event/SSE")
	}
	check(apply(publication).Execute(ctx, msg))
	type stored struct {
		Payload                        []byte
		FactID, EventID, PublicationID string
		Sequence                       int64
	}
	read := func() []stored {
		t.Helper()
		var values []stored
		check(db.WithContext(ctx).Raw(`SELECT p.payload,f.id AS fact_id,f.event_id,p.id AS publication_id,f.sequence FROM outbox_facts f JOIN outbox_publications p ON p.fact_id=f.id WHERE f.producer='submission' AND f.kind='submission' AND f.aggregate_key=? ORDER BY f.sequence`, strconv.FormatInt(submission.ID, 10)).Scan(&values).Error)
		return values
	}
	first := read()
	if len(first) != 1 || len(hub.events) != 1 {
		t.Fatal("initial event not atomically committed")
	}
	var event contestJudgedEnvelope
	check(json.Unmarshal(first[0].Payload, &event))
	if event.Data.SubmissionID != submission.ID || event.Data.ProblemID != submission.ProblemID || event.Data.UserID != user || event.Data.AttemptID != submission.CurrentAttemptID || event.Data.AttemptRevision != strconv.FormatInt(originalAttempt.ID, 10) || event.Data.SubmittedAt != submission.CreatedAt.UTC().Format(time.RFC3339Nano) || event.Data.ContestID != req.ContestID || event.Data.AdmittedAt != prepared.Admission.AdmittedAt.UTC().Format(time.RFC3339Nano) || event.Data.Verdict != "accepted" || event.CorrelationID != "" {
		t.Fatal("judged metadata differs from owning committed authority")
	}
	if bytes.Contains(first[0].Payload, []byte(secret)) || bytes.Contains(first[0].Payload, []byte(req.SourceCode)) || bytes.Contains(first[0].Payload, []byte(claims.Username)) {
		t.Fatal("private content escaped to judged event")
	}
	check(apply(publication).Execute(ctx, msg))
	conflicting := msg
	conflicting.Status = "WRONG_ANSWER"
	check(apply(publication).Execute(ctx, conflicting))
	duplicate := read()
	if len(duplicate) != 1 || !bytes.Equal(duplicate[0].Payload, first[0].Payload) || duplicate[0].FactID != first[0].FactID || duplicate[0].EventID != first[0].EventID || duplicate[0].PublicationID != first[0].PublicationID {
		t.Fatal("duplicate changed immutable event identity or bytes")
	}
	nextID := uuid.NewString()
	check(tx.ExecuteInTx(ctx, func(txCtx context.Context) error {
		s, err := submissions.GetByIDForUpdate(txCtx, submission.ID)
		if err != nil {
			return err
		}
		s.CurrentAttemptID = nextID
		s.ResetForRejudge()
		if err := submissions.Update(txCtx, s); err != nil {
			return err
		}
		return attempts.Create(txCtx, entity.NewSubmissionAttempt(s.ID, nextID, entity.AttemptTriggerAdminRejudge, user))
	}))
	check(apply(publication).Execute(ctx, msg)) // Stale result after rejudge.
	if countEvents(submission.ID) != 1 {
		t.Fatal("stale attempt emitted an event")
	}
	msg.AttemptID = nextID
	msg.Status = "WRONG_ANSWER"
	check(apply(publication).Execute(ctx, msg))
	after := read()
	if len(after) != 2 {
		t.Fatal("new current revision did not emit exactly one event")
	}
	var next contestJudgedEnvelope
	check(json.Unmarshal(after[1].Payload, &next))
	nextAttempt, err := attempts.GetByAttemptID(ctx, nextID)
	check(err)
	if nextAttempt.ID <= originalAttempt.ID || next.Data.AttemptRevision != strconv.FormatInt(nextAttempt.ID, 10) || next.Data.AttemptID != nextID || next.Data.Verdict != "wrong_answer" || next.Data.SubmittedAt != event.Data.SubmittedAt || next.Data.AdmittedAt != event.Data.AdmittedAt || next.Data.CompletedAt != nextAttempt.UpdatedAt.UTC().Format(time.RFC3339Nano) || after[1].Sequence <= after[0].Sequence || next.ID == event.ID {
		t.Fatal("rejudge changed original metadata or lost current monotonic revision")
	}
	// No association means no event in this Contest-only producer; practice
	// verdict application remains independent of any inferred classification.
	practice := entity.NewSubmission(42, "Synthetic practice", user, "synthetic", entity.LanguageGo, "private", uuid.NewString())
	check(tx.ExecuteInTx(ctx, func(txCtx context.Context) error {
		if err := submissions.Create(txCtx, practice); err != nil {
			return err
		}
		return attempts.Create(txCtx, entity.NewSubmissionAttempt(practice.ID, practice.CurrentAttemptID, entity.AttemptTriggerSubmission, user))
	}))
	check(apply(publication).Execute(ctx, judge.ResultMessage{SubmissionID: practice.ID, AttemptID: practice.CurrentAttemptID, Status: "ACCEPTED"}))
	if countEvents(practice.ID) != 0 {
		t.Fatal("Contest-only producer inferred practice authority")
	}
}

func TestPracticeJudgedPostgres(t *testing.T) {
	text := os.Getenv("ASTRACODE_PRACTICE_TEST_PGPORT")
	if text == "" {
		t.Skip("requires enrolled disposable PG15.6 fixture with operations, shared Outbox and practice evidence")
	}
	port, err := strconv.Atoi(text)
	if err != nil || port < 1 || port > 65535 {
		t.Fatal("invalid fixture port")
	}
	t.Setenv("PGSERVICE", "")
	dsn := fmt.Sprintf("host=127.0.0.1 port=%d user=detail_fixture password=detail_fixture dbname=submission_detail_test sslmode=disable connect_timeout=5", port)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("connect disposable fixture failed")
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	sqlDB.SetMaxOpenConns(12)
	sqlDB.SetMaxIdleConns(12)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := schema.VerifyFixture(ctx, sqlDB, "submission-practice"); err != nil {
		t.Fatal(err)
	}
	var candidateEmpty bool
	if err := db.WithContext(ctx).Raw(`SELECT NOT EXISTS(SELECT 1 FROM contest_submission_operations) AND NOT EXISTS(SELECT 1 FROM contest_submission_reconciliations)`).Scan(&candidateEmpty).Error; err != nil || !candidateEmpty {
		t.Fatal("install candidate SQL on a data-empty fixture before this test")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	registry, err := outbox.NewRegistry("submission-judged.v2", []outbox.Mapping{PracticeJudgedMapping()})
	check(err)
	primary, err := db.DB()
	check(err)
	check(VerifyPracticeMappings(ctx, primary))
	t.Run("retained_contest_upgrade", func(t *testing.T) { testRetainedPracticeUpgrade(t, ctx, primary) })
	t.Run("measured_leaderboard", func(t *testing.T) { testBoard(t, ctx, db) })
	store, err := shared.New(primary, registry)
	check(err)

	submissions, attempts, results, tx := NewSubmissionRepository(db), NewSubmissionAttemptRepository(db), NewSubmissionResultRepository(db), NewTransactionManager(db)
	hub := &judgedSQLHub{}
	apply := func(p outbound.JudgedPublisher) interface {
		Execute(context.Context, judge.ResultMessage) error
	} {
		return resultuc.NewApplyJudgeResultUseCaseWithJudgedPublisher(submissions, results, tx, hub, nil, nil, p, attempts)
	}
	user := uuid.NewString()
	countEvents := func(id int64) int {
		t.Helper()
		var n int
		check(primary.QueryRowContext(ctx, `SELECT count(*) FROM outbox_facts WHERE producer='submission' AND kind='submission' AND aggregate_key=$1`, strconv.FormatInt(id, 10)).Scan(&n))
		return n
	}
	rejudge := func(id int64) string {
		nextID := uuid.NewString()
		check(tx.ExecuteInTx(ctx, func(txCtx context.Context) error {
			s, err := submissions.GetByIDForUpdate(txCtx, id)
			if err != nil {
				return err
			}
			s.CurrentAttemptID = nextID
			s.ResetForRejudge()
			if err := submissions.Update(txCtx, s); err != nil {
				return err
			}
			return attempts.Create(txCtx, entity.NewSubmissionAttempt(s.ID, nextID, entity.AttemptTriggerAdminRejudge, user))
		}))
		return nextID
	}
	publisher := NewPracticeAwareJudgedPublisher(store, registry)
	tracked := NewSubmissionRepositoryWithPracticeTrack(db)
	create := func(track *contenttrack.Track) judge.ResultMessage {
		s := entity.NewSubmission(42, "Synthetic practice", user, "synthetic", entity.LanguageGo, "private", uuid.NewString())
		s.PracticeTrack = track
		check(tx.ExecuteInTx(ctx, func(c context.Context) error {
			if err := tracked.Create(c, s); err != nil {
				return err
			}
			return attempts.Create(c, entity.NewSubmissionAttempt(s.ID, s.CurrentAttemptID, entity.AttemptTriggerSubmission, user))
		}))
		return judge.ResultMessage{SubmissionID: s.ID, AttemptID: s.CurrentAttemptID, Status: "ACCEPTED"}
	}
	legacy := create(nil)
	check(apply(publisher).Execute(ctx, legacy))
	if countEvents(legacy.SubmissionID) != 0 {
		t.Fatal("legacy track inferred")
	}
	dsa := contenttrack.DSA
	accepted := create(&dsa)
	history := NewPracticeHistory(db)
	before := len(hub.events)
	injected := errors.New("forced after enqueue and fact insert")
	fail := judgedSQLPublisherFunc(func(c context.Context, id int64, attempt string) error {
		if err := publisher.PublishJudged(c, id, attempt); err != nil {
			return err
		}
		return injected
	})
	if err := apply(fail).Execute(ctx, accepted); !errors.Is(err, injected) {
		t.Fatalf("rollback: %v", err)
	}
	pending, err := submissions.GetByID(ctx, accepted.SubmissionID)
	check(err)
	attempt, err := attempts.GetByAttemptID(ctx, accepted.AttemptID)
	check(err)
	if pending.Status != entity.StatusPending || attempt.Status != entity.StatusPending || countEvents(accepted.SubmissionID) != 0 || len(hub.events) != before {
		t.Fatal("partial practice commit")
	}
	rolledBack, err := history.ReadQualifiedPracticeFacts(ctx, 0, 100)
	check(err)
	if len(rolledBack) != 0 {
		t.Fatal("rolled back fact visible")
	}
	check(apply(publisher).Execute(ctx, accepted))
	check(apply(publisher).Execute(ctx, accepted))

	check(VerifyPracticeMappings(ctx, primary))
	if countEvents(accepted.SubmissionID) != 1 {
		t.Fatal("duplicate event")
	}
	var payload []byte
	var eventID string
	key := strconv.FormatInt(accepted.SubmissionID, 10)
	check(primary.QueryRowContext(ctx, `SELECT p.payload,f.event_id FROM outbox_facts f JOIN outbox_publications p ON p.fact_id=f.id WHERE f.producer='submission' AND f.kind='submission' AND f.aggregate_key=$1`, key).Scan(&payload, &eventID))
	var earned contestJudgedEnvelope
	check(json.Unmarshal(payload, &earned))
	if earned.ID != eventID || earned.Data.AttemptID != accepted.AttemptID || earned.Data.Track != "dsa" || earned.Data.Verdict != "accepted" || bytes.Contains(payload, []byte("contest_id")) || bytes.Contains(payload, []byte("admitted_at")) {
		t.Fatal("invalid practice evidence")
	}
	digest := sha256.Sum256(payload)
	verify := func() {
		t.Helper()
		facts, err := history.ReadQualifiedPracticeFacts(ctx, 0, 100)
		check(err)
		if len(facts) != 1 {
			t.Fatal("expected one recovered fact")
		}
		fact := facts[0]
		if fact.Position != 1 || fact.EventID != eventID || fact.Key != key || fact.AttemptID != accepted.AttemptID || !bytes.Equal(fact.Value, payload) || !bytes.Equal(fact.Digest, digest[:]) {
			t.Fatal("recovery differs from committed publication")
		}
		tail, err := history.ReadQualifiedPracticeFacts(ctx, fact.Position, 100)
		check(err)
		if len(tail) != 0 {
			t.Fatal("cursor replayed fact")
		}
	}
	verify()
	replacement := judge.ResultMessage{SubmissionID: accepted.SubmissionID, AttemptID: rejudge(accepted.SubmissionID), Status: "WRONG_ANSWER"}
	check(apply(publisher).Execute(ctx, accepted))
	check(apply(publisher).Execute(ctx, replacement))
	current, err := submissions.GetByID(ctx, accepted.SubmissionID)
	check(err)
	if current.Status != entity.StatusWrongAnswer || countEvents(accepted.SubmissionID) != 1 {
		t.Fatal("rejudge did not preserve original practice event")
	}
	verify()

	// Delay the first commit after allocating its position. A competing verdict
	// cannot publish a later cursor while the first fact is still invisible.
	first, second := create(&dsa), create(&dsa)
	locked := make(chan int, 1)
	release := make(chan struct{})
	defer close(release)
	hold := judgedSQLPublisherFunc(func(c context.Context, id int64, attempt string) error {
		if err := publisher.PublishJudged(c, id, attempt); err != nil {
			return err
		}
		var pid int
		if err := getDB(c, db).Raw("SELECT pg_backend_pid()").Scan(&pid).Error; err != nil {
			return err
		}
		locked <- pid
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	done := make(chan error, 2)
	go func() { done <- apply(hold).Execute(ctx, first) }()
	var pid int
	select {
	case pid = <-locked:
	case err := <-done:
		t.Fatalf("first writer exited early: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	other := resultuc.NewApplyJudgeResultUseCaseWithJudgedPublisher(submissions, results, tx, &judgedSQLHub{}, nil, nil, publisher, attempts)
	go func() { done <- other.Execute(ctx, second) }()
	for {
		var waiting bool
		check(primary.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)))", pid).Scan(&waiting))
		if waiting {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("writer bypassed cursor serialization: %v", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	verify()
	release <- struct{}{}
	check(<-done)
	check(<-done)
	for i, msg := range []judge.ResultMessage{first, second} {
		page, err := history.ReadQualifiedPracticeFacts(ctx, int64(i+1), 1)
		check(err)
		if len(page) != 1 || page[0].Position != int64(i+2) || page[0].AttemptID != msg.AttemptID {
			t.Fatal("late commit lost or reordered")
		}
	}
	t.Run("missing tail fails closed", func(t *testing.T) {
		sentinel := errors.New("rollback counter corruption")
		err := db.Transaction(func(local *gorm.DB) error {
			if err := local.Exec("UPDATE submission_practice_cursor SET last_position=last_position+1").Error; err != nil {
				return err
			}
			facts, err := NewPracticeHistory(local).ReadQualifiedPracticeFacts(ctx, 4, 100)
			if err == nil || len(facts) != 0 {
				t.Fatal("missing anchor at caught-up cursor")
			}
			facts, err = NewPracticeHistory(local).ReadQualifiedPracticeFacts(ctx, 3, 100)
			if err == nil || len(facts) != 0 {
				t.Fatal("missing tail appeared caught up")
			}
			facts, err = NewPracticeHistory(local).ReadQualifiedPracticeFacts(ctx, 0, 100)
			if err == nil || len(facts) != 0 {
				t.Fatal("missing tail returned partial page")
			}
			return sentinel
		})
		if !errors.Is(err, sentinel) {
			t.Fatal(err)
		}
	})
	if _, err := history.ReadQualifiedPracticeFacts(ctx, 4, 100); err == nil {
		t.Fatal("foreign future cursor accepted")
	}

	t.Run("foreign shared fact rejected at tail", func(t *testing.T) {
		sentinel := errors.New("rollback foreign fact")
		err := db.Transaction(func(local *gorm.DB) error {
			if err := local.Exec("UPDATE outbox_facts SET producer='foreign' WHERE event_id=(SELECT event_id FROM submission_practice_facts WHERE position=3)").Error; err != nil {
				return err
			}
			rows, err := NewPracticeHistory(local).ReadQualifiedPracticeFacts(ctx, 3, 100)
			if err == nil || len(rows) != 0 {
				t.Fatal("foreign fact accepted")
			}
			return sentinel
		})
		if !errors.Is(err, sentinel) {
			t.Fatal(err)
		}
	})

	t.Run("joined pages preserve cursor order across merge joins", func(t *testing.T) {
		// Insert in one order and publish in the opposite order. A join on the
		// submission identity must not determine the order of recovery facts.
		messages := make([]judge.ResultMessage, 12)
		for i := range messages {
			messages[i] = create(&dsa)
		}
		for i := len(messages) - 1; i >= 0; i-- {
			check(apply(publisher).Execute(ctx, messages[i]))
		}
		check(db.Transaction(func(local *gorm.DB) error {
			for _, stmt := range []string{"SET LOCAL enable_hashjoin = off", "SET LOCAL enable_nestloop = off", "SET LOCAL jit = off"} {
				if err := local.Exec(stmt).Error; err != nil {
					return err
				}
			}
			reader := NewPracticeHistory(local)
			after := int64(3)
			for i := len(messages) - 1; i >= 0; {
				page, err := reader.ReadQualifiedPracticeFacts(ctx, after, 5)
				if err != nil {
					return err
				}
				if len(page) != min(5, i+1) {
					return errors.New("incomplete recovery page")
				}
				for _, row := range page {
					after++
					if row.Position != after || row.AttemptID != messages[i].AttemptID {
						return errors.New("recovery position mismatch")
					}
					i--
				}
			}
			tail, err := reader.ReadQualifiedPracticeFacts(ctx, after, 5)
			if err != nil {
				return err
			}
			if len(tail) != 0 {
				return errors.New("nonempty tail")
			}
			return nil
		}))
	})
}
