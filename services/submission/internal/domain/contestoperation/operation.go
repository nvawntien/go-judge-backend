// Package contestoperation owns durable contest submission identity and fencing.
package contestoperation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/submission/internal/domain/entity"
)

var (
	ErrInvalid      = errors.New("invalid contest operation")
	ErrConflict     = errors.New("contest operation binding conflict")
	ErrAborted      = errors.New("contest operation aborted")
	ErrUnavailable  = errors.New("contest operation unavailable; resolve original operation")
	ErrUnauthorized = errors.New("contest operation unauthorized")
)

const MaxBatch = 100

type State string

const (
	Prepared  State = "PREPARED"
	Committed State = "COMMITTED"
	Aborted   State = "ABORTED"
	Unknown   State = "UNKNOWN"
	InFlight  State = "IN_FLIGHT"
)

func CanonicalUUID(s string) bool {
	u, err := uuid.Parse(s)
	return err == nil && u != uuid.Nil && u.String() == s
}

type Request struct {
	OperationID string
	ContestID   string
	UserID      string
	ProblemID   int64
	Language    entity.Language
	SourceCode  string
}

func (r Request) Validate() error {
	if !CanonicalUUID(r.OperationID) || !CanonicalUUID(r.ContestID) || !CanonicalUUID(r.UserID) || r.ProblemID <= 0 || !r.Language.IsExecutable() || strings.TrimSpace(r.SourceCode) == "" || len(r.SourceCode) > entity.MaxSourceCodeBytes {
		return ErrInvalid
	}
	return nil
}

// Hash is versioned, unambiguous JSON of the exact request bytes. Source and
// language are never trimmed, normalized or omitted from retry identity.
func (r Request) Hash() (string, error) {
	if err := r.Validate(); err != nil {
		return "", err
	}
	b, err := json.Marshal(struct {
		Version int
		Request Request
	}{1, r})
	if err != nil {
		return "", ErrInvalid
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

type Binding struct {
	OperationID  string `json:"operation_id"`
	ContestID    string `json:"contest_id"`
	UserID       string `json:"user_id"`
	ProblemID    int64  `json:"problem_id"`
	SubmissionID int64  `json:"submission_id"`
}

func (b Binding) Validate() error {
	if !CanonicalUUID(b.OperationID) || !CanonicalUUID(b.ContestID) || !CanonicalUUID(b.UserID) || b.ProblemID <= 0 || b.SubmissionID <= 0 {
		return ErrInvalid
	}
	return nil
}

type Admission struct {
	Binding
	RegistrationID   string    `json:"registration_id"`
	ScheduleRevision int64     `json:"schedule_revision"`
	AdmittedAt       time.Time `json:"admitted_at"`
}

func (a Admission) Validate(b Binding) error {
	if err := b.Validate(); err != nil {
		return err
	}
	if a.Binding != b {
		return ErrConflict
	}
	if !CanonicalUUID(a.RegistrationID) || a.ScheduleRevision <= 0 || a.AdmittedAt.IsZero() || a.AdmittedAt.Year() < 1 || a.AdmittedAt.Year() > 9999 {
		return ErrInvalid
	}
	return nil
}
func (a Admission) Equal(other Admission) bool {
	return a.Binding == other.Binding && a.RegistrationID == other.RegistrationID && a.ScheduleRevision == other.ScheduleRevision && a.AdmittedAt.Equal(other.AdmittedAt)
}

type Metadata struct{ ProblemTitle, ProblemSlug, Username string }

func (m Metadata) Validate() error {
	if strings.TrimSpace(m.ProblemTitle) == "" || strings.TrimSpace(m.ProblemSlug) == "" || len(m.ProblemTitle) > 500 || len(m.Username) > 255 {
		return ErrInvalid
	}
	return nil
}

type Operation struct {
	Binding
	RequestHash string
	AttemptID   string
	Metadata    Metadata
	PreparedAt  time.Time
	State       State
	Admission   *Admission
}

func (o Operation) Check(r Request) error {
	hash, err := r.Hash()
	if err != nil {
		return err
	}
	if o.OperationID != r.OperationID || o.ContestID != r.ContestID || o.UserID != r.UserID || o.ProblemID != r.ProblemID || o.RequestHash != hash {
		return ErrConflict
	}
	return nil
}

// Snapshot is intentionally free of source, title, username and testcase data.
// AttemptRevision is the existing submission_attempts.ID, not a per-submission counter.
type Snapshot struct {
	Binding
	State           State         `json:"state"`
	Admission       *Admission    `json:"admission,omitempty"`
	ReceivedAt      time.Time     `json:"received_at"`
	AttemptID       string        `json:"attempt_id,omitempty"`
	AttemptRevision int64         `json:"attempt_revision,omitempty"`
	Status          entity.Status `json:"status,omitempty"`
	Verdict         entity.Status `json:"verdict,omitempty"`
	CompletedAt     *time.Time    `json:"completed_at,omitempty"`
}

// Validate rejects partial, contradictory or privacy-expanding durable evidence.
func (s Snapshot) Validate(want Binding) error {
	if want.Validate() != nil || s.Binding != want {
		return ErrUnavailable
	}
	switch s.State {
	case Unknown, InFlight, Aborted:
		if s.Admission != nil || !s.ReceivedAt.IsZero() || s.AttemptID != "" || s.AttemptRevision != 0 || s.Status != "" || s.Verdict != "" || s.CompletedAt != nil {
			return ErrUnavailable
		}
	case Committed:
		if s.Admission == nil || s.Admission.Validate(want) != nil || s.ReceivedAt.IsZero() || !CanonicalUUID(s.AttemptID) || s.AttemptRevision <= 0 {
			return ErrUnavailable
		}
		if _, ok := entity.ParseStatus(string(s.Status)); !ok {
			return ErrUnavailable
		}
		if entity.IsTerminalStatus(s.Status) {
			if s.Verdict != s.Status || s.CompletedAt == nil || s.CompletedAt.IsZero() {
				return ErrUnavailable
			}
		} else if s.Verdict != "" || s.CompletedAt != nil {
			return ErrUnavailable
		}
	default:
		return ErrUnavailable
	}
	return nil
}

// Reconciliation is immutable evidence for one bounded observation, not a claim
// that pending operations have become terminal. Refreshes require a new UUID.
type Reconciliation struct {
	EvidenceID string     `json:"evidence_id"`
	ObservedAt time.Time  `json:"observed_at"`
	Items      []Snapshot `json:"items"`
}

// BindingDigest includes list order and duplicates. Changing either conflicts
// with a durable reconciliation request UUID.
func BindingDigest(bindings []Binding) (string, error) {
	if len(bindings) == 0 || len(bindings) > MaxBatch {
		return "", ErrInvalid
	}
	for _, b := range bindings {
		if err := b.Validate(); err != nil {
			return "", err
		}
	}
	body, err := json.Marshal(struct {
		Version  int
		Bindings []Binding
	}{1, bindings})
	if err != nil {
		return "", ErrInvalid
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]), nil
}
