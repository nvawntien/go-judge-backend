package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"go-judge-system/pkg/outbox"
	outboxpg "go-judge-system/pkg/outbox/postgres"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

const publicationSource = "astracode/contest-service"
const publicationTopic = "astracode.contest.events"
const publicationLane = "contest-lifecycle.v1"
const registeredType = "astracode.contest.registered.v1"
const reminderType = "astracode.contest.starting-soon.v1"

// Publisher prepares immutable permanent events and enqueues on the caller's
// owning business transaction. The caller must roll back on EVERY error; this
// adapter never begins or commits a transaction and never talks to Kafka.
// Owner-local outbox tables must be separately reviewed/migrated before use.
type Publisher struct {
	registry *outbox.Registry
	store    *outboxpg.Store
	newID    application.NewID
}

func NewPublisher(db *sql.DB, newID application.NewID) (*Publisher, error) {
	if newID == nil {
		return nil, application.ErrInvalid
	}
	registry, err := PublicationRegistry()
	if err != nil {
		return nil, err
	}
	store, err := outboxpg.New(db, registry)
	if err != nil {
		return nil, err
	}
	return &Publisher{registry, store, newID}, nil
}

func PublicationRegistry() (*outbox.Registry, error) {
	var mappings []outbox.Mapping
	for _, typ := range []string{registeredType, reminderType, "astracode.contest.finished.v1", "astracode.contest.standings-finalized.v1"} {
		typ := typ
		mappings = append(mappings, outbox.Mapping{Producer: "contest", Kind: "contest", Type: typ, Source: publicationSource, Destination: publicationTopic, Lane: publicationLane, Cohort: "contest-lifecycle", KeyFormat: outbox.UUIDKey, Legacy: false, ValidateData: func(raw json.RawMessage) error { return validatePublicationData(typ, raw) }})
	}
	return outbox.NewRegistry("contest-notification-v1", mappings)
}

func (p *Publisher) Registration(ctx context.Context, tx *sql.Tx, v domain.RegistrationPublication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p == nil || p.newID == nil || p.store == nil || tx == nil {
		return application.ErrInvalid
	}
	id, err := p.newID()
	if err != nil {
		return application.ErrUnavailable
	}
	prepared, err := p.prepareRegistration(v, id)
	if err != nil {
		return err
	}
	return p.store.Enqueue(ctx, tx, prepared)
}
func (p *Publisher) Reminder(ctx context.Context, tx *sql.Tx, v domain.ReminderPublication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p == nil || p.store == nil || tx == nil {
		return application.ErrInvalid
	}
	prepared, err := p.prepareReminder(v)
	if err != nil {
		return err
	}
	return p.store.Enqueue(ctx, tx, prepared)
}
func (p *Publisher) Finalization(ctx context.Context, tx *sql.Tx, v domain.FinalizationPublication) error {
	s := v.State
	if !s.Finalized || s.Revision <= 0 || !domain.IsCanonicalUUID(s.RatingInputID) {
		return application.ErrInvalid
	}
	prepared, err := p.prepare("astracode.contest.standings-finalized.v1", v.ContestID, s.FactID, s.PublicationID, s.FinalizedAt, map[string]string{"contest_id": v.ContestID, "standings_revision": strconv.FormatInt(s.Revision, 10), "rating_input_id": s.RatingInputID})
	if err != nil {
		return err
	}
	return p.store.Enqueue(ctx, tx, prepared)
}

// RatingCompletion emits the existing combined fact only inside the transaction
// committing the complete normal rating application and immutable user history.
func (p *Publisher) RatingCompletion(ctx context.Context, tx *sql.Tx, v domain.RatingApplication) error {
	if tx == nil || v.StandingsRevision <= 0 || !domain.IsCanonicalUUID(v.ID) || !domain.IsCanonicalUUID(v.RatingInputID) {
		return application.ErrInvalid
	}
	prepared, err := p.prepare("astracode.contest.finished.v1", v.ContestID, v.FactID, v.PublicationID, v.AppliedAt, map[string]string{"contest_id": v.ContestID, "standings_revision": strconv.FormatInt(v.StandingsRevision, 10), "rating_application_id": v.ID, "rating_input_id": v.RatingInputID})
	if err != nil {
		return err
	}
	return p.store.Enqueue(ctx, tx, prepared)
}
func (p *Publisher) prepareRegistration(v domain.RegistrationPublication, id string) (outbox.Prepared, error) {
	return p.prepare(registeredType, v.ContestID, v.Registration.ID, id, v.OccurredAt, map[string]string{"contest_id": v.ContestID, "user_id": v.Registration.UserID})
}
func (p *Publisher) prepareReminder(v domain.ReminderPublication) (outbox.Prepared, error) {
	if !validPublicationTime(v.StartsAt) || !validPublicationTime(v.RemindAt) || !validPublicationTime(v.ExpiresAt) || !v.RemindAt.Equal(v.StartsAt.Add(-30*time.Minute)) || !v.ExpiresAt.Equal(v.StartsAt) || v.OccurredAt.Before(v.RemindAt) || !v.OccurredAt.Before(v.ExpiresAt) {
		return outbox.Prepared{}, application.ErrInvalid
	}
	r := v.Reminder
	return p.prepare(reminderType, r.ContestID, r.FactID, v.PublicationID, v.OccurredAt, map[string]string{"contest_id": r.ContestID, "user_id": r.UserID, "reminder_id": r.ID, "schedule_revision": strconv.FormatInt(r.Revision, 10), "starts_at": v.StartsAt.UTC().Format(time.RFC3339Nano), "remind_at": v.RemindAt.UTC().Format(time.RFC3339Nano), "expires_at": v.ExpiresAt.UTC().Format(time.RFC3339Nano)})
}
func validPublicationTime(v time.Time) bool {
	utc := v.UTC()
	return !utc.IsZero() && utc.Year() >= 1 && utc.Year() <= 9999
}
func (p *Publisher) prepare(typ, contestID, factID, publicationID string, at time.Time, data map[string]string) (outbox.Prepared, error) {
	if p == nil || p.registry == nil || !validPublicationTime(at) || !domain.IsCanonicalUUID(contestID) || !domain.IsCanonicalUUID(factID) || !domain.IsCanonicalUUID(publicationID) {
		return outbox.Prepared{}, application.ErrInvalid
	}
	// No request provenance is supplied by the owning port. Never invent correlation.
	payload, err := json.Marshal(struct {
		Specversion string            `json:"specversion"`
		ID          string            `json:"id"`
		Source      string            `json:"source"`
		Type        string            `json:"type"`
		Subject     string            `json:"subject"`
		Time        string            `json:"time"`
		ContentType string            `json:"datacontenttype"`
		Data        map[string]string `json:"data"`
	}{"1.0", factID, publicationSource, typ, contestID, at.UTC().Format(time.RFC3339Nano), "application/json", data})
	if err != nil {
		return outbox.Prepared{}, application.ErrInvalid
	}
	return p.registry.Prepare(outbox.Fact{ID: factID, EventID: factID, Producer: "contest", Kind: "contest", AggregateKey: contestID, Source: publicationSource, Time: at}, []outbox.Input{{ID: publicationID, Type: typ, Destination: publicationTopic, Key: contestID, Lane: publicationLane, Payload: payload}})
}

// Validate every permanent payload row, including currently dormant transitions.
// Producers reject undeclared fields; semantic version evolution is reviewed.
func validatePublicationData(typ string, raw json.RawMessage) error {
	var d map[string]string
	if json.Unmarshal(raw, &d) != nil || d == nil {
		return outbox.ErrInvalid
	}
	fields := []string{"contest_id"}
	switch typ {
	case registeredType:
		fields = append(fields, "user_id")
	case reminderType:
		fields = append(fields, "user_id", "reminder_id", "schedule_revision", "starts_at", "remind_at", "expires_at")
	case "astracode.contest.finished.v1":
		fields = append(fields, "standings_revision", "rating_application_id", "rating_input_id")
	case "astracode.contest.standings-finalized.v1":
		fields = append(fields, "standings_revision", "rating_input_id")
	default:
		return outbox.ErrInvalid
	}
	if len(d) != len(fields) {
		return outbox.ErrInvalid
	}
	for _, k := range fields {
		v, ok := d[k]
		if !ok {
			return outbox.ErrInvalid
		}
		switch {
		case strings.HasSuffix(k, "_revision"):
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n <= 0 || strconv.FormatInt(n, 10) != v {
				return outbox.ErrInvalid
			}
		case strings.HasSuffix(k, "_at"):
			at, err := time.Parse(time.RFC3339Nano, v)
			if err != nil || !strings.HasSuffix(v, "Z") || !validPublicationTime(at) {
				return outbox.ErrInvalid
			}
		default:
			if !domain.IsCanonicalUUID(v) {
				return outbox.ErrInvalid
			}
		}
	}
	if typ == reminderType {
		start, _ := time.Parse(time.RFC3339Nano, d["starts_at"])
		remind, _ := time.Parse(time.RFC3339Nano, d["remind_at"])
		if d["expires_at"] != d["starts_at"] || !remind.Equal(start.Add(-30*time.Minute)) {
			return outbox.ErrInvalid
		}
	}
	return nil
}

// Retain the existing source-test seam.
func publicationRegistry() (*outbox.Registry, error) { return PublicationRegistry() }
