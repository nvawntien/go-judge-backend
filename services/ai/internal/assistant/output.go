package assistant

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

const (
	maxCitations       = 6
	maxRecommendations = 5
)

// parseAnswer enforces the model contract exactly: one JSON object with the
// keys answer, citations and recommendations and no others, arrays of source
// IDs that all exist in ev. Citations must name a lesson or problem, and no ID
// may repeat within or across the two arrays. Any
// deviation is unusable, so the caller falls back to search results.
func parseAnswer(raw string, ev *evidence) (modelAnswer, error) {
	fields, err := strictObject(strings.TrimSpace(raw))
	if err != nil {
		return modelAnswer{}, errUnusable
	}
	var text string
	var citations, recommendations []string
	if json.Unmarshal(fields["answer"], &text) != nil || !isArray(fields["citations"]) || !isArray(fields["recommendations"]) ||
		json.Unmarshal(fields["citations"], &citations) != nil || json.Unmarshal(fields["recommendations"], &recommendations) != nil ||
		bytes.Equal(fields["answer"], []byte("null")) {
		return modelAnswer{}, errUnusable
	}
	if strings.TrimSpace(text) == "" {
		if len(citations)+len(recommendations) > 0 {
			return modelAnswer{}, errUnusable
		}
		return modelAnswer{abstain: true}, nil
	}
	answer, err := validateAnswer(text)
	if err != nil || len(citations) == 0 || len(citations) > maxCitations || len(recommendations) > maxRecommendations {
		return modelAnswer{}, errUnusable
	}
	seen := map[string]bool{}
	cited, err := ev.resolve(citations, true, seen)
	if err != nil {
		return modelAnswer{}, err
	}
	recommended, err := ev.resolve(recommendations, false, seen)
	if err != nil {
		return modelAnswer{}, err
	}
	return modelAnswer{answer: answer, citations: cited, recommendations: recommended}, nil
}

func isArray(raw json.RawMessage) bool { return bytes.HasPrefix(raw, []byte("[")) }

// strictObject decodes one top-level object whose keys are exactly the model
// contract's, matched case-sensitively and without duplicates.
func strictObject(raw string) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return nil, errUnusable
	}
	fields := map[string]json.RawMessage{}
	for dec.More() {
		token, err := dec.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return nil, errUnusable
		}
		if _, dup := fields[key]; dup || (key != "answer" && key != "citations" && key != "recommendations") {
			return nil, errUnusable
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return nil, errUnusable
		}
		fields[key] = value
	}
	if _, err := dec.Token(); err != nil {
		return nil, errUnusable
	}
	if _, err := dec.Token(); err != io.EOF || len(fields) != 3 {
		return nil, errUnusable
	}
	return fields, nil
}
