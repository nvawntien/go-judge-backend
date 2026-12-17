package domain

import "errors"

var (
	ErrNotFound  = errors.New("learning content not found")
	ErrForbidden = errors.New("learning operation forbidden")
	ErrLocked    = errors.New("learning node prerequisites incomplete")
	ErrConflict  = errors.New("learning definition conflict")
)
