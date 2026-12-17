package moderation_test

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
	"os"
	"sync"
	"testing"
)

func TestFoundationModerationProbe(t *testing.T) {
	decoder, err := base.NewDecoder(os.DirFS(testkit.EventAssets()))
	if err != nil {
		t.Fatal(err)
	}
	rec := testkit.EventRecord(t, "pre-check-completed")
	v := decoder.Decode(rec)
	if v.Category != "accepted" {
		t.Fatalf("category %s", v.Category)
	}
	tx := testkit.NewTransactions()
	d := entity.Disposition{Position: rec.Position, Category: "completed", Digest: v.Digest}
	e := []entity.Effect{{RecipientID: testkit.Actor().UserID, TargetID: uuid.New(), Channel: "in_app"}}
	tx.FailNext()
	if _, err = tx.ApplyFactOnce(context.Background(), *v.Fact, e, d); err == nil {
		t.Fatal("lost failure")
	}
	a, b, c := tx.Counts()
	if a+b+c != 0 {
		t.Fatal("partial transaction")
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e2 := tx.ApplyFactOnce(context.Background(), *v.Fact, e, d); e2 != nil {
				t.Error(e2)
			}
		}()
	}
	wg.Wait()
	a, b, c = tx.Counts()
	if a != 1 || b != 1 || c != 1 {
		t.Fatal("duplicate effects")
	}
}
