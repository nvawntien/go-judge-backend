// Package contestreservation contains metadata-only Problem reservation rules.
package contestreservation

import (
	"go-judge-system/pkg/contestwindow"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/domain"
)

var ErrConflict = response.NewAppError(response.CodeConflict, "Contest reservation conflict", nil)

type Kind string

const (
	Reserve    Kind = "reserve"
	Reschedule Kind = "reschedule"
)

// Command is the complete immutable operation binding. Problem order is retained
// to match Contest's pending schedule. ExpectedRevision is zero only for Reserve.
type Command struct {
	Kind             Kind
	OperationID      string
	ContestID        string
	ExpectedRevision int64
	ProblemIDs       []int64
	StartsAt         time.Time
	EndsAt           time.Time
}

// Evidence maps field-for-field to Contest's ReservationEvidence. It attests
// reservation metadata at commit, never present-day content/read eligibility.
type Evidence struct {
	OperationID         string
	ContestID           string
	Revision            int64
	StartsAt            time.Time
	EndsAt              time.Time
	ConfirmedProblemIDs []int64
}

func ValidUUID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed != uuid.Nil && parsed.String() == id
}

func (c Command) Validate() error {
	if !ValidUUID(c.OperationID) || !ValidUUID(c.ContestID) || c.ExpectedRevision < 0 || c.ExpectedRevision == math.MaxInt64 ||
		(c.Kind != Reserve && c.Kind != Reschedule) || (c.Kind == Reserve && c.ExpectedRevision != 0) || (c.Kind == Reschedule && c.ExpectedRevision == 0) ||
		c.StartsAt.IsZero() || c.StartsAt.UTC().Year() < 1 || c.EndsAt.UTC().Year() > 9999 || !contestwindow.Valid(c.EndsAt.Sub(c.StartsAt)) || len(c.ProblemIDs) != 4 {
		return domain.ErrInvalidInput
	}
	seen := make(map[int64]bool, 4)
	for _, id := range c.ProblemIDs {
		if id <= 0 || seen[id] {
			return domain.ErrInvalidInput
		}
		seen[id] = true
	}
	return nil
}

func (c Command) Canonical() Command {
	c.StartsAt = c.StartsAt.UTC()
	c.EndsAt = c.EndsAt.UTC()
	c.ProblemIDs = slices.Clone(c.ProblemIDs)
	return c
}

func (c Command) Equal(other Command) bool {
	return c.Kind == other.Kind && c.OperationID == other.OperationID && c.ContestID == other.ContestID && c.ExpectedRevision == other.ExpectedRevision &&
		c.StartsAt.Equal(other.StartsAt) && c.EndsAt.Equal(other.EndsAt) && slices.Equal(c.ProblemIDs, other.ProblemIDs)
}

func (c Command) Evidence() Evidence {
	return Evidence{OperationID: c.OperationID, ContestID: c.ContestID, Revision: c.ExpectedRevision + 1, StartsAt: c.StartsAt.UTC(), EndsAt: c.EndsAt.UTC(), ConfirmedProblemIDs: slices.Clone(c.ProblemIDs)}
}

func (e Evidence) Matches(c Command) bool {
	return e.OperationID == c.OperationID && e.ContestID == c.ContestID && e.Revision == c.ExpectedRevision+1 && e.StartsAt.Equal(c.StartsAt) && e.EndsAt.Equal(c.EndsAt) && slices.Equal(e.ConfirmedProblemIDs, c.ProblemIDs)
}

// CheckTransition follows Contest's accepted bounded schedule transition: retain
// the ordered selection, change start, and commit before either schedule starts.
func CheckTransition(c Command, revision int64, current *Evidence, now time.Time) error {
	if revision != c.ExpectedRevision || !now.Before(c.StartsAt) {
		return ErrConflict
	}
	if revision == 0 {
		if current != nil {
			return ErrConflict
		}
		return nil
	}
	if current == nil || current.ContestID != c.ContestID || current.Revision != revision || !now.Before(current.StartsAt) || current.StartsAt.Equal(c.StartsAt) || !slices.Equal(current.ConfirmedProblemIDs, c.ProblemIDs) {
		return ErrConflict
	}
	return nil
}
