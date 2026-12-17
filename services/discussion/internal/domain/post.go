// Package domain defines publication, entitlement and interaction rules for Discussion.
package domain

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/moderation"
	"go-judge-system/pkg/rbac"
)

var (
	ErrInvalid     = moderation.ErrInvalid
	ErrConflict    = moderation.ErrConflict
	ErrDenied      = errors.New("discussion access denied")
	ErrMissing     = errors.New("discussion item unavailable")
	ErrUnavailable = errors.New("discussion unavailable")
	tagPattern     = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")
)

func ValidID(id string) bool {
	u, err := uuid.Parse(id)
	return err == nil && u != uuid.Nil && u.String() == id
}
func validText(value string, limit int) bool {
	return strings.TrimSpace(value) != "" && len(value) <= limit && utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

type Actor struct {
	ID           string
	Role         rbac.Role
	PremiumUntil time.Time
}

func (a Actor) SignedIn() bool { return ValidID(a.ID) && a.Role.AtLeast(rbac.RoleUser) }
func (a Actor) Staff() bool    { return a.SignedIn() && a.Role.AtLeast(rbac.RoleModerator) }

// Personal publishing does not inherit staff inspection rights.
func (a Actor) Entitled(now time.Time) bool {
	return a.SignedIn() && contenttrack.TrackAccess(contenttrack.BeyondLeetcode, rbac.RoleUser, a.PremiumUntil, now) == contenttrack.Full
}

type Draft struct {
	Title  string   `json:"title"`
	Teaser string   `json:"teaser"`
	Body   string   `json:"body"`
	Tags   []string `json:"tags"`
}

func ValidTag(tag string) bool { return len(tag) <= 48 && tagPattern.MatchString(tag) }
func (d Draft) Classify() (bool, error) {
	if !validText(d.Title, 160) || !validText(d.Teaser, 320) || !validText(d.Body, 65536) || len(d.Tags) < 1 || len(d.Tags) > 5 {
		return false, ErrInvalid
	}
	seen := map[string]bool{}
	premium := false
	for _, tag := range d.Tags {
		if !ValidTag(tag) || seen[tag] || tag == "company" {
			return false, ErrInvalid
		}
		seen[tag] = true
		if tag == "premium" || tag == "interview" || strings.HasPrefix(tag, "interview-") || strings.HasPrefix(tag, "company-") {
			premium = true
		}
	}
	return premium, nil
}
func (d Draft) Admit(a Actor, now time.Time) (bool, error) {
	if !a.SignedIn() {
		return false, ErrDenied
	}
	paid, err := d.Classify()
	if err != nil {
		return false, err
	}
	if paid && !a.Entitled(now) {
		return false, ErrDenied
	}
	return paid, nil
}

type Post struct {
	ID, Author, Reviewer string
	State                moderation.State
	Decision             string
	Hidden, Premium      bool
}

func (p Post) Published() bool {
	return p.State == moderation.Decided && p.Decision == "approved" && !p.Hidden
}
func (p Post) Full(a Actor, now time.Time) bool {
	return p.Published() && (!p.Premium || a.Entitled(now))
}
func (p Post) Interact(a Actor, now time.Time) error {
	if !a.SignedIn() {
		return ErrDenied
	}
	if !p.Full(a, now) {
		return ErrMissing
	}
	return nil
}
func (p Post) Claim(a Actor) error {
	if !a.Staff() || a.ID == p.Author {
		return ErrDenied
	}
	if p.State != moderation.Pending || p.Reviewer != "" {
		return ErrConflict
	}
	return moderation.Transition(p.State, moderation.Claimed)
}
func (p Post) Decide(a Actor, d moderation.Decision) error {
	if !a.Staff() || a.ID == p.Author || p.Reviewer != a.ID {
		return ErrDenied
	}
	if err := moderation.Transition(p.State, moderation.Decided); err != nil {
		return err
	}
	if d.Validate() != nil {
		return ErrInvalid
	}
	switch d.Type {
	case "approved":
		if d.Comment != nil || d.Reason != nil {
			return ErrInvalid
		}
	case "changes_requested":
		if d.Reason != nil || !validText(*d.Comment, 4096) {
			return ErrInvalid
		}
	case "rejected":
		if d.Comment != nil || !validText(*d.Reason, 4096) {
			return ErrInvalid
		}
	}
	return nil
}
func (p Post) Hide(a Actor) error {
	if !a.Staff() || a.ID == p.Author {
		return ErrDenied
	}
	if !p.Published() {
		return ErrConflict
	}
	return nil
}
func (p Post) Revise(a Actor) error {
	if !a.SignedIn() || a.ID != p.Author {
		return ErrDenied
	}
	if p.State != moderation.Decided || p.Decision != "changes_requested" || p.Hidden {
		return ErrConflict
	}
	return nil
}

type Comment struct {
	ID, PostID, ParentID, Author string
	Removed, Reported            bool
}

func (p Post) Comment(a Actor, now time.Time, body string, parent *Comment) error {
	if err := p.Interact(a, now); err != nil {
		return err
	}
	if !validText(body, 4096) {
		return ErrInvalid
	}
	if parent != nil && (parent.PostID != p.ID || parent.ParentID != "" || parent.Removed) {
		return ErrConflict
	}
	return nil
}
func (c Comment) Remove(a Actor) error {
	if !a.Staff() {
		return ErrDenied
	}
	if !c.Reported || c.Removed {
		return ErrConflict
	}
	return nil
}
