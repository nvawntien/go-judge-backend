package community

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type lookupDouble struct {
	review Review
	calls  int
	err    error
}

func (r *lookupDouble) Get(context.Context, string) (Review, error) {
	r.calls++
	return r.review, r.err
}

type unitKey struct{}
type pendingWork struct {
	claims, decisions int
	publications      []outbound.ReviewPublication
}
type savedCommand struct {
	command reviewlifecycle.Command
	result  reviewlifecycle.Outcome
}
type unitDouble struct {
	commands                        map[string]savedCommand
	committed                       pendingWork
	claimErr, decisionErr, finalErr error
	now                             time.Time
	active                          *pendingWork
	cancel                          context.CancelFunc
	last                            reviewlifecycle.Command
}

func (u *unitDouble) Execute(ctx context.Context, c reviewlifecycle.Command, work func(context.Context, outbound.ReviewTransaction) (reviewlifecycle.Outcome, error)) (reviewlifecycle.Outcome, error) {
	u.last = c
	if prior, ok := u.commands[c.ID]; ok {
		if prior.command != c {
			return reviewlifecycle.Outcome{}, reviewlifecycle.ErrConflict
		}
		return prior.result, nil
	}
	staged := &pendingWork{}
	u.active = staged
	defer func() { u.active = nil }()
	result, err := work(context.WithValue(ctx, unitKey{}, staged), u)
	if err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	u.committed.claims += staged.claims
	u.committed.decisions += staged.decisions
	u.committed.publications = append(u.committed.publications, staged.publications...)
	u.commands[c.ID] = savedCommand{c, result}
	if u.cancel != nil {
		u.cancel()
	}
	return result, u.finalErr
}
func (u *unitDouble) Recover(_ context.Context, c reviewlifecycle.Command) (reviewlifecycle.Outcome, error) {
	prior, ok := u.commands[c.ID]
	if !ok {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
	}
	if prior.command != c {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrConflict
	}
	return prior.result, nil
}
func (u *unitDouble) Reserve(context.Context, reviewlifecycle.FrozenBinding) error   { return nil }
func (u *unitDouble) Supersede(context.Context, reviewlifecycle.FrozenBinding) error { return nil }
func (u *unitDouble) Claim(context.Context, reviewlifecycle.FrozenBinding) error {
	if u.claimErr != nil {
		return u.claimErr
	}
	u.active.claims++
	return nil
}
func (u *unitDouble) Decide(_ context.Context, _ reviewlifecycle.FrozenBinding, d reviewlifecycle.Decision) (reviewlifecycle.DecisionReceipt, error) {
	if u.decisionErr != nil {
		return reviewlifecycle.DecisionReceipt{}, u.decisionErr
	}
	u.active.decisions++
	return reviewlifecycle.DecisionReceipt{ID: d.ID, DecidedAt: u.now}, nil
}

type publicationsDouble struct {
	unit *unitDouble
	err  error
}

func (p *publicationsDouble) Publish(ctx context.Context, items []outbound.ReviewPublication) error {
	if ctx.Value(unitKey{}) != p.unit.active || p.unit.active == nil {
		return errors.New("publication outside owning transaction")
	}
	if p.err != nil {
		return p.err
	}
	p.unit.active.publications = append(p.unit.active.publications, items...)
	return nil
}
func fixture(kind reviewlifecycle.Kind) (Actor, *lookupDouble, *unitDouble, *publicationsDouble, *Moderation) {
	b := reviewlifecycle.FrozenBinding{ReviewID: uuid.NewString(), ContentID: uuid.NewString(), RevisionID: uuid.NewString(), Kind: kind}
	subject := "9223372036854775807"
	if kind == reviewlifecycle.Problem {
		b.DatasetID = uuid.NewString()
		b.ReferenceSolutionRevisionID = uuid.NewString()
	} else {
		b.ValidatorRevision = reviewlifecycle.QuizValidatorRevision
		subject = uuid.NewString()
	}
	actor := Actor{ID: uuid.NewString(), Role: rbac.RoleModerator}
	lookup := &lookupDouble{review: Review{Binding: b, AuthorID: uuid.NewString(), Subject: subject, Track: contenttrack.DSA}}
	unit := &unitDouble{commands: map[string]savedCommand{}, now: time.Date(2026, 12, 11, 5, 0, 0, 123, time.UTC)}
	pub := &publicationsDouble{unit: unit}
	return actor, lookup, unit, pub, NewModeration(lookup, unit, pub, func() time.Time { return unit.now })
}

func TestCommunityClaimCanonicalBindingAndReplay(t *testing.T) {
	for _, kind := range []reviewlifecycle.Kind{reviewlifecycle.Problem, reviewlifecycle.Quiz} {
		t.Run(string(kind), func(t *testing.T) {
			actor, lookup, unit, _, usecase := fixture(kind)
			commandID := uuid.NewString()
			for range 2 {
				got, err := usecase.Claim(context.Background(), actor, commandID, lookup.review.Binding.ReviewID)
				if err != nil || got.ID != lookup.review.Binding.ReviewID {
					t.Fatalf("%+v %v", got, err)
				}
			}
			if unit.committed.claims != 1 || unit.last.AuthorID != lookup.review.AuthorID || unit.last.ActorID != actor.ID {
				t.Fatalf("claims=%d command=%+v", unit.committed.claims, unit.last)
			}
			lookup.review.Binding.RevisionID = uuid.NewString()
			if _, err := usecase.Claim(context.Background(), actor, commandID, lookup.review.Binding.ReviewID); !errors.Is(err, reviewlifecycle.ErrConflict) {
				t.Fatal(err)
			}
		})
	}
}

func TestCommunityDecisionAtomicPublicationAndPrivacy(t *testing.T) {
	for _, kind := range []reviewlifecycle.Kind{reviewlifecycle.Problem, reviewlifecycle.Quiz} {
		for _, typ := range []string{"changes_requested", "rejected", "approved"} {
			t.Run(string(kind)+"/"+typ, func(t *testing.T) {
				actor, lookup, unit, _, usecase := fixture(kind)
				private := "private author feedback"
				decision := reviewlifecycle.Decision{ID: uuid.NewString(), Type: typ, Comment: &private}
				if typ == "rejected" {
					decision.Category = "quality"
					decision.Reason = &private
				}
				commandID := uuid.NewString()
				for range 2 {
					got, err := usecase.Decide(context.Background(), actor, commandID, lookup.review.Binding.ReviewID, decision)
					if err != nil || got.ID != decision.ID {
						t.Fatalf("%+v %v", got, err)
					}
				}
				if unit.committed.decisions != 1 || len(unit.committed.publications) != 1 {
					t.Fatalf("%+v", unit.committed)
				}
				event := unit.committed.publications[0]
				if event.Subject != lookup.review.Subject || event.UserID != lookup.review.AuthorID || event.ReviewID != lookup.review.Binding.ReviewID || event.DecisionID != decision.ID || !event.OccurredAt.Equal(unit.now) || event.ReasonCategory != decision.Category {
					t.Fatalf("%+v", event)
				}
				raw, _ := json.Marshal(event)
				if strings.Contains(string(raw), private) {
					t.Fatal("private text projected to publication")
				}
				changed := "changed private feedback"
				decision.Comment = &changed
				if _, err := usecase.Decide(context.Background(), actor, commandID, lookup.review.Binding.ReviewID, decision); !errors.Is(err, reviewlifecycle.ErrConflict) {
					t.Fatalf("changed decision replay: %v", err)
				}
			})
		}
	}
}

func TestCommunityDecisionRollbackAndUnavailableApproval(t *testing.T) {
	for _, failure := range []string{"publication", "claim", "approval-cutover"} {
		t.Run(failure, func(t *testing.T) {
			actor, lookup, unit, pub, usecase := fixture(reviewlifecycle.Problem)
			comment := "private"
			decision := reviewlifecycle.Decision{ID: uuid.NewString(), Type: "changes_requested", Comment: &comment}
			switch failure {
			case "publication":
				pub.err = errors.New("private SQL error")
			case "claim":
				unit.decisionErr = reviewlifecycle.ErrConflict
			case "approval-cutover":
				decision.Type = "approved"
				unit.decisionErr = reviewlifecycle.ErrUnavailable
			}
			_, err := usecase.Decide(context.Background(), actor, uuid.NewString(), lookup.review.Binding.ReviewID, decision)
			if err == nil || strings.Contains(err.Error(), "private") || unit.committed.decisions != 0 || len(unit.committed.publications) != 0 || len(unit.commands) != 0 {
				t.Fatalf("err=%v state=%+v", err, unit.committed)
			}
		})
	}
}

func TestCommunityClaimAccessAndCanonicalLookup(t *testing.T) {
	for _, test := range []string{"user", "unknown-role", "deleted", "premium", "unknown-track", "changed-review", "missing-owner", "lookup-outage"} {
		t.Run(test, func(t *testing.T) {
			actor, lookup, unit, _, usecase := fixture(reviewlifecycle.Problem)
			reviewID := lookup.review.Binding.ReviewID
			switch test {
			case "user":
				actor.Role = rbac.RoleUser
			case "unknown-role":
				actor.Role = "superadmin"
			case "deleted":
				lookup.review.Deleted = true
			case "premium":
				lookup.review.Track = contenttrack.BeyondLeetcode
			case "unknown-track":
				lookup.review.Track = "reserved"
			case "changed-review":
				lookup.review.Binding.ReviewID = uuid.NewString()
			case "missing-owner":
				lookup.review.AuthorID = ""
			case "lookup-outage":
				lookup.err = errors.New("private SQL failure")
			}
			_, err := usecase.Claim(context.Background(), actor, uuid.NewString(), reviewID)
			if err == nil || unit.committed.claims != 0 || strings.Contains(err.Error(), "private") {
				t.Fatalf("err=%v state=%+v", err, unit.committed)
			}
			if (test == "user" || test == "unknown-role") && lookup.calls != 0 {
				t.Fatal("unauthorized actor reached lookup")
			}
		})
	}
}

func TestCommunityCommitUncertaintyIsRetainedAndReplayDoesNotMutate(t *testing.T) {
	actor, lookup, unit, _, usecase := fixture(reviewlifecycle.Quiz)
	ctx, cancel := context.WithCancel(context.Background())
	unit.cancel = cancel
	unit.finalErr = reviewlifecycle.ErrCommitUncertain
	commandID := uuid.NewString()
	if _, err := usecase.Claim(ctx, actor, commandID, lookup.review.Binding.ReviewID); err != reviewlifecycle.ErrCommitUncertain {
		t.Fatal(err)
	}
	unit.cancel = nil
	unit.finalErr = nil
	if _, err := usecase.Claim(context.Background(), actor, commandID, lookup.review.Binding.ReviewID); err != nil {
		t.Fatal(err)
	}
	if unit.committed.claims != 1 {
		t.Fatalf("claims=%d", unit.committed.claims)
	}
}

func TestCommunitySubmissionEligibility(t *testing.T) {
	actor, lookup, unit, _, _ := fixture(reviewlifecycle.Quiz)
	actor.ID = lookup.review.AuthorID
	actor.Role = rbac.RoleUser
	binding := lookup.review.Binding
	base := EligibilityEvidence{Track: contenttrack.DSA, AuthorID: actor.ID, Binding: binding, AccountEligible: true, DistinctAccepted: 5, ObservedAt: unit.now, ValidUntil: unit.now.Add(time.Second)}
	for _, test := range []string{"eligible", "four-accepted", "unverified", "missing", "changed-binding", "future", "at-expiry", "premium", "limit", "same-review-replay"} {
		t.Run(test, func(t *testing.T) {
			e := base
			ep := &e
			track := contenttrack.DSA
			var reservations []reviewlifecycle.Reservation
			switch test {
			case "four-accepted":
				e.DistinctAccepted = 4
			case "unverified":
				e.AccountEligible = false
			case "missing":
				ep = nil
			case "changed-binding":
				e.Binding.RevisionID = uuid.NewString()
			case "future":
				e.ObservedAt = unit.now.Add(time.Nanosecond)
			case "at-expiry":
				e.ValidUntil = unit.now
			case "premium":
				track = contenttrack.BeyondLeetcode
				e.Track = track
				actor.PremiumUntil = unit.now.Add(time.Hour)
			}
			if test == "limit" || test == "same-review-replay" {
				for i := 0; i < 3; i++ {
					b := binding
					b.ReviewID = uuid.NewString()
					b.ContentID = uuid.NewString()
					reservations = append(reservations, reviewlifecycle.Reservation{AuthorID: actor.ID, Binding: b, State: reviewlifecycle.Pending})
				}
				if test == "same-review-replay" {
					reservations[0].Binding = binding
				}
			}
			err := CheckSubmissionEligibility(actor, track, binding, ep, reservations, unit.now)
			if test == "eligible" || test == "premium" || test == "same-review-replay" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil {
				t.Fatal("ineligible admission allowed")
			}
			if test == "four-accepted" && !errors.Is(err, domain.ErrPermissionDenied) {
				t.Fatal(err)
			}
			if test == "limit" && !errors.Is(err, reviewlifecycle.ErrLimit) {
				t.Fatal(err)
			}
		})
	}
}
