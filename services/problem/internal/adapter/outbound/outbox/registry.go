// Package outbox prepares sanitized permanent Problem moderation publications.
// It owns no relay, transaction, runtime registration or source authority.
package outbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"

	"github.com/google/uuid"
	shared "go-judge-system/pkg/outbox"
)

const (
	RegistryVersion   = "problem-notification-v1"
	Lane              = "content-review.v1"
	Topic             = "astracode.problem.events"
	Source            = "astracode/problem-service"
	Submitted         = "astracode.problem.content-submitted.v1"
	PrecheckCompleted = "astracode.problem.pre-check-completed.v1"
	Pending           = "astracode.problem.review-pending.v1"
	Decided           = "astracode.problem.moderation-decided.v1"
)

func canonicalUUID(s string) bool {
	u, err := uuid.Parse(s)
	return err == nil && u != uuid.Nil && u.String() == s
}

// Registry includes every permanent review type for BOTH kinds, independent of
// enabled transitions. Validation bodies are versioned producer-owned policy.
func Registry() (*shared.Registry, error) {
	var rules []shared.Mapping
	for _, kind := range []string{"problem", "quiz"} {
		key := shared.UUIDKey
		if kind == "problem" {
			key = shared.DecimalKey
		}
		for _, typ := range []string{Submitted, PrecheckCompleted, Pending, Decided} {
			rules = append(rules, shared.Mapping{Producer: "problem", Kind: kind, Type: typ,
				Source: Source, Destination: Topic, Lane: Lane, Cohort: "content-review", KeyFormat: key,
				ValidateData: func(raw json.RawMessage) error { return validateData(raw, kind, typ) }})
		}
	}
	return shared.NewRegistry(RegistryVersion, rules)
}

func object(raw []byte) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return nil, shared.ErrInvalid
	}
	values := map[string]json.RawMessage{}
	for d.More() {
		token, err = d.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return nil, shared.ErrInvalid
		}
		if _, exists := values[key]; exists {
			return nil, shared.ErrInvalid
		}
		var value json.RawMessage
		if d.Decode(&value) != nil {
			return nil, shared.ErrInvalid
		}
		values[key] = value
	}
	if _, err = d.Token(); err != nil {
		return nil, shared.ErrInvalid
	}
	if _, err = d.Token(); !errors.Is(err, io.EOF) {
		return nil, shared.ErrInvalid
	}
	return values, nil
}
func text(values map[string]json.RawMessage, key string) string {
	var s string
	_ = json.Unmarshal(values[key], &s)
	return s
}
func validateData(raw []byte, kind, typ string) error {
	v, err := object(raw)
	if err != nil {
		return err
	}
	allowed := map[string]bool{"user_id": true, "review_id": true, "content_kind": true, "content_id": true}
	switch typ {
	case Submitted, Pending:
	case PrecheckCompleted:
		allowed["outcome"] = true
		if x := text(v, "outcome"); x != "passed" && x != "failed" && x != "system_error" {
			return shared.ErrInvalid
		}
	case Decided:
		allowed["decision_id"], allowed["decision"], allowed["reason_category"] = true, true, true
		if !canonicalUUID(text(v, "decision_id")) {
			return shared.ErrInvalid
		}
		decision, reason := text(v, "decision"), text(v, "reason_category")
		if decision != "approved" && decision != "changes_requested" && decision != "rejected" {
			return shared.ErrInvalid
		}
		if decision == "rejected" && reason == "" {
			return shared.ErrInvalid
		}
		if _, present := v["reason_category"]; present {
			if reason != "broken" && reason != "quality" && reason != "duplicate" && reason != "policy" && reason != "other" {
				return shared.ErrInvalid
			}
		}
	default:
		return shared.ErrInvalid
	}
	for key := range v {
		if !allowed[key] {
			return shared.ErrInvalid
		}
	}
	if !canonicalUUID(text(v, "user_id")) || !canonicalUUID(text(v, "review_id")) || text(v, "content_kind") != kind {
		return shared.ErrInvalid
	}
	switch kind {
	case "problem":
		rawID := string(v["content_id"])
		n, e := strconv.ParseInt(rawID, 10, 64)
		if e != nil || n <= 0 || strconv.FormatInt(n, 10) != rawID {
			return shared.ErrInvalid
		}
	case "quiz":
		if !canonicalUUID(text(v, "content_id")) {
			return shared.ErrInvalid
		}
	default:
		return shared.ErrInvalid
	}
	return nil
}
