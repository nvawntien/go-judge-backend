package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	judge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/outbox"
	shared "go-judge-system/pkg/outbox/postgres"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/submission/internal/application/port/outbound"
	contestuc "go-judge-system/services/submission/internal/application/usecase/contest"
	resultuc "go-judge-system/services/submission/internal/application/usecase/result"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
	"gorm.io/gorm"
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
