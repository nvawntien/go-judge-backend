// Package community implements Community review operations using the existing
// owning review transaction and publication ports.
package community

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// Actor must be constructed from verified identity, never request-body fields.
type Actor struct {
	ID           string
	Role         rbac.Role
	PremiumUntil time.Time
}

// Review contains canonical current ownership and exact retained review inputs.
// No private statement, solution, testcase or decision text is needed for lookup.
type Review struct {
	Binding           reviewlifecycle.FrozenBinding
	AuthorID, Subject string
	Track             contenttrack.Track
	Deleted           bool
}

// ReviewLookup reads owning review/content authority. The existing UoW rechecks
// author/current-cycle/frozen-input/claim bindings under its own locks.
type ReviewLookup interface {
	Get(context.Context, string) (Review, error)
}

type ReferenceVerifier interface {
	VerifyPassedReference(context.Context, reviewlifecycle.FrozenBinding) error
}

type Moderation struct {
	references   ReferenceVerifier
	lookup       ReviewLookup
	unit         outbound.ReviewUnitOfWork
	publications outbound.ReviewPublications
	now          func() time.Time
}

func NewModeration(lookup ReviewLookup, unit outbound.ReviewUnitOfWork, publications outbound.ReviewPublications, now func() time.Time) *Moderation {
	if now == nil {
		now = time.Now
	}
	return &Moderation{lookup: lookup, unit: unit, publications: publications, now: now}
}

// NewReferenceModeration enables only the staff path backed by a committed
// reference claim and pass. Ordinary quiz-only profiles remain closed.
func NewReferenceModeration(lookup ReviewLookup, unit outbound.ReviewUnitOfWork, publications outbound.ReviewPublications, now func() time.Time, refs ReferenceVerifier) *Moderation {
	u := NewModeration(lookup, unit, publications, now)
	u.references = refs
	return u
}

func validID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && id.String() == value
}

func (a Actor) validate() error {
	if !validID(a.ID) || a.Role.Level() == 0 {
		return domain.ErrActorUnauthenticated
	}
	return nil
}

func (u *Moderation) load(ctx context.Context, actor Actor, reviewID string) (Review, error) {
	if err := ctx.Err(); err != nil {
		return Review{}, err
	}
	if err := actor.validate(); err != nil {
		return Review{}, err
	}
	if !actor.Role.AtLeast(rbac.RoleModerator) {
		return Review{}, domain.ErrPermissionDenied
	}
	if !validID(reviewID) {
		return Review{}, reviewlifecycle.ErrInvalid
	}
	if u == nil || u.lookup == nil || u.unit == nil || u.now == nil {
		return Review{}, reviewlifecycle.ErrUnavailable
	}
	r, err := u.lookup.Get(ctx, reviewID)
	if err != nil {
		return Review{}, operationError(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return Review{}, err
	}
	if r.Binding.Validate() != nil || r.Binding.ReviewID != reviewID || !validID(r.AuthorID) || !r.Track.Valid() {
		return Review{}, reviewlifecycle.ErrUnavailable
	}
	if r.Binding.Kind == reviewlifecycle.Problem {
		if r.AuthorID == actor.ID {
			return Review{}, domain.ErrPermissionDenied
		}
		id, err := strconv.ParseInt(r.Subject, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != r.Subject {
			return Review{}, reviewlifecycle.ErrUnavailable
		}
	} else if !validID(r.Subject) {
		return Review{}, reviewlifecycle.ErrUnavailable
	}
	if r.Deleted {
		return Review{}, domain.ErrProblemNotFound
	}
	if contenttrack.TrackAccess(r.Track, actor.Role, actor.PremiumUntil, u.now()) != contenttrack.Full {
		return Review{}, domain.ErrPermissionDenied
	}
	if r.Binding.Kind == reviewlifecycle.Problem {
		if u.references == nil {
			if r.Track != contenttrack.DSA {
				return Review{}, domain.ErrPermissionDenied
			}
		} else if err := u.references.VerifyPassedReference(ctx, r.Binding); err != nil {
			return Review{}, operationError(ctx, err)
		}
	}
	return r, nil
}

func command(id string, actor Actor, r Review, purpose string, decision *reviewlifecycle.Decision) (reviewlifecycle.Command, error) {
	payload, err := json.Marshal(struct {
		Binding  reviewlifecycle.FrozenBinding
		Decision *reviewlifecycle.Decision
	}{r.Binding, decision})
	if err != nil {
		return reviewlifecycle.Command{}, reviewlifecycle.ErrInvalid
	}
	digest := sha256.Sum256(payload)
	c := reviewlifecycle.Command{ID: id, AuthorID: r.AuthorID, ActorID: actor.ID,
		ContentID: r.Binding.ContentID, RevisionID: r.Binding.RevisionID, Purpose: purpose,
		PayloadSHA256: hex.EncodeToString(digest[:])}
	return c, c.Validate()
}

func (u *Moderation) Claim(ctx context.Context, actor Actor, commandID, reviewID string) (reviewlifecycle.Outcome, error) {
	r, err := u.load(ctx, actor, reviewID)
	if err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	c, err := command(commandID, actor, r, "claim", nil)
	if err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	result, err := u.unit.Execute(ctx, c, func(workCtx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
		if err := tx.Claim(workCtx, r.Binding); err != nil {
			return reviewlifecycle.Outcome{}, err
		}
		return reviewlifecycle.Outcome{ID: r.Binding.ReviewID}, workCtx.Err()
	})
	return checkedOutcome(ctx, result, err, r.Binding.ReviewID)
}

func (u *Moderation) Decide(ctx context.Context, actor Actor, commandID, reviewID string, decision reviewlifecycle.Decision) (reviewlifecycle.Outcome, error) {
	if decision.Reason != nil {
		value := *decision.Reason
		decision.Reason = &value
	}
	if decision.Comment != nil {
		value := *decision.Comment
		decision.Comment = &value
	}
	if err := decision.Validate(); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	r, err := u.load(ctx, actor, reviewID)
	if err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	if u.publications == nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
	}
	c, err := command(commandID, actor, r, "decide", &decision)
	if err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	result, err := u.unit.Execute(ctx, c, func(workCtx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
		receipt, err := tx.Decide(workCtx, r.Binding, decision)
		if err != nil {
			return reviewlifecycle.Outcome{}, err
		}
		if receipt.ID != decision.ID || receipt.DecidedAt.IsZero() || receipt.DecidedAt.UTC().Year() < 1 || receipt.DecidedAt.UTC().Year() > 9999 {
			return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
		}
		if err := workCtx.Err(); err != nil {
			return reviewlifecycle.Outcome{}, err
		}
		// The existing publication adapter recovers original event/publication IDs
		// and enqueues in this SAME owning transaction. No private text is projected.
		if err := u.publications.Publish(workCtx, []outbound.ReviewPublication{{
			OccurrenceID: receipt.ID, ReviewID: r.Binding.ReviewID, ContentID: r.Binding.ContentID,
			Kind: string(r.Binding.Kind), Subject: r.Subject, UserID: r.AuthorID,
			Type: "astracode.problem.moderation-decided.v1", OccurredAt: receipt.DecidedAt,
			Origin: "request", DecisionID: receipt.ID, Decision: decision.Type, ReasonCategory: decision.Category,
		}}); err != nil {
			return reviewlifecycle.Outcome{}, err
		}
		return reviewlifecycle.Outcome{ID: receipt.ID}, workCtx.Err()
	})
	return checkedOutcome(ctx, result, err, decision.ID)
}

func checkedOutcome(ctx context.Context, result reviewlifecycle.Outcome, err error, want string) (reviewlifecycle.Outcome, error) {
	if err != nil {
		return reviewlifecycle.Outcome{}, operationError(ctx, err)
	}
	if result.Validate() != nil || result.ID != want {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrCommitUncertain
	}
	if ctx.Err() != nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrCommitUncertain
	}
	return result, nil
}

func operationError(ctx context.Context, err error) error {
	// Preserve uncertainty even when the request was canceled after COMMIT.
	if errors.Is(err, reviewlifecycle.ErrCommitUncertain) {
		return reviewlifecycle.ErrCommitUncertain
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	for _, known := range []error{reviewlifecycle.ErrInvalid, reviewlifecycle.ErrConflict, reviewlifecycle.ErrLimit,
		reviewlifecycle.ErrUnavailable, domain.ErrPermissionDenied, domain.ErrProblemNotFound, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, known) {
			return known
		}
	}
	return reviewlifecycle.ErrUnavailable
}
