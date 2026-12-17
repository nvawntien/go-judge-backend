package domain

import "errors"

var (
	ErrUnauthenticated = errors.New("notification unauthenticated")
	ErrForbidden       = errors.New("notification forbidden")
	ErrUnavailable     = errors.New("notification dependency unavailable")
	ErrNotFound        = errors.New("notification not found")
	ErrConflict        = errors.New("notification conflicting immutable evidence")
	ErrStaleFence      = errors.New("notification stale fence")
	ErrDeadline        = errors.New("notification exclusive deadline reached")
	ErrUnapproved      = errors.New("notification unapproved capability")
)
