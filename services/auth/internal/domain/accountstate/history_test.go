package accountstate

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func historyRequest() RatingAccountRequest {
	return RatingAccountRequest{ContestID: uuid.NewString(), RatingInputID: uuid.NewString(), SnapshotID: uuid.NewString(), Cutoff: time.Date(2026, 12, 12, 11, 0, 0, 0, time.UTC), Participants: []string{uuid.NewString()}}
}

func TestAccountEvidenceHistoricalCutoff(t *testing.T) {
	request := historyRequest()
	boundary := request.Cutoff.Add(-time.Hour)
	baseline := Fact{UserID: request.Participants[0], Revision: 1, EffectiveAt: boundary, Present: true, Active: true}
	for _, name := range []string{"suspended_after", "suspended_before", "activated_after", "exact_cutoff_revision", "deleted", "before_coverage", "known_absent"} {
		t.Run(name, func(t *testing.T) {
			r := request
			facts := []Fact{baseline}
			wantActive, wantSuspended, wantKnown, wantPresent, wantRevision := true, false, true, true, int64(1)
			next := baseline
			next.Revision = 2
			switch name {
			case "suspended_after":
				next.EffectiveAt, next.Suspended = r.Cutoff.Add(time.Second), true
				facts = append(facts, next)
			case "suspended_before":
				next.EffectiveAt, next.Suspended = r.Cutoff.Add(-time.Second), true
				facts = append(facts, next)
				wantSuspended, wantRevision = true, 2
			case "activated_after":
				facts[0].Active = false
				next.EffectiveAt = r.Cutoff.Add(time.Second)
				facts = append(facts, next)
				wantActive = false
			case "exact_cutoff_revision":
				next.EffectiveAt, next.Suspended = r.Cutoff, true
				facts = append(facts, next)
				next.Revision, next.Suspended = 3, false
				// Deliberately out of order; timestamp ties use higher revision.
				facts = append([]Fact{next}, facts...)
				wantRevision = 3
			case "deleted":
				next.EffectiveAt, next.Present, next.Active = r.Cutoff, false, false
				facts = append(facts, next)
				wantActive, wantPresent, wantRevision = false, false, 2
			case "before_coverage":
				r.Cutoff = boundary.Add(-time.Nanosecond)
				wantActive, wantKnown, wantPresent, wantRevision = false, false, false, 0
			case "known_absent":
				facts = nil
				wantActive, wantPresent, wantRevision = false, false, 0
			}
			e, err := ResolveAccountEvidence(uuid.NewString(), r, boundary, facts)
			if err != nil || !e.ValidFor(r) || e.AccountsComplete != wantKnown {
				t.Fatalf("invalid evidence: %v", err)
			}
			p := e.Accounts[0]
			if p.Known != wantKnown || p.Active != wantActive || p.Suspended != wantSuspended || p.Present != wantPresent || p.Revision != wantRevision {
				t.Fatalf("wrong cutoff state: %+v", p)
			}
		})
	}
}

func TestRatingAccountBindingAndPrivacy(t *testing.T) {
	r := historyRequest()
	r.Participants = append(r.Participants, uuid.NewString())
	copyOrder := append([]string{}, r.Participants...)
	canonical, err := r.Canonical()
	if err != nil || r.Participants[0] != copyOrder[0] || r.Participants[1] != copyOrder[1] {
		t.Fatal("canonicalization mutated caller set")
	}
	reordered := r
	reordered.Participants = []string{r.Participants[1], r.Participants[0]}
	if !SameRatingAccountRequest(canonical, reordered) {
		t.Fatal("same participant set failed replay")
	}
	for _, change := range []string{"contest", "input", "snapshot", "cutoff", "participants"} {
		changed := canonical
		switch change {
		case "contest":
			changed.ContestID = uuid.NewString()
		case "input":
			changed.RatingInputID = uuid.NewString()
		case "snapshot":
			changed.SnapshotID = uuid.NewString()
		case "cutoff":
			changed.Cutoff = changed.Cutoff.Add(time.Nanosecond)
		case "participants":
			changed.Participants = []string{uuid.NewString()}
		}
		if SameRatingAccountRequest(canonical, changed) {
			t.Fatalf("changed binding accepted: %s", change)
		}
	}
	duplicate := r
	duplicate.Participants = []string{r.Participants[0], r.Participants[0]}
	if _, err := duplicate.Canonical(); err != ErrInvalidBinding {
		t.Fatal("duplicate participants accepted")
	}
	e, err := ResolveAccountEvidence(uuid.NewString(), canonical, r.Cutoff.Add(-time.Hour), nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"email", "password", "role", "flags_available", "disqualified", "flagged", `"complete":`} {
		if strings.Contains(string(data), forbidden) {
			t.Fatalf("non-account/private capability leaked: %s", forbidden)
		}
	}
	// An unavailable flag capability cannot be manufactured from this proof;
	// its availability/evidence is deliberately absent,not a false assertion.
	e.Accounts[0].Active = true
	if e.ValidFor(r) {
		t.Fatal("known-absent proof became active without a fact")
	}
}
