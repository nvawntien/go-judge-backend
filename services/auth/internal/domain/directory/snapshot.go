// Package directory contains Auth-owned, UUID-only moderator snapshot values.
package directory

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalid     = errors.New("invalid directory request")
	ErrBinding     = errors.New("directory snapshot unavailable or binding differs")
	ErrCapacity    = errors.New("directory capacity exhausted")
	ErrUnavailable = errors.New("directory unavailable")
)

const MaxPages = 100
const MaxRecipients = MaxPages * 100

// PopulationLimit preserves the contract's100-page bound at every page size.
// Zero is the wire default100, never permission to truncate a population.
func PopulationLimit(size int) int {
	if size == 0 {
		size = 100
	}
	if size < 1 || size > 100 {
		return 0
	}
	return MaxPages * size
}

type Request struct {
	RequestID  string
	DueAt      time.Time
	SnapshotID *string
	PageToken  string
	PageSize   uint32
}

type Binding struct {
	Caller       string
	RequestID    uuid.UUID
	DueAt        time.Time
	PageSize     int
	SigningKeyID string // Stable signing-authority SHA256 identity; never the secret.
}

type Snapshot struct {
	ID                    uuid.UUID
	Binding               Binding
	ObservedAt, ExpiresAt time.Time
	Members               []uuid.UUID
}

type Page struct {
	SnapshotID            uuid.UUID
	ObservedAt, ExpiresAt time.Time
	UserIDs               []string
	NextPageToken         string
}
