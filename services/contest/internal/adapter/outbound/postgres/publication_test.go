package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"go-judge-system/pkg/outbox"
	"go-judge-system/services/contest/internal/domain"
)

const pubContest = "11111111-1111-4111-8111-111111111111"
const pubUser = "22222222-2222-4222-8222-222222222222"
const pubFact = "33333333-3333-4333-8333-333333333333"
const pubID = "44444444-4444-4444-8444-444444444444"
const pubReminder = "55555555-5555-4555-8555-555555555555"

func publicationFixture(t *testing.T) (*Publisher, domain.ReminderPublication) {
	t.Helper()
	r, err := publicationRegistry()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2030, 1, 2, 9, 0, 0, 123456789, time.UTC)
	return &Publisher{registry: r}, domain.ReminderPublication{Reminder: domain.Reminder{ID: pubReminder, FactID: pubFact, ContestID: pubContest, Revision: 9223372036854775807, UserID: pubUser}, PublicationID: pubID, StartsAt: start, RemindAt: start.Add(-30 * time.Minute), ExpiresAt: start, OccurredAt: start.Add(-time.Minute)}
}
func TestPublicationExactImmutableReminder(t *testing.T) {
	p, v := publicationFixture(t)
	a, err := p.prepareReminder(v)
	if err != nil {
		t.Fatal(err)
	}
	b, err := p.prepareReminder(v)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.Records(), b.Records()) {
		t.Fatal("replay changed immutable publication")
	}
	rs := a.Records()
	if len(rs) != 1 {
		t.Fatal("incomplete publication set")
	}
	r := rs[0]
	if r.Fact.ID != pubFact || r.Fact.EventID != pubFact || r.Input.ID != pubID || r.Input.Key != pubContest || r.Input.Lane != publicationLane || r.Input.Destination != publicationTopic || r.MappingVersion != "contest-notification-v1" {
		t.Fatal("wrong identity or routing")
	}
	var e struct {
		Data map[string]string `json:"data"`
		Time string            `json:"time"`
	}
	if json.Unmarshal(r.Input.Payload, &e) != nil {
		t.Fatal("invalid envelope")
	}
	if e.Data["starts_at"] != "2030-01-02T09:00:00.123456789Z" || e.Data["schedule_revision"] != "9223372036854775807" || e.Data["expires_at"] != e.Data["starts_at"] || strings.Contains(string(r.Input.Payload), "correlationid") {
		t.Fatal("precision/correlation drift")
	}
	// Prepared snapshots cannot be modified through a caller's returned bytes.
	r.Input.Payload[0] = '!'
	if a.Records()[0].Input.Payload[0] != '{' {
		t.Fatal("mutable prepared bytes")
	}
}
func TestPublicationRegistrationIdentity(t *testing.T) {
	p, v := publicationFixture(t)
	a, err := p.prepareRegistration(domain.RegistrationPublication{ContestID: pubContest, Registration: domain.Registration{ID: pubFact, UserID: pubUser}, OccurredAt: v.OccurredAt}, pubID)
	if err != nil {
		t.Fatal(err)
	}
	r := a.Records()[0]
	if r.Fact.ID != pubFact || r.Fact.EventID != pubFact || r.Input.ID != pubID || r.Input.Type != registeredType {
		t.Fatal("wrong registration identity")
	}
	var e map[string]json.RawMessage
	if json.Unmarshal(r.Input.Payload, &e) != nil || len(e) != 8 {
		t.Fatal("unexpected envelope fields")
	}
}
func TestPublicationReminderRejectsInvalidBinding(t *testing.T) {
	p, v := publicationFixture(t)
	for name, mutate := range map[string]func(*domain.ReminderPublication){
		"cutoff": func(v *domain.ReminderPublication) { v.OccurredAt = v.StartsAt }, "late": func(v *domain.ReminderPublication) { v.OccurredAt = v.StartsAt.Add(time.Nanosecond) }, "early": func(v *domain.ReminderPublication) { v.OccurredAt = v.RemindAt.Add(-time.Nanosecond) }, "expiry": func(v *domain.ReminderPublication) { v.ExpiresAt = v.StartsAt.Add(time.Nanosecond) }, "trigger": func(v *domain.ReminderPublication) { v.RemindAt = v.RemindAt.Add(time.Nanosecond) }, "revision": func(v *domain.ReminderPublication) { v.Reminder.Revision = 0 }, "fact": func(v *domain.ReminderPublication) { v.Reminder.FactID = "" }, "publication": func(v *domain.ReminderPublication) { v.PublicationID = "" }, "recipient": func(v *domain.ReminderPublication) { v.Reminder.UserID = "" }, "year": func(v *domain.ReminderPublication) { v.OccurredAt = time.Time{} },
	} {
		t.Run(name, func(t *testing.T) {
			next := v
			mutate(&next)
			if _, err := p.prepareReminder(next); err == nil {
				t.Fatal("accepted invalid publication")
			}
		})
	}
	v.OccurredAt = v.RemindAt
	if _, err := p.prepareReminder(v); err != nil {
		t.Fatal("exclusive trigger rejected", err)
	}
}
func TestPublicationAllFourMappingsValidateSchemas(t *testing.T) {
	p, _ := publicationFixture(t)
	cases := map[string]string{
		registeredType:                             `{"contest_id":"` + pubContest + `","user_id":"` + pubUser + `"}`,
		"astracode.contest.finished.v1":            `{"contest_id":"` + pubContest + `","standings_revision":"9223372036854775807","rating_application_id":"` + pubID + `","rating_input_id":"` + pubFact + `"}`,
		"astracode.contest.standings-finalized.v1": `{"contest_id":"` + pubContest + `","standings_revision":"1","rating_input_id":"` + pubFact + `"}`,
	}
	for typ, raw := range cases {
		if err := validatePublicationData(typ, json.RawMessage(raw)); err != nil {
			t.Fatal(typ, err)
		}
		for _, bad := range []string{`{}`, `null`, `[]`, strings.Replace(raw, pubContest, "bad", 1), strings.Replace(raw, "}", `,"extra":"bad"}`, 1)} {
			if validatePublicationData(typ, json.RawMessage(bad)) == nil {
				t.Fatal("permissive validator", typ, bad)
			}
		}
	}
	if p.registry.Version() != "contest-notification-v1" {
		t.Fatal("mapping version")
	}
	// Pin metadata fingerprint including all four lifecycle rows, not only enabled writers.
	if got := p.registry.Fingerprint(); got != "c43c8f01192bf7117f3fc21af2c656504ebeef85c4a48e85753c54d440460379" {
		t.Fatal("mapping fingerprint drift", got)
	}
}
func TestPublicationWireSizeBoundary(t *testing.T) {
	p, v := publicationFixture(t)
	prepared, err := p.prepareReminder(v)
	if err != nil {
		t.Fatal(err)
	}
	r := prepared.Records()[0]
	for _, size := range []int{65536, 65537} {
		input := r.Input
		input.Payload = append(bytes.Clone(input.Payload), bytes.Repeat([]byte(" "), size-len(input.Payload))...)
		_, err := p.registry.Prepare(r.Fact, []outbox.Input{input})
		if (err == nil) != (size == 65536) {
			t.Fatalf("size %d: %v", size, err)
		}
	}
}
func TestPublicationRequiresOwningTransactionAndHonorsCancellation(t *testing.T) {
	p, v := publicationFixture(t)
	if err := p.Reminder(context.Background(), nil, v); err == nil {
		t.Fatal("nil transaction admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.Reminder(ctx, nil, v); err != context.Canceled {
		t.Fatal(err)
	}
	if _, err := NewPublisher(nil, func() (string, error) { return pubID, nil }); err == nil {
		t.Fatal("nil database admitted")
	}
}

func TestPublicationValidatesUTCYearAndPreservesNanoseconds(t *testing.T) {
	p, v := publicationFixture(t)
	// These offsets present an in-range local year around an out-of-range UTC instant.
	for name, at := range map[string]time.Time{
		"UTC year zero":         time.Date(1, 1, 1, 0, 30, 0, 123456789, time.FixedZone("east", 3600)),
		"UTC year ten thousand": time.Date(9999, 12, 31, 23, 30, 0, 123456789, time.FixedZone("west", -3600)),
	} {
		t.Run(name, func(t *testing.T) {
			if validPublicationTime(at) {
				t.Fatal("accepted out-of-range UTC instant")
			}
			_, err := p.prepareRegistration(domain.RegistrationPublication{ContestID: pubContest, Registration: domain.Registration{ID: pubFact, UserID: pubUser}, OccurredAt: at}, pubID)
			if err == nil {
				t.Fatal("serialized out-of-range UTC year")
			}
		})
	}
	// Valid UTC instants remain valid even when the same instant's local year is 0/10000.
	for name, at := range map[string]time.Time{
		"local year zero":         time.Date(1, 1, 1, 0, 30, 0, 123456789, time.UTC).In(time.FixedZone("west", -3600)),
		"local year ten thousand": time.Date(9999, 12, 31, 23, 30, 0, 123456789, time.UTC).In(time.FixedZone("east", 3600)),
	} {
		t.Run(name, func(t *testing.T) {
			prepared, err := p.prepareRegistration(domain.RegistrationPublication{ContestID: pubContest, Registration: domain.Registration{ID: pubFact, UserID: pubUser}, OccurredAt: at}, pubID)
			if err != nil {
				t.Fatal(err)
			}
			var envelope struct {
				Time string `json:"time"`
			}
			if json.Unmarshal(prepared.Records()[0].Input.Payload, &envelope) != nil || envelope.Time != at.UTC().Format(time.RFC3339Nano) {
				t.Fatal("UTC precision changed", envelope.Time)
			}
			if !strings.HasSuffix(envelope.Time, ".123456789Z") {
				t.Fatal("nanoseconds lost")
			}
		})
	}
	// The schedule timestamps use the same UTC-instant validation as the envelope.
	v.StartsAt = time.Date(1, 1, 1, 0, 30, 0, 123456789, time.FixedZone("east", 3600))
	v.RemindAt = v.StartsAt.Add(-30 * time.Minute)
	v.ExpiresAt = v.StartsAt
	v.OccurredAt = v.StartsAt.Add(-time.Minute)
	if _, err := p.prepareReminder(v); err == nil {
		t.Fatal("accepted out-of-range UTC reminder binding")
	}
}
