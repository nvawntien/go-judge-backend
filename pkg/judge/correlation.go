package judge

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	"go-judge-system/pkg/requestctx"
)

// CorrelationID selects producer diagnostics without changing business identity.
func CorrelationID(ctx context.Context, attempt string) string {
	id, _ := requestctx.Correlation(ctx)
	id, _ = requestctx.Correlation(AttemptContext(ctx, id, attempt))
	return id
}

// AttemptContext reconstructs legacy provenance even after fallback was put on
// the wire. It never validates or changes the business AttemptID or fences.
func AttemptContext(ctx context.Context, id, attempt string) context.Context {
	previous, source := requestctx.Correlation(ctx)
	ctx = requestctx.WithoutCorrelation(ctx)
	legacy := ""
	if parsed, err := uuid.Parse(attempt); err == nil {
		legacy = parsed.String()
	}
	if !requestctx.ValidCorrelation(id) {
		id = legacy
	}
	if id == "" {
		return ctx
	}
	if id == legacy {
		source = "legacy_attempt"
	} else if id != previous {
		source = "propagated"
	}
	if source == "" {
		source = "propagated"
	}
	return requestctx.WithCorrelation(ctx, id, source)
}

// PayloadContext inspects only diagnostic metadata. The relay must publish the
// original persisted bytes, including unknown properties and whitespace.
func PayloadContext(ctx context.Context, data []byte) context.Context {
	var envelope struct {
		AttemptID   string          `json:"attempt_id"`
		Correlation json.RawMessage `json:"correlation_id"`
	}
	if json.Unmarshal(data, &envelope) != nil {
		return requestctx.WithoutCorrelation(ctx)
	}
	return AttemptContext(ctx, optionalCorrelation(data), envelope.AttemptID)
}

// Outer RawMessage fields shadow the alias's optional string, so wrong-type
// diagnostics cannot make json.Unmarshal reject otherwise valid business data.
func (m *JobMessage) UnmarshalJSON(data []byte) error {
	type wire JobMessage
	value := struct {
		*wire
		Correlation json.RawMessage `json:"correlation_id"`
	}{wire: (*wire)(m)}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	m.CorrelationID = optionalCorrelation(data)
	return nil
}
func (m *ResultMessage) UnmarshalJSON(data []byte) error {
	type wire ResultMessage
	value := struct {
		*wire
		Correlation json.RawMessage `json:"correlation_id"`
	}{wire: (*wire)(m)}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	m.CorrelationID = optionalCorrelation(data)
	return nil
}

func optionalCorrelation(data []byte) string {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return ""
	}
	count, id := 0, ""
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return ""
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return ""
		}
		if strings.EqualFold(key.(string), "correlation_id") {
			count++
			var value string
			if json.Unmarshal(raw, &value) == nil && requestctx.ValidCorrelation(value) {
				id = value
			} else {
				id = ""
			}
		}
	}
	if count != 1 {
		return ""
	}
	return id
}

// PayloadAttemptID exposes only a canonical diagnostic identity. The original
// business value remains unchanged in the persisted and published bytes.
func PayloadAttemptID(data []byte) string {
	var value struct {
		AttemptID string `json:"attempt_id"`
	}
	if json.Unmarshal(data, &value) != nil {
		return ""
	}
	parsed, err := uuid.Parse(value.AttemptID)
	if err != nil {
		return ""
	}
	return parsed.String()
}
