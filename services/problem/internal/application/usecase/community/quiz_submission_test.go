package community

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type quizAdmissionsDouble struct {
	lookup                  ReviewLookup
	committed               bool
	findErr, admitErr       error
	finds, previews, writes int
	evidence                AdmissionEvidence
	resultID                string
	cancel                  context.CancelFunc
}

func (s *quizAdmissionsDouble) Find(_ context.Context, _ string, in QuizSubmissionInput) (reviewlifecycle.Outcome, bool, error) {
	s.finds++
	if s.cancel != nil {
		s.cancel()
	}
	if s.committed {
		id := in.ReviewID
		if s.resultID != "" {
			id = s.resultID
		}
		return reviewlifecycle.Outcome{ID: id}, true, s.findErr
	}
	return reviewlifecycle.Outcome{}, false, s.findErr
}

func (s *quizAdmissionsDouble) DraftLookup(_ string, _ QuizSubmissionInput) ReviewLookup {
	s.previews++
	return s.lookup
}

func (s *quizAdmissionsDouble) Admit(_ context.Context, _ Actor, in QuizSubmissionInput, e AdmissionEvidence) (reviewlifecycle.Outcome, error) {
	s.writes++
	s.evidence = e
	if s.admitErr == nil || errors.Is(s.admitErr, reviewlifecycle.ErrCommitUncertain) {
		s.committed = true
	}
	return reviewlifecycle.Outcome{ID: in.ReviewID}, s.admitErr
}

func submissionFixture(t *testing.T) (Actor, QuizSubmissionInput, *quizAdmissionsDouble, outbound.ReviewAccountAuthority, outbound.ReviewSolveAuthority, time.Time) {
	t.Helper()
	a, lookup, unit, _, _ := fixture(reviewlifecycle.Quiz)
	a.ID, a.Role = lookup.review.AuthorID, rbac.RoleUser
	in := QuizSubmissionInput{CommandID: uuid.NewString(), RequestID: uuid.NewString(), AdmissionID: uuid.NewString(), ReviewID: lookup.review.Binding.ReviewID, QuizID: lookup.review.Subject, RevisionID: lookup.review.Binding.RevisionID}
	store := &quizAdmissionsDouble{lookup: lookup}
	accounts := accountObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error) {
		return outbound.ReviewAccountObservation{Request: r, Eligible: true, ObservedAt: unit.now.Add(-time.Second)}, nil
	})
	solves := solveObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error) {
		return outbound.ReviewSolveObservation{Request: r, DistinctAccepted: 5, ObservedAt: unit.now}, nil
	})
	return a, in, store, accounts, solves, unit.now
}

func TestQuizSubmissionCarriesOriginalEvidenceAndRecoversBeforeAuthorities(t *testing.T) {
	a, in, store, accounts, solves, now := submissionFixture(t)
	store.admitErr = reviewlifecycle.ErrCommitUncertain
	u := NewQuizSubmission(store, accounts, solves, "community-eligibility-v1", 5*time.Second, func() time.Time { return now })
	if got, err := u.Submit(context.Background(), a, in); !errors.Is(err, reviewlifecycle.ErrCommitUncertain) || got.ID != "" {
		t.Fatalf("uncertain admission: %+v %v", got, err)
	}
	if store.writes != 1 || store.evidence.Request.RequestID != in.RequestID || store.evidence.Request.AuthorID != a.ID || store.evidence.PolicyRevision != "community-eligibility-v1" || !store.evidence.Eligibility.ValidUntil.Equal(now.Add(4*time.Second)) {
		t.Fatal("original binding, observations or expiry lost")
	}
	// A committed retry works even when owner RPC adapters are unavailable.
	u = NewQuizSubmission(store, nil, nil, "", 0, nil)
	got, err := u.Submit(context.Background(), a, in)
	if err != nil || got.ID != in.ReviewID || store.finds != 2 || store.previews != 1 || store.writes != 1 {
		t.Fatalf("replay observed or wrote again: %+v %v %+v", got, err, store)
	}
}

func TestQuizSubmissionDenialAndUnavailableNeverAdmit(t *testing.T) {
	for _, mode := range []string{"guest", "bad id", "primary outage", "account outage", "four solves", "revision changed", "missing policy"} {
		t.Run(mode, func(t *testing.T) {
			a, in, store, accounts, solves, now := submissionFixture(t)
			policy, want := "community-eligibility-v1", reviewlifecycle.ErrUnavailable
			switch mode {
			case "guest":
				a = Actor{}
				want = domain.ErrActorUnauthenticated
			case "bad id":
				in.AdmissionID = "bad"
				want = reviewlifecycle.ErrInvalid
			case "primary outage":
				store.findErr = errors.New("PRIVATE STORE DETAILS")
			case "account outage":
				accounts = nil
			case "four solves":
				solves = solveObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error) {
					return outbound.ReviewSolveObservation{Request: r, DistinctAccepted: 4, ObservedAt: now}, nil
				})
				want = domain.ErrPermissionDenied
			case "revision changed":
				in.RevisionID = uuid.NewString()
				want = reviewlifecycle.ErrConflict
			case "missing policy":
				policy = ""
			}
			u := NewQuizSubmission(store, accounts, solves, policy, 5*time.Second, func() time.Time { return now })
			got, err := u.Submit(context.Background(), a, in)
			if !errors.Is(err, want) || got.ID != "" || store.writes != 0 {
				t.Fatalf("unsafe admission: %+v %v writes=%d", got, err, store.writes)
			}
			if (mode == "guest" || mode == "bad id") && store.finds != 0 {
				t.Fatal("invalid caller reached persistence")
			}
		})
	}
}

func TestQuizSubmissionCanceledOrMismatchedRecoveryDoesNotObserve(t *testing.T) {
	for _, mismatch := range []bool{false, true} {
		a, in, store, _, _, _ := submissionFixture(t)
		store.committed = true
		ctx, cancel := context.WithCancel(context.Background())
		if mismatch {
			store.resultID = uuid.NewString()
		} else {
			store.cancel = cancel
		}
		u := NewQuizSubmission(store, nil, nil, "", 0, nil)
		got, err := u.Submit(ctx, a, in)
		cancel()
		if err == nil || got.ID != "" || store.previews != 0 || store.writes != 0 {
			t.Fatal("invalid recovery escaped or performed new work", got, err)
		}
	}
}
