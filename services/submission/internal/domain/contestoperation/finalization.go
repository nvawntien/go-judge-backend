package contestoperation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"time"

	"go-judge-system/services/submission/internal/domain/entity"
)

type FinalizationRequest struct {
	RequestID  string      `json:"request_id"`
	ContestID  string      `json:"contest_id"`
	Admissions []Admission `json:"admissions"`
}

// NewFinalizationRequest owns a canonical copy; callers cannot alter its slice
// through their original manifest. Completeness is attested by trusted Contest.
func NewFinalizationRequest(id, contest string, admissions []Admission) (FinalizationRequest, error) {
	if !CanonicalUUID(id) || !CanonicalUUID(contest) {
		return FinalizationRequest{}, ErrInvalid
	}
	r := FinalizationRequest{RequestID: id, ContestID: contest, Admissions: make([]Admission, len(admissions))}
	seenOperation, seenSubmission := map[string]bool{}, map[int64]bool{}
	for i, a := range admissions {
		if a.Validate(a.Binding) != nil || a.ContestID != contest || seenOperation[a.OperationID] || seenSubmission[a.SubmissionID] {
			return FinalizationRequest{}, ErrInvalid
		}
		seenOperation[a.OperationID], seenSubmission[a.SubmissionID] = true, true
		a.AdmittedAt = a.AdmittedAt.UTC().Round(0)
		if !finalizationTime(a.AdmittedAt) {
			return FinalizationRequest{}, ErrInvalid
		}
		r.Admissions[i] = a
	}
	sort.Slice(r.Admissions, func(i, j int) bool { return r.Admissions[i].OperationID < r.Admissions[j].OperationID })
	return r, nil
}

func (r FinalizationRequest) Digest() (string, error) {
	canonical, err := NewFinalizationRequest(r.RequestID, r.ContestID, r.Admissions)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(struct {
		Version    int
		ContestID  string
		Admissions []Admission
	}{1, canonical.ContestID, canonical.Admissions})
	if err != nil {
		return "", ErrInvalid
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

type FinalizedOperation struct {
	Snapshot
	FenceID string `json:"fence_id,omitempty"`
}

type FinalizationSnapshot struct {
	RequestID  string               `json:"request_id"`
	ContestID  string               `json:"contest_id"`
	SnapshotID string               `json:"snapshot_id,omitempty"`
	Cutoff     time.Time            `json:"cutoff"`
	Complete   bool                 `json:"complete"`
	Operations []FinalizedOperation `json:"operations"`
}

func finalizationTime(t time.Time) bool {
	return !t.IsZero() && t.Year() >= 1 && t.Year() <= 9999 && t.Location() == time.UTC
}

func (s FinalizationSnapshot) Validate(r FinalizationRequest) error {
	r, err := NewFinalizationRequest(r.RequestID, r.ContestID, r.Admissions)
	if err != nil || s.RequestID != r.RequestID || s.ContestID != r.ContestID {
		return ErrUnavailable
	}
	if !s.Complete {
		if s.SnapshotID != "" || !s.Cutoff.IsZero() || len(s.Operations) != 0 {
			return ErrUnavailable
		}
		return nil
	}
	if !CanonicalUUID(s.SnapshotID) || !finalizationTime(s.Cutoff) || len(s.Operations) != len(r.Admissions) {
		return ErrUnavailable
	}
	for i, row := range s.Operations {
		a := r.Admissions[i]
		if row.Snapshot.Validate(a.Binding) != nil {
			return ErrUnavailable
		}
		switch row.State {
		case Aborted:
			if row.FenceID != a.OperationID {
				return ErrUnavailable
			}
		case Committed:
			if row.FenceID != "" || row.Admission == nil || !row.Admission.Equal(a) || !entity.IsTerminalStatus(row.Status) || row.CompletedAt == nil || !finalizationTime(*row.CompletedAt) || !finalizationTime(row.ReceivedAt) {
				return ErrUnavailable
			}
		default:
			return ErrUnavailable
		}
	}
	return nil
}
