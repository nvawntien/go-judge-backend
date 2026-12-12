package outbox

import (
	"encoding/json"
	"strconv"
	"time"

	shared "go-judge-system/pkg/outbox"
	"go-judge-system/services/problem/internal/application/port/outbound"
)

// ValidateBatch enforces the required fact boundary before any persistence.
// It validates shape, not trusted execution or current actor permissions.
func ValidateBatch(items []outbound.ReviewPublication) error {
	if len(items) < 1 || len(items) > 2 {
		return shared.ErrInvalid
	}
	for _, item := range items {
		if err := validateItem(item); err != nil {
			return err
		}
	}
	first := items[0]
	if first.Type == Pending {
		return shared.ErrInvalid
	}
	if first.Type == PrecheckCompleted && first.Outcome == "passed" {
		if len(items) != 2 {
			return shared.ErrInvalid
		}
		next := items[1]
		if next.Type != Pending || next.OccurrenceID != first.OccurrenceID || next.ReviewID != first.ReviewID || next.ContentID != first.ContentID || next.Kind != first.Kind || next.Subject != first.Subject || next.UserID != first.UserID || next.Origin != first.Origin || next.OriginatingRequestID != first.OriginatingRequestID || next.OccurredAt.Before(first.OccurredAt) {
			return shared.ErrInvalid
		}
	} else if len(items) != 1 {
		return shared.ErrInvalid
	}
	return nil
}

func validateItem(item outbound.ReviewPublication) error {
	if !canonicalUUID(item.OccurrenceID) || !canonicalUUID(item.ContentID) || item.OccurredAt.IsZero() || item.OccurredAt.Year() < 1 || item.OccurredAt.Year() > 9999 {
		return shared.ErrInvalid
	}
	if item.Origin != "request" && item.Origin != "scheduled" && item.Origin != "unknown" {
		return shared.ErrInvalid
	}
	if item.OriginatingRequestID != "" && (item.Origin != "request" || !canonicalUUID(item.OriginatingRequestID)) {
		return shared.ErrInvalid
	}
	if _, err := data(item); err != nil {
		return err
	}
	return nil
}

func data(item outbound.ReviewPublication) ([]byte, error) {
	var id any = item.Subject
	if item.Kind == "problem" {
		n, err := strconv.ParseInt(item.Subject, 10, 64)
		if err != nil || n <= 0 || strconv.FormatInt(n, 10) != item.Subject {
			return nil, shared.ErrInvalid
		}
		id = n
	}
	values := map[string]any{"user_id": item.UserID, "review_id": item.ReviewID, "content_kind": item.Kind, "content_id": id}
	if item.Outcome != "" {
		values["outcome"] = item.Outcome
	}
	if item.DecisionID != "" {
		values["decision_id"] = item.DecisionID
	}
	if item.Decision != "" {
		values["decision"] = item.Decision
	}
	if item.ReasonCategory != "" {
		values["reason_category"] = item.ReasonCategory
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return nil, shared.ErrInvalid
	}
	if err = validateData(raw, item.Kind, item.Type); err != nil {
		return nil, err
	}
	return raw, nil
}

// Prepare uses identities resolved from the owning durable journal. Never call
// this with new IDs to retry a committed occurrence. The shared registry checks
// immutable envelope/routing/key/bytes including the 65536-byte limit.
func Prepare(item outbound.ReviewPublication, eventID, publicationID string) (shared.Prepared, error) {
	if err := validateItem(item); err != nil {
		return shared.Prepared{}, err
	}
	raw, err := data(item)
	if err != nil {
		return shared.Prepared{}, err
	}
	envelope := struct {
		Specversion string          `json:"specversion"`
		ID          string          `json:"id"`
		Source      string          `json:"source"`
		Type        string          `json:"type"`
		Subject     string          `json:"subject"`
		Time        string          `json:"time"`
		ContentType string          `json:"datacontenttype"`
		Correlation string          `json:"correlationid,omitempty"`
		Data        json.RawMessage `json:"data"`
	}{"1.0", eventID, Source, item.Type, item.Subject, item.OccurredAt.UTC().Format(time.RFC3339Nano), "application/json", item.OriginatingRequestID, raw}
	payload, err := json.Marshal(envelope)
	if err != nil {
		return shared.Prepared{}, shared.ErrInvalid
	}
	registry, err := Registry()
	if err != nil {
		return shared.Prepared{}, err
	}
	return registry.Prepare(shared.Fact{ID: eventID, EventID: eventID, Producer: "problem", Kind: item.Kind, AggregateKey: item.Subject, Source: Source, Time: item.OccurredAt}, []shared.Input{{ID: publicationID, Type: item.Type, Destination: Topic, Key: item.Subject, Lane: Lane, Payload: payload}})
}
