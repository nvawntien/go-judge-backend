package postgres

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/application/usecase/quiz"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

func TestPremiumQuizPostgres(t *testing.T) {
	if os.Getenv("ASTRACODE_PREMIUM_QUIZ_SQL") != "1" {
		t.Skip("requires isolated Premium Problem fixture")
	}
	db := reviewPublicationSQLDatabase(t)
	var cursor int64
	if err := db.QueryRow("SELECT last_position FROM quiz_practice_cursor WHERE singleton").Scan(&cursor); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	f := publishPremiumQuiz(t, db)
	store, err := NewQuizEvaluationWithRecovery(db)
	check(err)
	svc := quiz.New(store, store, time.Now)
	ans := quizEvaluationAnswer(f)
	if _, err = svc.Read(ctx, ans.Actor, f.quiz); !errors.Is(err, quiz.ErrNotFound) {
		t.Fatal("free read", err)
	}
	if _, err = svc.Evaluate(ctx, ans); !errors.Is(err, quiz.ErrNotFound) {
		t.Fatal("free answer", err)
	}
	if a, b, c := quizEvaluationCount(t, db, ans.AttemptID); a+b+c != 0 {
		t.Fatal("denied side effects")
	}
	ans.Actor.PremiumUntil = time.Now().Add(time.Hour)
	_, err = svc.Read(ctx, ans.Actor, f.quiz)
	check(err)
	for i := 0; i < 2; i++ {
		result, err := svc.Evaluate(requestctx.WithCorrelation(ctx, uuid.NewString(), "gateway"), ans)
		check(err)
		if !result.Correct {
			t.Fatal("missing credit")
		}
	}
	ans.Actor.PremiumUntil = time.Now().Add(-time.Second)
	if _, err = svc.Evaluate(ctx, ans); !errors.Is(err, quiz.ErrNotFound) {
		t.Fatal("expired replay", err)
	}
	var n int
	check(db.QueryRow("SELECT count(*) FROM quiz_practice_facts f JOIN quiz_evaluation_attempts a USING (attempt_id) WHERE a.attempt_id=$1 AND a.track='beyond-leetcode'", ans.AttemptID).Scan(&n))
	if n != 1 {
		t.Fatal("practice facts", n)
	}
	facts, err := store.ReadQualifiedQuizFacts(ctx, cursor, 100)
	check(err)
	saved := quizEvaluationStored(t, db, ans.AttemptID)
	if len(facts) != 1 || facts[0].Key != ans.AttemptID || !bytes.Equal(facts[0].Value, saved.payload) || !bytes.Contains(facts[0].Value, []byte("beyond-leetcode")) {
		t.Fatal("premium recovery evidence")
	}
}

// Only admission evidence is synthetic. Draft, precheck, moderation and publication
// use the owning store. The local fixture never writes learner outcomes.
type pilotQuestion struct {
	Question      string
	Options       []string
	CorrectOption int
	Explanation   string
}

func publishPremiumQuiz(t *testing.T, db *sql.DB) *publicationSQLCase {
	return publishPilotQuestion(t, db, pilotQuestion{
		Question: "Which zero-based page contains address 4096 with 4096-byte pages?",
		Options:  []string{"1", "0", "4096", "2"}, CorrectOption: 1, Explanation: "Page zero ends at address 4095.",
	})
}

func publishPilotQuestion(t *testing.T, db *sql.DB, q pilotQuestion) *publicationSQLCase {
	t.Helper()
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	f := &publicationSQLCase{db: db, author: uuid.NewString(), quiz: uuid.NewString(), content: uuid.NewString(), revision: uuid.NewString(), review: uuid.NewString(), admission: uuid.NewString()}
	draft, err := NewQuizDraftStore(db)
	check(err)
	track := contenttrack.BeyondLeetcode
	actor := community.Actor{ID: f.author, Role: rbac.RoleUser}
	input := community.QuizDraftInput{Track: &track, QuizID: f.quiz, ContentID: f.content, RevisionID: f.revision, RevisionNumber: 1, Question: q.Question, Options: q.Options, CorrectOption: q.CorrectOption, Explanation: q.Explanation}
	authoring := community.NewQuizAuthoring(draft, nil, nil, nil)
	if _, err = authoring.SaveDraft(ctx, actor, input); !errors.Is(err, domain.ErrPermissionDenied) {
		t.Fatal("free draft", err)
	}
	actor.PremiumUntil = time.Now().Add(time.Hour)
	for i := 0; i < 2; i++ {
		_, err = authoring.SaveDraft(ctx, actor, input)
		check(err)
	}
	input.Track = nil
	if _, err = authoring.SaveDraft(ctx, actor, input); !errors.Is(err, reviewlifecycle.ErrConflict) {
		t.Fatal("track change", err)
	}
	u, w := f.unit(t)
	in := admissionFixtureInput(f)
	e := observeQuizFixture(t, db, actor, in, time.Second)
	expired := actor
	expired.PremiumUntil = time.Now().Add(-time.Second)
	if _, err = u.AdmitQuiz(ctx, w, expired, in, e); !errors.Is(err, domain.ErrPermissionDenied) {
		t.Fatal("expired admission", err)
	}
	_, err = u.AdmitQuiz(ctx, w, actor, in, e)
	check(err)
	_, err = u.CompleteQuizPrecheck(ctx, w, quizPrecheckInput(f))
	check(err)
	staff := community.Actor{ID: uuid.NewString(), Role: rbac.RoleModerator}
	mod := community.NewModeration(NewCommunityReviewLookup(db), u, w, time.Now)
	_, err = mod.Claim(ctx, staff, uuid.NewString(), f.review)
	check(err)
	_, err = mod.Decide(ctx, staff, uuid.NewString(), f.review, reviewlifecycle.Decision{ID: uuid.NewString(), Type: "approved"})
	check(err)
	return f
}
