package outbox

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	shared "go-judge-system/pkg/outbox"
	"go-judge-system/services/problem/internal/application/port/outbound"
)

const exampleUUID = "11111111-1111-4111-8111-111111111111"
const eventUUID = "22222222-2222-4222-8222-222222222222"
const publicationUUID = "33333333-3333-4333-8333-333333333333"

func example(typ string) outbound.ReviewPublication {
	return outbound.ReviewPublication{OccurrenceID: exampleUUID, ReviewID: exampleUUID, ContentID: exampleUUID, UserID: exampleUUID, Kind: "problem", Subject: "9223372036854775807", Type: typ, OccurredAt: time.Date(2026, 12, 10, 9, 0, 0, 123456789, time.UTC), Origin: "unknown"}
}
func TestModerationProducerAllMappingsExactKeys(t *testing.T) {
	registry, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	if registry.Version() != RegistryVersion {
		t.Fatal(registry.Version())
	}
	for _, kind := range []string{"problem", "quiz"} {
		for _, typ := range []string{Submitted, PrecheckCompleted, Pending, Decided} {
			t.Run(kind+typ, func(t *testing.T) {
				item := example(typ)
				item.Kind = kind
				if kind == "quiz" {
					item.Subject = exampleUUID
				}
				if typ == PrecheckCompleted {
					item.Outcome = "system_error"
				}
				if typ == Decided {
					item.DecisionID = exampleUUID
					item.Decision = "rejected"
					item.ReasonCategory = "policy"
				}
				prepared, err := Prepare(item, eventUUID, publicationUUID)
				if err != nil {
					t.Fatal(err)
				}
				r := prepared.Records()[0]
				if r.Fact.AggregateKey != item.Subject || r.Input.Key != item.Subject || r.Input.Lane != Lane || r.Input.Destination != Topic || r.MappingVersion != RegistryVersion {
					t.Fatal(r)
				}
				if kind == "problem" && !strings.Contains(string(r.Input.Payload), `"content_id":9223372036854775807`) {
					t.Fatal(string(r.Input.Payload))
				}
				if len(r.Input.Payload) > 65536 {
					t.Fatal("oversize")
				}
				var event map[string]json.RawMessage
				if json.Unmarshal(r.Input.Payload, &event) != nil || len(event) != 8 {
					t.Fatal(string(r.Input.Payload))
				}
			})
		}
	}
}
func TestModerationProducerPairAndCorrelation(t *testing.T) {
	pass := example(PrecheckCompleted)
	pass.Outcome = "passed"
	pending := example(Pending)
	if ValidateBatch([]outbound.ReviewPublication{pass, pending}) != nil {
		t.Fatal("valid pair")
	}
	for _, items := range [][]outbound.ReviewPublication{{pass}, {pending}, {pending, pass}} {
		if ValidateBatch(items) == nil {
			t.Fatal("accepted incomplete/reversed pair")
		}
	}
	pending.UserID = eventUUID
	if ValidateBatch([]outbound.ReviewPublication{pass, pending}) == nil {
		t.Fatal("accepted mismatched pair")
	}
	item := example(Submitted)
	item.Origin = "request"
	item.OriginatingRequestID = exampleUUID
	prepared, err := Prepare(item, eventUUID, publicationUUID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(prepared.Records()[0].Input.Payload), `"correlationid":"`+exampleUUID+`"`) {
		t.Fatal("missing originating identity")
	}
	item.Origin = "scheduled"
	if _, err = Prepare(item, eventUUID, publicationUUID); err == nil {
		t.Fatal("scheduled request correlation")
	}
}
func TestModerationProducerRejectsMalformedPrivacyAndNumericFields(t *testing.T) {
	mutations := []func(*outbound.ReviewPublication){
		func(x *outbound.ReviewPublication) { x.Subject = "9223372036854775808" },
		func(x *outbound.ReviewPublication) { x.Subject = "1e3" },
		func(x *outbound.ReviewPublication) { x.Subject = "01" },
		func(x *outbound.ReviewPublication) { x.Kind = "system-design" },
		func(x *outbound.ReviewPublication) { x.UserID = "00000000-0000-0000-0000-000000000000" },
		func(x *outbound.ReviewPublication) { x.OccurrenceID = "bad" },
		func(x *outbound.ReviewPublication) { x.Origin = "bad" },
		func(x *outbound.ReviewPublication) { x.Outcome = "private diagnostics" },
	}
	for i, mutate := range mutations {
		item := example(Submitted)
		mutate(&item)
		if ValidateBatch([]outbound.ReviewPublication{item}) == nil {
			t.Fatalf("mutation %d", i)
		}
	}
	invalid := []string{
		`{"user_id":"` + exampleUUID + `","review_id":"` + exampleUUID + `","content_kind":"problem","content_id":1,"comment":"private"}`,
		`{"user_id":"` + exampleUUID + `","user_id":"` + exampleUUID + `","review_id":"` + exampleUUID + `","content_kind":"problem","content_id":1}`,
	}
	for _, raw := range invalid {
		if validateData([]byte(raw), "problem", Submitted) == nil {
			t.Fatal("privacy/duplicate fields accepted")
		}
	}
	item := example(Decided)
	item.Decision = "rejected"
	item.DecisionID = exampleUUID
	if _, err := Prepare(item, eventUUID, publicationUUID); err == nil {
		t.Fatal("missing controlled rejection reason")
	}
}
func TestModerationProducerRegistryRetainsSharedSizeBoundary(t *testing.T) {
	registry, _ := Registry()
	item := example(Submitted)
	prepared, _ := Prepare(item, eventUUID, publicationUUID)
	r := prepared.Records()[0]
	r.Input.Payload = append(r.Input.Payload, []byte(strings.Repeat(" ", 65537))...)
	if _, err := registry.Prepare(r.Fact, []shared.Input{r.Input}); err == nil {
		t.Fatal("oversize accepted")
	}
}
