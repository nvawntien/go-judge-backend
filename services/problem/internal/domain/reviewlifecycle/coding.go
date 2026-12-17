package reviewlifecycle

import (
	"crypto/sha256"
	"encoding/hex"
)

// ReferenceAttempt comes from the admitted reference dispatch, never a public
// submission ID. Its source and dataset digests refer to immutable owner rows.
type ReferenceAttempt struct {
	Binding                                FrozenBinding
	AttemptID, SourceSHA256, DatasetSHA256 string
	DatasetVersion, TestCount              int
}

type ReferenceCase struct {
	Index  int
	Status string
}

// ReferenceResult deliberately omits all source, compiler and testcase text.
type ReferenceResult struct {
	Attempt ReferenceAttempt
	Status  string
	Cases   []ReferenceCase
}

func validSHA256(value string) bool {
	if len(value) != sha256.Size*2 {
		return false
	}
	raw, err := hex.DecodeString(value)
	return err == nil && hex.EncodeToString(raw) == value
}

func (a ReferenceAttempt) Validate() error {
	if a.Binding.Validate() != nil || a.Binding.Kind != Problem || !canonicalUUID(a.AttemptID) ||
		!validSHA256(a.SourceSHA256) || !validSHA256(a.DatasetSHA256) || a.DatasetVersion < 1 || a.TestCount < 1 {
		return ErrInvalid
	}
	return nil
}

// PrecheckTarget classifies evidence only. The owner must still verify the
// authority and lock the current cycle before writing a state transition.
func (a ReferenceAttempt) PrecheckTarget(r ReferenceResult) (State, error) {
	if err := a.Validate(); err != nil {
		return "", err
	}
	if r.Attempt != a {
		return "", ErrConflict
	}
	if len(r.Cases) > a.TestCount {
		return "", ErrUnavailable
	}
	for i, c := range r.Cases {
		if c.Index != i+1 || (i < len(r.Cases)-1 && c.Status != "ACCEPTED") {
			return "", ErrUnavailable
		}
	}
	switch r.Status {
	case "ACCEPTED":
		if len(r.Cases) == a.TestCount && r.Cases[len(r.Cases)-1].Status == r.Status {
			return Pending, nil
		}
	case "COMPILATION_ERROR":
		if len(r.Cases) == 0 {
			return PrecheckFailed, nil
		}
	case "WRONG_ANSWER", "MEMORY_LIMIT_EXCEEDED", "TIME_LIMIT_EXCEEDED", "RUNTIME_ERROR", "OUTPUT_LIMIT_EXCEEDED":
		if len(r.Cases) > 0 && r.Cases[len(r.Cases)-1].Status == r.Status {
			return PrecheckFailed, nil
		}
	}
	return "", ErrUnavailable
}
