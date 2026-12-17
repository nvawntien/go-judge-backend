// Package reviewdigest defines the immutable evidence used by the private
// review-counts query. It does not establish moderation lifecycle coverage.
package reviewdigest

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	CountsPurpose             = "review-digest-counts-r2"
	MaxCount            int64 = 9007199254740991
	minTimestampSeconds int64 = -62135596800
	maxTimestampSeconds int64 = 253402300799
)

var (
	ErrInvalidArgument    = errors.New("invalid review digest argument")
	ErrFailedPrecondition = errors.New("review digest precondition failed")
	ErrOutOfRange         = errors.New("review digest count out of range")
	ErrUnavailable        = errors.New("review digest unavailable")
)

// Instant preserves the complete native timestamp, independently of the
// precision supported by a database timestamp column.
type Instant struct {
	Seconds int64
	Nanos   int32
}

func NewInstant(t time.Time) Instant {
	return Instant{Seconds: t.Unix(), Nanos: int32(t.Nanosecond())}
}

func (i Instant) Time() time.Time { return time.Unix(i.Seconds, int64(i.Nanos)).UTC() }

func (i Instant) Validate() error {
	if i.Seconds < minTimestampSeconds || i.Seconds > maxTimestampSeconds || i.Nanos < 0 || i.Nanos >= 1000000000 {
		return ErrInvalidArgument
	}
	return nil
}

func (i Instant) Compare(other Instant) int {
	if i.Seconds < other.Seconds || (i.Seconds == other.Seconds && i.Nanos < other.Nanos) {
		return -1
	}
	if i.Seconds > other.Seconds || (i.Seconds == other.Seconds && i.Nanos > other.Nanos) {
		return 1
	}
	return 0
}

type Clock interface{ Now() time.Time }

type Binding struct {
	RequestID string
	Caller    string
	Purpose   string
	Due       Instant
}

func ValidateUUID(value string) error {
	parsed, err := uuid.Parse(value)
	if err != nil || parsed == uuid.Nil || parsed.String() != value {
		return ErrInvalidArgument
	}
	return nil
}

func (b Binding) Validate() error {
	if ValidateUUID(b.RequestID) != nil || b.Due.Validate() != nil ||
		b.Purpose != CountsPurpose || strings.TrimSpace(b.Caller) == "" ||
		b.Caller != strings.TrimSpace(b.Caller) || len(b.Caller) > 512 {
		return ErrInvalidArgument
	}
	return nil
}

// Window accepts only the current recovery day's exact 09:00 due time and
// returns its exclusive 09:15 cutoff. A valid timestamp outside this policy is
// a failed precondition, rather than a malformed native timestamp.
func Window(now time.Time, due Instant) (Instant, error) {
	if due.Validate() != nil {
		return Instant{}, ErrInvalidArgument
	}
	if NewInstant(now).Validate() != nil {
		return Instant{}, ErrUnavailable
	}
	location, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		return Instant{}, ErrUnavailable
	}
	localNow := now.In(location)
	start := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 9, 0, 0, 0, location)
	expiry := start.Add(15 * time.Minute)
	if due != NewInstant(start) || now.Before(start) || !now.Before(expiry) {
		return Instant{}, ErrFailedPrecondition
	}
	return NewInstant(expiry), nil
}

type Snapshot struct {
	ID           string
	ObservedAt   Instant
	ExpiresAt    Instant
	ProblemCount int64
	QuizCount    int64
}

// Validate rejects corrupt or incomplete storage evidence. It does not assign
// an observation timestamp or authorize a missing lifecycle/queue source.
func (s Snapshot) Validate(binding Binding) error {
	if binding.Validate() != nil || ValidateUUID(s.ID) != nil ||
		s.ObservedAt.Validate() != nil || s.ExpiresAt.Validate() != nil {
		return ErrUnavailable
	}
	if s.ProblemCount < 0 || s.ProblemCount > MaxCount || s.QuizCount < 0 || s.QuizCount > MaxCount {
		return ErrOutOfRange
	}
	expectedExpiry := NewInstant(binding.Due.Time().Add(15 * time.Minute))
	if s.ExpiresAt != expectedExpiry || binding.Due.Compare(s.ObservedAt) > 0 || s.ObservedAt.Compare(s.ExpiresAt) >= 0 {
		return ErrUnavailable
	}
	return nil
}
