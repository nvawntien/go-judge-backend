package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"time"

	shared "go-judge-system/pkg/outbox"
	"go-judge-system/pkg/requestctx"
	quiz "go-judge-system/services/problem/internal/application/usecase/quiz"
)

const QuizEvaluationRegistryVersion = "problem-quiz-evaluation-v1"
const QuizEvaluationLane = "quiz-evaluation.v1"
const quizAnsweredType = "astracode.quiz.answered.v1"
const quizEventSource = "astracode/problem-service"
const quizEventTopic = "astracode.problem.events"

// QuizEvaluationRegistry is a separate immutable mapping. In particular this
// never adds a mapping to, or changes the fingerprint of, problem-notification-v1.
func QuizEvaluationRegistry() (*shared.Registry, error) {
	return shared.NewRegistry(QuizEvaluationRegistryVersion, []shared.Mapping{{
		Producer: "problem", Kind: "quiz-attempt", Type: quizAnsweredType,
		Source: quizEventSource, Destination: quizEventTopic, Lane: QuizEvaluationLane,
		Cohort: "quiz-evaluation", KeyFormat: shared.UUIDKey, ValidateData: validateQuizEventData,
	}})
}

// Exact objects reject duplicates, unknowns and nulls, including private fields.
func quizEventObject(raw []byte, keys ...string) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return nil, quiz.ErrUnavailable
	}
	v := make(map[string]json.RawMessage)
	allowed := make(map[string]bool, len(keys))
	for _, k := range keys {
		allowed[k] = true
	}
	for d.More() {
		token, err = d.Token()
		k, ok := token.(string)
		if err != nil || !ok || !allowed[k] {
			return nil, quiz.ErrUnavailable
		}
		if _, exists := v[k]; exists {
			return nil, quiz.ErrUnavailable
		}
		var value json.RawMessage
		if d.Decode(&value) != nil || bytes.Equal(value, []byte("null")) {
			return nil, quiz.ErrUnavailable
		}
		v[k] = value
	}
	if _, err = d.Token(); err != nil {
		return nil, quiz.ErrUnavailable
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, quiz.ErrUnavailable
	}
	return v, nil
}

func validateQuizEventData(raw json.RawMessage) error {
	v, err := quizEventObject(raw, "user_id", "quiz_id", "quiz_attempt_id", "correct", "track")
	if err != nil || len(v) != 5 {
		return shared.ErrInvalid
	}
	var data quiz.AnsweredData
	if json.Unmarshal(raw, &data) != nil || !quizUUID(data.UserID) || !quizUUID(data.QuizID) || !quizUUID(data.AttemptID) || !data.Track.Valid() {
		return shared.ErrInvalid
	}
	return nil
}

type quizEventEnvelope struct {
	SpecVersion     string            `json:"specversion"`
	ID              string            `json:"id"`
	Source          string            `json:"source"`
	Type            string            `json:"type"`
	Subject         string            `json:"subject"`
	Time            string            `json:"time"`
	DataContentType string            `json:"datacontenttype"`
	CorrelationID   string            `json:"correlationid,omitempty"`
	Data            quiz.AnsweredData `json:"data"`
}

func (s *QuizEvaluation) prepareQuizEvent(ctx context.Context, r quiz.Receipt, eventID, publicationID string, now time.Time) (shared.Prepared, error) {
	e := quizEventEnvelope{SpecVersion: "1.0", ID: eventID, Source: quizEventSource, Type: quizAnsweredType, Subject: r.AttemptID, Time: now.UTC().Format(time.RFC3339Nano), DataContentType: "application/json", Data: r.EventData()}
	if id, source := requestctx.Correlation(ctx); (source == "gateway" || source == "propagated") && quizUUID(id) {
		e.CorrelationID = id
	}
	payload, err := json.Marshal(e)
	if err != nil {
		return shared.Prepared{}, quiz.ErrUnavailable
	}
	return s.registry.Prepare(shared.Fact{ID: eventID, EventID: eventID, Producer: "problem", Kind: "quiz-attempt", AggregateKey: r.AttemptID, Source: quizEventSource, Time: now.UTC()}, []shared.Input{{ID: publicationID, Type: quizAnsweredType, Destination: quizEventTopic, Key: r.AttemptID, Lane: QuizEvaluationLane, Payload: payload}})
}

func (s *QuizEvaluation) validateSavedQuizEvent(r quiz.Receipt, eventID, publicationID, occurred string, payload []byte) error {
	fields, err := quizEventObject(payload, "specversion", "id", "source", "type", "subject", "time", "datacontenttype", "correlationid", "data")
	if err != nil || (len(fields) != 8 && len(fields) != 9) || validateQuizEventData(fields["data"]) != nil {
		return quiz.ErrUnavailable
	}
	var e quizEventEnvelope
	if json.Unmarshal(payload, &e) != nil || e.Data != r.EventData() || e.Time != occurred {
		return quiz.ErrUnavailable
	}
	// Preserve the exact originally committed wire bytes and IDs on recovery.
	canonical, err := json.Marshal(e)
	if err != nil || !bytes.Equal(canonical, payload) {
		return quiz.ErrUnavailable
	}
	now, err := time.Parse(time.RFC3339Nano, occurred)
	if err != nil {
		return quiz.ErrUnavailable
	}
	_, err = s.registry.Prepare(shared.Fact{ID: eventID, EventID: eventID, Producer: "problem", Kind: "quiz-attempt", AggregateKey: r.AttemptID, Source: quizEventSource, Time: now}, []shared.Input{{ID: publicationID, Type: quizAnsweredType, Destination: quizEventTopic, Key: r.AttemptID, Lane: QuizEvaluationLane, Payload: payload}})
	if err != nil {
		return quiz.ErrUnavailable
	}
	return nil
}
