package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/outbox"
	shared "go-judge-system/pkg/outbox/postgres"
	"gorm.io/gorm"
)

// Called only after the existing disposable Submission fixture preflight. The
// parent installs the unchanged shared outbox fixture schema outside the test.
// This mapping is synthetic; it enables no business producer or Kafka sender.
func testSubmissionSharedOutboxSQL(t *testing.T, db *gorm.DB) {
	registry, err := outbox.NewRegistry("submission-bridge-fixture", []outbox.Mapping{{
		Producer: "submission", Kind: "bridge-fixture", Type: "bridge-fixture",
		Destination: "fixture.events", Lane: "fixture", Cohort: "fixture",
		KeyFormat: outbox.DecimalKey, Legacy: true,
		ValidateData: func(raw json.RawMessage) error {
			if !json.Valid(raw) {
				return outbox.ErrInvalid
			}
			return nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	primary, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	store, err := shared.New(primary, registry)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for i, fail := range []bool{false, true} {
		factID, publicationID, markerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
		key := strconv.Itoa(i + 1)
		payload := []byte(`{"synthetic":"retained original bytes"}`)
		prepared, err := registry.Prepare(outbox.Fact{ID: factID, Producer: "submission", Kind: "bridge-fixture", AggregateKey: key, Source: "legacy-fixture", Time: time.Now().UTC()}, []outbox.Input{{ID: publicationID, Type: "bridge-fixture", Destination: "fixture.events", Key: key, Lane: "fixture", Payload: payload}})
		if err != nil {
			t.Fatal(err)
		}
		err = NewTransactionManager(db).ExecuteInTx(ctx, func(txCtx context.Context) error {
			// Existing candidate row acts only as a transactional fixture marker.
			if err := getDB(txCtx, db).Exec(`INSERT INTO contest_submission_reconciliations(request_id,binding_digest) VALUES (?,?)`, markerID, strings.Repeat("a", 64)).Error; err != nil {
				return err
			}
			if err := EnqueueSubmissionPublication(txCtx, store, prepared); err != nil {
				return err
			}
			if fail {
				_ = EnqueueSubmissionPublication(txCtx, store, outbox.Prepared{})
			}
			return nil
		})
		if fail && !errors.Is(err, outbox.ErrInvalid) || !fail && err != nil {
			t.Fatalf("publication transaction error: %v", err)
		}
		var markers, facts, publications int
		if err := primary.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM contest_submission_reconciliations WHERE request_id=$1),
 (SELECT count(*) FROM outbox_facts WHERE id=$2),
 (SELECT count(*) FROM outbox_publications WHERE id=$3)`, markerID, factID, publicationID).Scan(&markers, &facts, &publications); err != nil {
			t.Fatal(err)
		}
		want := 1
		if fail {
			want = 0
		}
		if markers != want || facts != want || publications != want {
			t.Fatal("business marker and publication did not commit or roll back together")
		}
		if !fail {
			var saved []byte
			if err := primary.QueryRowContext(ctx, `SELECT payload FROM outbox_publications WHERE id=$1`, publicationID).Scan(&saved); err != nil || string(saved) != string(payload) {
				t.Fatal("original publication bytes changed")
			}
		}
	}
}
