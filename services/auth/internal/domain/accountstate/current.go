package accountstate

import (
	"errors"

	"github.com/google/uuid"
)

var (
	ErrInvalidIdentity = errors.New("invalid account identity")
	ErrUnavailable     = errors.New("account state unavailable")
)

type Current struct {
	Known     bool
	Active    bool
	Suspended bool
}

func CanonicalID(value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil || id.String() != value {
		return uuid.Nil, ErrInvalidIdentity
	}
	return id, nil
}

func (s Current) Visible() bool { return s.Known && s.Active && !s.Suspended }
