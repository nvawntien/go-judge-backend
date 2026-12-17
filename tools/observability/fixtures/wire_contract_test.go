package fixtures

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// candidateCorrelation models only the frozen additive contract. Production
// decoding and integration belong to Task 3.1.
func candidateCorrelation(data []byte, attemptID string) (string, string, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if _, err := decoder.Token(); err != nil {
		return "", "", err
	}
	var value json.RawMessage
	count := 0
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return "", "", err
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return "", "", err
		}
		if token == "correlation_id" {
			count++
			value = raw
		}
	}
	if _, err := decoder.Token(); err != nil {
		return "", "", err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return "", "", io.ErrUnexpectedEOF
	}
	var correlation string
	if count == 1 {
		_ = json.Unmarshal(value, &correlation)
	}
	parsed, err := uuid.Parse(correlation)
	valid := err == nil && len(correlation) == 36 && parsed.String() == correlation
	attempt, attemptErr := uuid.Parse(attemptID)
	if valid && attemptErr == nil && correlation == attempt.String() {
		return correlation, "legacy_attempt", nil
	}
	if valid {
		return correlation, "propagated", nil
	}
	if attemptErr == nil {
		return attempt.String(), "legacy_attempt", nil
	}
	return "", "", nil
}

func TestOldNewJobAndResultMatrix(t *testing.T) {
	attempt := "22345678-1234-4234-8234-123456789abc"
	correlation := "12345678-1234-4234-8234-123456789abc"
	for _, kind := range []string{"job", "result"} {
		for _, producer := range []string{"old", "new"} {
			for _, consumer := range []string{"old", "new"} {
				t.Run(kind+"/"+producer+"/"+consumer, func(t *testing.T) {
					fields := map[string]any{"submission_id": int64(1), "attempt_id": attempt, "status": "ACCEPTED", "test_cases": []any{}, "problem_id": int64(2), "language": "cpp", "source_code": "synthetic fixture"}
					if producer == "new" {
						fields["correlation_id"] = correlation
					}
					data, err := json.Marshal(fields)
					if err != nil {
						t.Fatal(err)
					}
					if kind == "job" {
						var old JobMessage
						if err := json.Unmarshal(data, &old); err != nil {
							t.Fatal(err)
						}
						if old.SubmissionID != 1 || old.AttemptID != attempt || old.SourceCode != "synthetic fixture" {
							t.Fatal("old job fields changed")
						}
					} else {
						var old ResultMessage
						if err := json.Unmarshal(data, &old); err != nil {
							t.Fatal(err)
						}
						if old.SubmissionID != 1 || old.AttemptID != attempt || old.Status != "ACCEPTED" {
							t.Fatal("old result fields changed")
						}
					}
					if consumer == "new" {
						id, source, err := candidateCorrelation(data, attempt)
						if err != nil {
							t.Fatal(err)
						}
						expected, expectedSource := attempt, "legacy_attempt"
						if producer == "new" {
							expected, expectedSource = correlation, "propagated"
						}
						if id != expected || source != expectedSource {
							t.Fatalf("unexpected correlation %s %s", id, source)
						}
					}
				})
			}
		}
	}
}

func TestUnusableMetadataAndDurableFallback(t *testing.T) {
	attempt := "22345678-1234-4234-8234-123456789abc"
	values := []string{"", `,"correlation_id":null`, `,"correlation_id":""`, `,"correlation_id":17`, `,"correlation_id":{}`, `,"correlation_id":"invalid"`, `,"correlation_id":"` + strings.Repeat("a", 1024) + `"`, `,"correlation_id":"12345678-1234-4234-8234-123456789abc","correlation_id":"12345678-1234-4234-8234-123456789abc"`}
	for _, suffix := range values {
		data := []byte(`{"attempt_id":"` + attempt + `"` + suffix + `}`)
		id, source, err := candidateCorrelation(data, attempt)
		if err != nil || id != attempt || source != "legacy_attempt" {
			t.Fatalf("fallback failed for %s", suffix)
		}
		// Result reconstruction after restart keeps the synthesized value. Each
		// fresh decode represents a new process or retry context.
		for retry := 0; retry < 3; retry++ {
			data, _ = json.Marshal(map[string]string{"attempt_id": attempt, "correlation_id": id})
			id, source, err = candidateCorrelation(data, attempt)
			if err != nil || id != attempt || source != "legacy_attempt" {
				t.Fatal("provenance lost")
			}
		}
	}
	id, source, err := candidateCorrelation([]byte(`{}`), "invalid")
	if err != nil || id != "" || source != "" {
		t.Fatal("invalid attempt gained authority")
	}
}
