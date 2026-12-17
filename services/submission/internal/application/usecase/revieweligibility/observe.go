// Package revieweligibility exposes owning solve observations for review admission.
// Account eligibility, entitlement and accepted freshness remain separate authority.
package revieweligibility

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

const Purpose = "review-admission-v1"

var (
	ErrInvalid     = errors.New("invalid review solve observation")
	ErrUnavailable = errors.New("review solve observation unavailable")
)

type Request struct {
	RequestID, AuthorID, ReviewID, RevisionID string
	Purpose                                   string
}

func (r Request) Validate() error {
	for _, id := range []string{r.RequestID, r.AuthorID, r.ReviewID, r.RevisionID} {
		parsed, err := uuid.Parse(id)
		if err != nil || parsed == uuid.Nil || parsed.String() != id {
			return ErrInvalid
		}
	}
	if r.Purpose != Purpose {
		return ErrInvalid
	}
	return nil
}

// Observation is a current owning read, not a durable admission command result.
// No account status or validity window is inferred from the solve count.
type Observation struct {
	Request          Request
	DistinctAccepted int64
	ObservedAt       time.Time
}

type Reader interface {
	Observe(context.Context, Request) (Observation, error)
}

type Service struct{ reader Reader }

func New(reader Reader) *Service { return &Service{reader: reader} }

// Execute is private application source. A transport must authenticate the
// Problem workload and exact method before calling it; request IDs grant no access.
func (s *Service) Execute(ctx context.Context, request Request) (Observation, error) {
	if err := ctx.Err(); err != nil {
		return Observation{}, err
	}
	if err := request.Validate(); err != nil {
		return Observation{}, err
	}
	if s == nil || s.reader == nil {
		return Observation{}, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	observed, err := s.reader.Observe(ctx, request)
	if err := ctx.Err(); err != nil {
		return Observation{}, err
	}
	if err != nil || observed.Request != request || observed.DistinctAccepted < 0 || observed.ObservedAt.IsZero() || observed.ObservedAt.Year() < 1 || observed.ObservedAt.Year() > 9999 {
		return Observation{}, ErrUnavailable
	}
	observed.ObservedAt = observed.ObservedAt.UTC()
	return observed, nil
}
