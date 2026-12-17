// Package moderationdetail defines minimized owning historical decision values.
package moderationdetail

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
)

var (
	ErrInvalid      = errors.New("invalid moderation detail request")
	ErrUnauthorized = errors.New("moderation detail authentication required")
	ErrForbidden    = errors.New("moderation detail forbidden")
	ErrNotFound     = errors.New("moderation decision not found")
	ErrUnavailable  = errors.New("moderation detail unavailable")
)

type Actor struct {
	UserID       string
	Role         rbac.Role
	PremiumUntil time.Time
}

func (a Actor) Validate() error {
	if !ValidID(a.UserID) || a.Role.Level() == 0 {
		return ErrUnauthorized
	}
	return nil
}
func ValidID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && id.String() == value
}

// Record contains private owning history plus current canonical access facts.
// No caller may serialize this storage record directly as the API response.
type Record struct {
	ReviewID, DecisionID, ContentID, RevisionID string
	Kind, Subject, Decision, Category           string
	Reason, Comment                             *string
	DecidedAt                                   time.Time
	AuthorID, Track                             string
	Hidden, Deleted                             bool
}

func (r Record) Validate() error {
	if !ValidID(r.ReviewID) || !ValidID(r.DecisionID) || !ValidID(r.ContentID) || !ValidID(r.RevisionID) || !ValidID(r.AuthorID) || r.DecidedAt.IsZero() || r.DecidedAt.Year() < 1 || r.DecidedAt.Year() > 9999 {
		return ErrUnavailable
	}
	if _, ok := contenttrack.Parse(r.Track); !ok {
		return ErrUnavailable
	}
	switch r.Kind {
	case "problem":
		id, err := strconv.ParseInt(r.Subject, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != r.Subject {
			return ErrUnavailable
		}
	case "quiz":
		if !ValidID(r.Subject) {
			return ErrUnavailable
		}
	default:
		return ErrUnavailable
	}
	for _, text := range []*string{r.Reason, r.Comment} {
		if text != nil && (!utf8.ValidString(*text) || strings.ContainsRune(*text, 0)) {
			return ErrUnavailable
		}
	}
	switch r.Decision {
	case "approved":
	case "changes_requested":
		if r.Comment == nil || strings.TrimSpace(*r.Comment) == "" {
			return ErrUnavailable
		}
	case "rejected":
		if r.Reason == nil || strings.TrimSpace(*r.Reason) == "" {
			return ErrUnavailable
		}
		switch r.Category {
		case "broken", "quality", "duplicate", "policy", "other":
		default:
			return ErrUnavailable
		}
	default:
		return ErrUnavailable
	}
	if r.Category != "" {
		switch r.Category {
		case "broken", "quality", "duplicate", "policy", "other":
		default:
			return ErrUnavailable
		}
	}
	return nil
}

// Access is supplied by accepted current permission/visibility/TrackAccess
// authority. Role claims or navigation IDs do not establish these decisions.
type Access struct{ StaffAuthorized, Visible, TrackAllowed bool }

// Subject carries only current access facts to permission adapters, excluding
// historical free text and answer/source/testcase material.
type Subject struct {
	ContentID, Kind, Subject, AuthorID, Track string
	Hidden                                    bool
}

func (r Record) AccessSubject() Subject {
	return Subject{ContentID: r.ContentID, Kind: r.Kind, Subject: r.Subject, AuthorID: r.AuthorID, Track: r.Track, Hidden: r.Hidden}
}
