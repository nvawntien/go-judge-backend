package judge

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"unicode/utf8"

	"github.com/google/uuid"
)

const ReferencePolicy = "reference-v1"

// ReferenceBinding is the private Problem/Judge contract. The URL and source
// are transport secrets and never form part of the result or stored digest.
type ReferenceBinding struct {
	Policy                                               string
	CommandID, AuthorID, ContentID, ReviewID, RevisionID string
	DatasetID, SolutionID, AttemptID                     string
	ProblemID                                            int64
	SourceSHA256, DatasetSHA256, Language                string
	Version, TestCount                                   int32
	TimeLimitMS, MemoryLimitKB, DeadlineUnixMillis       int64
}

var ErrReference = errors.New("invalid frozen reference")

func (b ReferenceBinding) Digest() (string, error) {
	if b.Policy != ReferencePolicy || b.ProblemID < 1 || b.Version < 1 || b.TestCount < 1 || b.DeadlineUnixMillis < 1 ||
		!ValidExecutionLimits(b.TimeLimitMS, b.MemoryLimitKB) || b.TimeLimitMS > 2000 || b.MemoryLimitKB > 256*1024 {
		return "", ErrReference
	}
	switch b.Language {
	case "GO", "CPP", "JAVA", "PYTHON":
	default:
		return "", ErrReference
	}
	seen := make(map[string]bool)
	for _, v := range []string{b.CommandID, b.AuthorID, b.ContentID, b.ReviewID, b.RevisionID, b.DatasetID, b.SolutionID, b.AttemptID} {
		id, err := uuid.Parse(v)
		if err != nil || id == uuid.Nil || id.String() != v || seen[v] {
			return "", ErrReference
		}
		seen[v] = true
	}
	for _, s := range []string{b.SourceSHA256, b.DatasetSHA256} {
		if len(s) != 64 {
			return "", ErrReference
		}
		raw, err := hex.DecodeString(s)
		if err != nil || hex.EncodeToString(raw) != s {
			return "", ErrReference
		}
	}
	// Field order and encoding are pinned by ReferencePolicy.
	raw, err := json.Marshal(b)
	if err != nil {
		return "", ErrReference
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func (b ReferenceBinding) MatchesSource(source string) bool {
	if len(source) == 0 || len(source) > 256*1024 || !utf8.ValidString(source) {
		return false
	}
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:]) == b.SourceSHA256
}

// ReferenceOutcome contains only the one-based sequence of verdict codes.
// A separate type prevents propagation of compiler output or official cases.
type ReferenceOutcome struct {
	AttemptID, BindingSHA256, Status string
	Cases                            []string
}

func (r ReferenceOutcome) Validate(b ReferenceBinding) error {
	digest, err := b.Digest()
	if err != nil || r.BindingSHA256 != digest || r.AttemptID != b.AttemptID || len(r.Cases) > int(b.TestCount) {
		return ErrReference
	}
	if r.Status == "COMPILATION_ERROR" && len(r.Cases) == 0 {
		return nil
	}
	if len(r.Cases) == 0 || r.Cases[len(r.Cases)-1] != r.Status {
		return ErrReference
	}
	for _, v := range r.Cases[:len(r.Cases)-1] {
		if v != "ACCEPTED" {
			return ErrReference
		}
	}
	switch r.Status {
	case "ACCEPTED":
		if len(r.Cases) == int(b.TestCount) {
			return nil
		}
	case "WRONG_ANSWER", "RUNTIME_ERROR", "TIME_LIMIT_EXCEEDED", "MEMORY_LIMIT_EXCEEDED", "OUTPUT_LIMIT_EXCEEDED":
		return nil
	}
	return ErrReference
}
