package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type noAdmissionAccountRPC struct{ t *testing.T }

func (a noAdmissionAccountRPC) ObserveAccount(context.Context, outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error) {
	a.t.Fatal("owner RPC ran before primary recovery")
	return outbound.ReviewAccountObservation{}, reviewlifecycle.ErrUnavailable
}

// Authorization is exercised at the application boundary. This test proves the
// adapter forwards the canonical binding and all retry IDs to owning recovery,
// without consulting a second lookup or starting another publication.
func TestCommunityQuizPrecheckForwardsCanonicalCommandToOwningRecovery(t *testing.T) {
	primary, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = primary.Close() })
	adapter, err := NewCommunityQuizAdmissions(primary)
	if err != nil {
		t.Fatal(err)
	}
	actor := community.Actor{ID: lookupAuthorID, Role: rbac.RoleUser}
	current := community.Review{AuthorID: lookupAuthorID, Subject: lookupQuizID, Binding: reviewlifecycle.FrozenBinding{ReviewID: lookupReviewID, ContentID: lookupContentID, RevisionID: lookupRevisionID, Kind: reviewlifecycle.Quiz, ValidatorRevision: reviewlifecycle.QuizValidatorRevision}}
	ids := community.QuizPrecheckCommand{CommandID: uuid.NewString(), ID: uuid.NewString(), AttemptID: uuid.NewString()}
	input := QuizPrecheckInput{CommandID: ids.CommandID, PrecheckID: ids.ID, AttemptID: ids.AttemptID, AuthorID: current.AuthorID, ActorID: actor.ID, Binding: current.Binding}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	command := reviewlifecycle.Command{ID: ids.CommandID, AuthorID: current.AuthorID, ActorID: actor.ID, ContentID: current.Binding.ContentID, RevisionID: current.Binding.RevisionID, Purpose: "complete-precheck", PayloadSHA256: hex.EncodeToString(digest[:])}
	result := reviewlifecycle.Outcome{ID: ids.ID}
	expectReviewLocks(mock, command)
	mock.ExpectQuery(regexp.QuoteMeta(reviewCommandRead)).WithArgs(command.ID).WillReturnRows(reviewCommandRows(command, result))
	mock.ExpectRollback()
	got, err := adapter.Complete(context.Background(), actor, current, ids)
	if err != nil || got != result {
		t.Fatal("canonical recovery input changed", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCommunityQuizAdmissionsUsesOwningRecoveryBeforeRPC(t *testing.T) {
	if _, err := NewCommunityQuizAdmissions(nil); err == nil {
		t.Fatal("nil owning pool accepted")
	}
	primary, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = primary.Close() })
	adapter, err := NewCommunityQuizAdmissions(primary)
	if err != nil {
		t.Fatal(err)
	}
	actor := community.Actor{ID: uuid.NewString(), Role: rbac.RoleUser}
	in := community.QuizSubmissionInput{CommandID: uuid.NewString(), RequestID: uuid.NewString(), AdmissionID: uuid.NewString(), ReviewID: uuid.NewString(), QuizID: uuid.NewString(), RevisionID: uuid.NewString()}
	mock.ExpectQuery(`SELECT id::text FROM public.review_contents WHERE quiz_id=\$1 AND author_id=\$2 AND kind='quiz'`).
		WithArgs(in.QuizID, actor.ID).WillReturnError(errors.New("PRIVATE DATABASE DETAILS"))
	u := community.NewQuizSubmission(adapter, noAdmissionAccountRPC{t}, nil, "community-eligibility-v1", 5*time.Second, time.Now)
	got, err := u.Submit(context.Background(), actor, in)
	if !errors.Is(err, reviewlifecycle.ErrUnavailable) || got.ID != "" {
		t.Fatal("owning outage was not sanitized", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
