// Package practice decodes committed owner event contracts. Decoding does not
// authenticate a broker producer, establish practice eligibility, or apply facts.
package practice

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/domain"
)

const maxValueBytes = 65536
const judgedType = "astracode.submission.judged.v1"
const answeredType = "astracode.quiz.answered.v1"

var ErrInvalid = errors.New("invalid committed practice event")
var ErrUnsupported = errors.New("unsupported committed practice event")

// UUID identities are normalized to canonical lowercase; Subject retains the
// exact transport identity for key binding.
// Fact reports only what the owner event says. Success is accepted/correct, not
// practice eligibility. Callers must separately establish trusted delivery and
// owner eligibility/correction semantics before any durable effect.
type Fact struct {
	Source, EventID, EventType, Subject, UserID string
	Item                                        domain.Item
	Success                                     bool
	Track                                       contenttrack.Track
	Time                                        time.Time
	AttemptID                                   string
	SubmissionID, AttemptRevision               int64
	SubmittedAt, CompletedAt                    time.Time
	Contest                                     *ContestContext
}

type ContestContext struct {
	ID         string
	AdmittedAt time.Time
}

// Decode validates the permanent ADR-0005 envelope and the two selected payloads.
// Unknown optional fields are ignored. No bytes are retained or mutated; errors
// contain no event data. Unsupported types must not be recorded as processed.
func Decode(topic string, key, value []byte) (Fact, error) {
	var zero Fact
	if len(value) > maxValueBytes || !utf8.Valid(value) || !utf8.Valid(key) {
		return zero, ErrInvalid
	}
	env, err := object(value, "specversion", "id", "source", "type", "subject", "time", "datacontenttype", "correlationid", "data", "data_base64")
	if err != nil {
		return zero, err
	}
	if _, exists := env["data_base64"]; exists {
		return zero, ErrInvalid
	}
	version, err := text(env, "specversion")
	if err != nil || version != "1.0" {
		return zero, ErrInvalid
	}
	eventID, err := text(env, "id")
	if err != nil || !validUUID(eventID) {
		return zero, ErrInvalid
	}
	source, err := text(env, "source")
	if err != nil {
		return zero, ErrInvalid
	}
	kind, err := text(env, "type")
	if err != nil {
		return zero, ErrInvalid
	}
	subject, err := text(env, "subject")
	if err != nil || subject == "" || !bytes.Equal(key, []byte(subject)) {
		return zero, ErrInvalid
	}
	at, err := timestamp(env, "time")
	if err != nil {
		return zero, err
	}
	media, err := text(env, "datacontenttype")
	if err != nil || media != "application/json" {
		return zero, ErrInvalid
	}
	if _, exists := env["correlationid"]; exists {
		id, err := text(env, "correlationid")
		if err != nil || !canonicalUUID(id) {
			return zero, ErrInvalid
		}
	}
	// Even unsupported types must have the required structured data object;
	// its version-specific identities are interpreted only after dispatch.
	data, exists := env["data"]
	if !exists || len(data) == 0 || data[0] != '{' {
		return zero, ErrInvalid
	}
	f := Fact{Source: source, EventID: strings.ToLower(eventID), EventType: kind, Subject: subject, Time: at}
	switch kind {
	case judgedType:
		if topic != "astracode.submission.events" || source != "astracode/submission-service" {
			return zero, ErrInvalid
		}
		err = judged(env["data"], &f)
	case answeredType:
		if topic != "astracode.problem.events" || source != "astracode/problem-service" {
			return zero, ErrInvalid
		}
		err = answered(env["data"], &f)
	default:
		return zero, ErrUnsupported
	}
	if err != nil {
		return zero, err
	}
	return f, nil
}

func judged(raw []byte, f *Fact) error {
	d, err := object(raw, "user_id", "submission_id", "problem_id", "attempt_id", "submitted_at", "contest_id", "verdict", "attempt_revision", "completed_at", "track", "admitted_at")
	if err != nil {
		return err
	}
	if err := common(d, f); err != nil {
		return err
	}
	f.SubmissionID, err = numericID(d["submission_id"])
	if err != nil {
		return err
	}
	if strconv.FormatInt(f.SubmissionID, 10) != f.Subject {
		return ErrInvalid
	}
	problemID, err := numericID(d["problem_id"])
	if err != nil {
		return err
	}
	f.Item = domain.Item{Kind: domain.Problem, ID: strconv.FormatInt(problemID, 10)}
	f.AttemptID, err = text(d, "attempt_id")
	if err != nil || !validUUID(f.AttemptID) {
		return ErrInvalid
	}
	f.AttemptID = strings.ToLower(f.AttemptID)
	revision, err := text(d, "attempt_revision")
	if err != nil {
		return err
	}
	f.AttemptRevision, err = numericID([]byte(revision))
	if err != nil {
		return err
	}
	f.SubmittedAt, err = timestamp(d, "submitted_at")
	if err != nil {
		return err
	}
	f.CompletedAt, err = timestamp(d, "completed_at")
	if err != nil {
		return err
	}
	verdict, err := text(d, "verdict")
	if err != nil {
		return err
	}
	switch verdict {
	case "accepted":
		f.Success = true
	case "wrong_answer", "time_limit_exceeded", "memory_limit_exceeded", "output_limit_exceeded", "runtime_error", "compilation_error", "system_error":
	default:
		return ErrInvalid
	}
	_, contest := d["contest_id"]
	_, admitted := d["admitted_at"]
	if contest != admitted {
		return ErrInvalid
	}
	if contest {
		id, err := text(d, "contest_id")
		if err != nil || !validUUID(id) || f.Track != contenttrack.DSA {
			return ErrInvalid
		}
		at, err := timestamp(d, "admitted_at")
		if err != nil {
			return err
		}
		f.Contest = &ContestContext{ID: strings.ToLower(id), AdmittedAt: at}
	}
	return nil
}

func answered(raw []byte, f *Fact) error {
	d, err := object(raw, "user_id", "quiz_id", "quiz_attempt_id", "correct", "track")
	if err != nil {
		return err
	}
	if err := common(d, f); err != nil {
		return err
	}
	id, err := text(d, "quiz_id")
	if err != nil || !validUUID(id) {
		return ErrInvalid
	}
	f.Item = domain.Item{Kind: domain.Quiz, ID: strings.ToLower(id)}
	f.AttemptID, err = text(d, "quiz_attempt_id")
	if err != nil || !validUUID(f.AttemptID) || f.Subject != f.AttemptID {
		return ErrInvalid
	}
	f.AttemptID = strings.ToLower(f.AttemptID)
	switch string(d["correct"]) {
	case "true":
		f.Success = true
	case "false":
		f.Success = false
	default:
		return ErrInvalid
	}
	return nil
}

func common(d map[string]json.RawMessage, f *Fact) error {
	var err error
	f.UserID, err = text(d, "user_id")
	if err != nil || !validUUID(f.UserID) {
		return ErrInvalid
	}
	f.UserID = strings.ToLower(f.UserID)
	track, err := text(d, "track")
	if err != nil {
		return err
	}
	f.Track = contenttrack.Track(track)
	if !f.Track.Valid() {
		return ErrInvalid
	}
	return nil
}

// object only guards the declared fields of these concrete contracts. Unknown
// optional fields remain opaque (including their numeric values).
func object(raw []byte, known ...string) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	token, err := dec.Token()
	if err != nil || token != json.Delim('{') {
		return nil, ErrInvalid
	}
	result := make(map[string]json.RawMessage)
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return nil, ErrInvalid
		}
		key, ok := token.(string)
		if !ok {
			return nil, ErrInvalid
		}
		declared := false
		for _, name := range known {
			if key == name {
				declared = true
				break
			}
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, ErrInvalid
		}
		if declared {
			if _, duplicate := result[key]; duplicate {
				return nil, ErrInvalid
			}
			if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return nil, ErrInvalid
			}
			result[key] = value
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, ErrInvalid
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, ErrInvalid
	}
	return result, nil
}

func text(d map[string]json.RawMessage, key string) (string, error) {
	raw, exists := d[key]
	if !exists {
		return "", ErrInvalid
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", ErrInvalid
	}
	return value, nil
}
func timestamp(d map[string]json.RawMessage, key string) (time.Time, error) {
	value, err := text(d, key)
	if err != nil || !strings.HasSuffix(value, "Z") {
		return time.Time{}, ErrInvalid
	}
	// Match RFC3339's fixed separators and dot fractional seconds, rather than
	// time.Parse's additional comma-fraction and single-digit-hour acceptance.
	if len(value) < 20 || value[10] != 'T' || value[13] != ':' || value[16] != ':' {
		return time.Time{}, ErrInvalid
	}
	if len(value) > 20 {
		if value[19] != '.' || len(value) == 21 {
			return time.Time{}, ErrInvalid
		}
		for _, c := range value[20 : len(value)-1] {
			if c < '0' || c > '9' {
				return time.Time{}, ErrInvalid
			}
		}
	}
	at, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, ErrInvalid
	}
	return at, nil
}
func numericID(raw []byte) (int64, error) {
	if len(raw) == 0 || raw[0] < '1' || raw[0] > '9' {
		return 0, ErrInvalid
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return 0, ErrInvalid
		}
	}
	// json.Number retains the original integer token; never pass through float64.
	n, err := json.Number(string(raw)).Int64()
	if err != nil || n < 1 {
		return 0, ErrInvalid
	}
	return n, nil
}
func validUUID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && len(id) == 36 && strings.EqualFold(parsed.String(), id)
}
func canonicalUUID(id string) bool { return validUUID(id) && strings.ToLower(id) == id }
