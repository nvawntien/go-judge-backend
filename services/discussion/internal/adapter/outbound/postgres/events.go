package postgres

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/outbox"
	shared "go-judge-system/pkg/outbox/postgres"
	"go-judge-system/services/discussion/internal/application/port"
	"go-judge-system/services/discussion/internal/domain"
)

const source = "astracode/discussion-service"
const topic = "astracode.discussion.events"
const lane = "discussion"

func eventType(kind string) string {
	if kind == "changes_requested" {
		kind = "changes-requested"
	}
	return "astracode.discussion." + kind + ".v1"
}
func New(db *sql.DB) (*Store, error) {
	var mappings []outbox.Mapping
	for _, kind := range []string{"approved", "changes_requested", "rejected", "published", "liked", "commented", "replied"} {
		mappings = append(mappings, outbox.Mapping{Producer: "discussion", Kind: "post", Type: eventType(kind), Source: source, Destination: topic, Lane: lane, Cohort: lane, KeyFormat: outbox.UUIDKey, ValidateData: func(raw json.RawMessage) error {
			var data map[string]string
			if json.Unmarshal(raw, &data) != nil || !domain.ValidID(data["post_id"]) || !domain.ValidID(data["user_id"]) {
				return outbox.ErrInvalid
			}
			if kind == "commented" || kind == "replied" {
				if len(data) != 3 || !domain.ValidID(data["comment_id"]) {
					return outbox.ErrInvalid
				}
			} else if len(data) != 2 {
				return outbox.ErrInvalid
			}
			return nil
		}})
	}
	reg, err := outbox.NewRegistry("discussion-v2", mappings)
	if err != nil {
		return nil, err
	}
	writer, err := shared.New(db, reg)
	if err != nil {
		return nil, err
	}
	return &Store{db, reg, writer}, nil
}
func (s *Store) Publications() outbox.Store { return s.writer }
func (t *tx) Emit(e port.Event, at time.Time) error {
	id := uuid.NewString()
	data := map[string]string{"user_id": e.Recipient, "post_id": e.PostID}
	if e.CommentID != "" {
		data["comment_id"] = e.CommentID
	}
	payload, err := json.Marshal(map[string]any{"specversion": "1.0", "id": id, "source": source, "type": eventType(e.Kind), "subject": e.PostID, "time": at.UTC(), "datacontenttype": "application/json", "data": data})
	if err != nil {
		return err
	}
	prepared, err := t.registry.Prepare(outbox.Fact{ID: id, EventID: id, Producer: "discussion", Kind: "post", AggregateKey: e.PostID, Source: source, Time: at.UTC()}, []outbox.Input{{ID: id, Type: eventType(e.Kind), Destination: topic, Key: e.PostID, Lane: lane, Payload: payload}})
	if err != nil {
		return err
	}
	return t.writer.Enqueue(t.ctx, t.sql, prepared)
}
