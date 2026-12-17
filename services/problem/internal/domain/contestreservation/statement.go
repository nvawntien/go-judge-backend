package contestreservation

import (
	"time"

	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/domain"
)

const StatementPolicy = "registered-from-start"

var ErrStatementUnavailable = response.NewAppError(response.CodeServiceUnavailable, "Contest statement authority unavailable", nil)

type StatementRequest struct {
	UserID    string
	ContestID string
	ProblemID int64
}

func (r StatementRequest) Validate() error {
	if !ValidUUID(r.UserID) || !ValidUUID(r.ContestID) || r.ProblemID <= 0 {
		return domain.ErrInvalidInput
	}
	return nil
}

// StatementAccess is obtained afresh from the authenticated Contest authority.
// It is not a browser-supplied credential. The approved policy has no automatic
// statement expiry; EndsAt remains the exclusive NEW-submission boundary.
type StatementAccess struct {
	StatementRequest
	ScheduleRevision int64
	RegistrationID   string
	Policy           string
	StartsAt         time.Time
	EndsAt           time.Time
	EvaluatedAt      time.Time
	AccessExpiresAt  *time.Time
}

func (a StatementAccess) Validate(want StatementRequest) error {
	if want.Validate() != nil || a.StatementRequest != want || !ValidUUID(a.RegistrationID) || a.ScheduleRevision <= 0 || a.Policy != StatementPolicy || a.AccessExpiresAt != nil {
		return domain.ErrPermissionDenied
	}
	for _, instant := range []time.Time{a.StartsAt, a.EndsAt, a.EvaluatedAt} {
		if instant.IsZero() || instant.UTC().Year() < 1 || instant.UTC().Year() > 9999 {
			return domain.ErrPermissionDenied
		}
	}
	if !a.EndsAt.After(a.StartsAt) || a.EvaluatedAt.Before(a.StartsAt) {
		return domain.ErrPermissionDenied
	}
	return nil
}
