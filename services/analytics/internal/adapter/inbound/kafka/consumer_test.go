package kafka

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"go-judge-system/pkg/activityevent"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/analytics/internal/domain"
)

type recorder struct{ got []domain.Activity }

func (r *recorder) Observe(_ context.Context, a domain.Activity) error {
	r.got = append(r.got, a)
	return nil
}
func (*recorder) Report(context.Context, rbac.Role, string) (domain.Report, error) {
	panic("not a report")
}
func TestOwnerEventBindings(t *testing.T) {
	raw, err := os.ReadFile("../../../../../../docs/architecture/contracts/events/examples.json")
	if err != nil {
		t.Fatal(err)
	}
	var records []struct{ Event json.RawMessage }
	if err = json.Unmarshal(raw, &records); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	r := new(recorder)
	c := New(r)
	for _, record := range records {
		var e struct {
			Source, Subject, Type string
			Data                  struct {
				Submitted time.Time `json:"submitted_at"`
			}
		}
		if err = json.Unmarshal(record.Event, &e); err != nil {
			t.Fatal(err)
		}
		topic := map[string]string{"astracode/problem-service": "problem", "astracode/submission-service": "submission", "astracode/contest-service": "contest", "astracode/learning-service": "learning", "astracode/auth-service": "auth"}[e.Source]
		msg := sarama.ConsumerMessage{Topic: "astracode." + topic + ".events", Key: []byte(e.Subject), Value: record.Event}
		before := len(r.got)
		if err = c.apply(t.Context(), &msg); err != nil {
			t.Fatalf("%s: %v", e.Type, err)
		}
		if len(r.got) == before {
			continue
		}
		seen[e.Type] = true
		a := r.got[before]
		if e.Type == activityevent.JudgedType && !a.At.Equal(e.Data.Submitted) {
			t.Fatal("activity shifted to verdict time")
		}
		msg.Topic = "astracode.other.events"
		if c.apply(t.Context(), &msg) == nil {
			t.Fatal("wrong topic")
		}
		msg.Topic = "astracode." + topic + ".events"
		msg.Key = []byte("other")
		if c.apply(t.Context(), &msg) == nil {
			t.Fatal("wrong key")
		}
	}
	for _, kind := range []string{activityevent.JudgedType, activityevent.AnsweredType, activityevent.CompletedNode, activityevent.RegisteredContest, activityevent.CreatedAccount, activityevent.VerifiedAccount, activityevent.Entitlement} {
		if !seen[kind] {
			t.Fatal("missing activity", kind)
		}
	}
}
