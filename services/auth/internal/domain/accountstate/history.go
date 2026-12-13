package accountstate

import (
	"bytes"
	"encoding/json"
	"errors"
	"sort"
	"time"
)

var (
	ErrInvalidBinding  = errors.New("invalid frozen account request")
	ErrBindingConflict = errors.New("frozen account request binding conflicts")
)

// RatingAccountRequest is the account component of the existing complete
// RatingEligibilitySource binding. It must never be built from browser claims.
type RatingAccountRequest struct {
	ContestID     string    `json:"contest_id"`
	RatingInputID string    `json:"rating_input_id"`
	SnapshotID    string    `json:"snapshot_id"`
	Cutoff        time.Time `json:"cutoff"`
	Participants  []string  `json:"participants"`
}

func (r RatingAccountRequest) Canonical() (RatingAccountRequest, error) {
	for _, id := range []string{r.ContestID, r.RatingInputID, r.SnapshotID} {
		if _, err := CanonicalID(id); err != nil {
			return RatingAccountRequest{}, ErrInvalidBinding
		}
	}
	if r.Cutoff.IsZero() || r.Cutoff.Year() < 1 || r.Cutoff.Year() > 9999 {
		return RatingAccountRequest{}, ErrInvalidBinding
	}
	r.Cutoff = r.Cutoff.UTC().Round(0)
	r.Participants = append([]string{}, r.Participants...)
	sort.Strings(r.Participants)
	for i, id := range r.Participants {
		if _, err := CanonicalID(id); err != nil || (i > 0 && id == r.Participants[i-1]) {
			return RatingAccountRequest{}, ErrInvalidBinding
		}
	}
	return r, nil
}

func SameRatingAccountRequest(a, b RatingAccountRequest) bool {
	a, ea := a.Canonical()
	b, eb := b.Canonical()
	if ea != nil || eb != nil {
		return false
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

type Fact struct {
	UserID      string
	Revision    int64
	EffectiveAt time.Time
	Present     bool
	Active      bool
	Suspended   bool
}

type AccountProof struct {
	UserID      string     `json:"user_id"`
	Known       bool       `json:"known"`
	Present     bool       `json:"present"`
	Active      bool       `json:"active"`
	Suspended   bool       `json:"suspended"`
	Revision    int64      `json:"revision,string"`
	EffectiveAt *time.Time `json:"effective_at,omitempty"`
}

// AccountEvidence is PRIVATE and ACCOUNT-ONLY. It deliberately has no full
// RatingEligibility.Complete, Disqualified, Flagged or FlagsAvailable assertion.
type AccountEvidence struct {
	ID                string               `json:"id"`
	Request           RatingAccountRequest `json:"request"`
	CoverageStartedAt time.Time            `json:"coverage_started_at"`
	AccountsComplete  bool                 `json:"accounts_complete"`
	Accounts          []AccountProof       `json:"accounts"`
}

func ResolveAccountEvidence(id string, request RatingAccountRequest, coverage time.Time, facts []Fact) (AccountEvidence, error) {
	r, err := request.Canonical()
	if err != nil {
		return AccountEvidence{}, err
	}
	if _, err := CanonicalID(id); err != nil || coverage.IsZero() {
		return AccountEvidence{}, ErrUnavailable
	}
	e := AccountEvidence{ID: id, Request: r, CoverageStartedAt: coverage.UTC(), AccountsComplete: !r.Cutoff.Before(coverage), Accounts: make([]AccountProof, len(r.Participants))}
	selected := make(map[string]Fact, len(facts))
	requested := make(map[string]bool, len(r.Participants))
	for _, userID := range r.Participants {
		requested[userID] = true
	}
	for _, f := range facts {
		if !requested[f.UserID] || f.Revision < 1 || f.EffectiveAt.IsZero() || f.EffectiveAt.Before(coverage) || (!f.Present && f.Active) {
			return AccountEvidence{}, ErrUnavailable
		}
		if f.EffectiveAt.After(r.Cutoff) {
			continue
		}
		old, exists := selected[f.UserID]
		if exists && f.Revision == old.Revision && f != old {
			return AccountEvidence{}, ErrUnavailable
		}
		if !exists || f.EffectiveAt.After(old.EffectiveAt) || (f.EffectiveAt.Equal(old.EffectiveAt) && f.Revision > old.Revision) {
			selected[f.UserID] = f
		}
	}
	for i, userID := range r.Participants {
		p := AccountProof{UserID: userID, Known: e.AccountsComplete}
		if f, ok := selected[userID]; ok && e.AccountsComplete {
			at := f.EffectiveAt.UTC()
			p.Present, p.Active, p.Suspended, p.Revision, p.EffectiveAt = f.Present, f.Active, f.Suspended, f.Revision, &at
		}
		e.Accounts[i] = p
	}
	return e, nil
}

func (e AccountEvidence) ValidFor(request RatingAccountRequest) bool {
	r, err := request.Canonical()
	if err != nil || !SameRatingAccountRequest(e.Request, r) || e.CoverageStartedAt.IsZero() || e.AccountsComplete != !r.Cutoff.Before(e.CoverageStartedAt) || len(e.Accounts) != len(r.Participants) {
		return false
	}
	if _, err := CanonicalID(e.ID); err != nil {
		return false
	}
	for i, p := range e.Accounts {
		if p.UserID != r.Participants[i] || p.Known != e.AccountsComplete || p.Revision < 0 || (!p.Present && p.Active) {
			return false
		}
		if !p.Known && (p.Present || p.Active || p.Suspended || p.Revision != 0 || p.EffectiveAt != nil) {
			return false
		}
		if p.Revision == 0 {
			if p.Present || p.Active || p.Suspended || p.EffectiveAt != nil {
				return false
			}
		} else if p.EffectiveAt == nil || p.EffectiveAt.Before(e.CoverageStartedAt) || p.EffectiveAt.After(r.Cutoff) {
			return false
		}
	}
	return true
}
