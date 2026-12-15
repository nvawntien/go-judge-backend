// Package moderation shares review policy between independent content owners.
package moderation

import (
	"errors"
	"github.com/google/uuid"
	"strings"
	"unicode/utf8"
)

// Decision keeps owning private text separate from publication intent. A
// persistence adapter must not copy Reason/Comment into a Notification fact.
type Decision struct {
	ID, Type, Category string
	Reason, Comment    *string
}

func (d Decision) Validate() error {
	if !canonicalUUID(d.ID) {
		return ErrInvalid
	}
	for _, s := range []*string{d.Reason, d.Comment} {
		if s != nil && (!utf8.ValidString(*s) || strings.ContainsRune(*s, 0)) {
			return ErrInvalid
		}
	}
	switch d.Type {
	case "approved":
		if d.Category != "" {
			return ErrInvalid
		}
	case "changes_requested":
		if d.Category != "" || d.Comment == nil || strings.TrimSpace(*d.Comment) == "" {
			return ErrInvalid
		}
	case "rejected":
		if d.Reason == nil || strings.TrimSpace(*d.Reason) == "" {
			return ErrInvalid
		}
		switch d.Category {
		case "broken", "quality", "duplicate", "policy", "other":
		default:
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

var ErrInvalid = errors.New("invalid review lifecycle value")
var ErrConflict = errors.New("review lifecycle conflict")

func canonicalUUID(value string) bool {
	parsed, err := uuid.Parse(value)
	return err == nil && parsed != uuid.Nil && parsed.String() == value
}
