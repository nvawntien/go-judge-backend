package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/outbox"
	shared "go-judge-system/pkg/outbox/postgres"
	"go-judge-system/services/learning/internal/application/port/outbound"
)

const source = "astracode/learning-service"
const topic = "astracode.learning.events"
const typ = "astracode.learning.node-completed.v1"
const kind = "roadmap-node"
const lane = "node-progress"

func completionRegistry() (*outbox.Registry, error) {
	return outbox.NewRegistry("learning-completion-v1", []outbox.Mapping{{KeyFormat: outbox.UUIDKey, Producer: "learning", Kind: kind, Type: typ, Source: source, Destination: topic, Lane: lane, Cohort: lane, ValidateData: func(raw json.RawMessage) error {
		var data map[string]string
		if json.Unmarshal(raw, &data) != nil {
			return outbox.ErrInvalid
		}
		for _, k := range []string{"user_id", "node_id"} {
			id, err := uuid.Parse(data[k])
			if err != nil || id == uuid.Nil || id.String() != data[k] {
				return outbox.ErrInvalid
			}
		}
		return nil
	}}})
}
func CompletionPublications(db *sql.DB) (*shared.Store, error) {
	registry, err := completionRegistry()
	if err != nil {
		return nil, err
	}
	return shared.New(db, registry)
}
func NewCreditStore(db *sql.DB) (outbound.LearningRepository, error) {
	registry, err := completionRegistry()
	if err != nil {
		return nil, err
	}
	writer, err := shared.New(db, registry)
	if err != nil {
		return nil, err
	}
	return &creditStore{NewLearningRepository(db), func(ctx context.Context, tx *sql.Tx, user, node, event string, at time.Time) error {
		payload, err := json.Marshal(map[string]any{"specversion": "1.0", "id": event, "source": source, "type": typ, "subject": node, "time": at, "datacontenttype": "application/json", "data": map[string]string{"user_id": user, "node_id": node}})
		if err != nil {
			return err
		}
		prepared, err := registry.Prepare(outbox.Fact{ID: event, EventID: event, Producer: "learning", Kind: kind, AggregateKey: node, Source: source, Time: at}, []outbox.Input{{ID: event, Type: typ, Destination: topic, Key: node, Lane: lane, Payload: payload}})
		if err != nil {
			return err
		}
		return writer.Enqueue(ctx, tx, prepared)
	}}, nil
}
