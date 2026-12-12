package postgres

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"testing"
	"time"
)

// Seed helpers adopted verbatim from Inbox 19a5ad50; no additional live test.
func seedRecipientState(ctx context.Context, t *testing.T, pool *pgxpool.Pool, userID uuid.UUID, version int64) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO recipient_state(recipient_id,version) VALUES($1,$2)`, userID.String(), version); err != nil {
		t.Fatalf("seed recipient_state: %v", err)
	}
}

func seedModerationItemTx(ctx context.Context, t *testing.T, tx pgx.Tx, userID, inboxID uuid.UUID, createdAt time.Time, subject string, readAt *time.Time) {
	t.Helper()

	eventID := uuid.New()
	if _, err := tx.Exec(ctx, `INSERT INTO event_receipts(source,event_id,event_type,subject,known_digest,occurred_at,received_at) VALUES('astracode/problem-service',$1,'astracode.problem.moderation-decided.v1',$2,$3,$4,$4)`, eventID.String(), subject, make([]byte, 32), createdAt); err != nil {
		t.Fatalf("seed event_receipts: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO effect_receipts(source,event_id,recipient_id,effect_kind,target_id) VALUES('astracode/problem-service',$1,$2,'in_app',$3)`, eventID.String(), userID.String(), inboxID.String()); err != nil {
		t.Fatalf("seed effect_receipts: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,read_at,source,event_id,fact_recipient,effect_kind,content_kind,content_id,review_id,decision_id,reason_category) VALUES($1,$2,'moderation_rejected',$3,$4,$4,$5,'astracode/problem-service',$6,$2,'in_app','problem',$7,$8,$9,'quality')`, inboxID.String(), userID.String(), fmt.Sprintf("fact:%s:%s", eventID.String(), inboxID.String()), createdAt, readAt, eventID.String(), subject, uuid.New().String(), uuid.New().String()); err != nil {
		t.Fatalf("seed moderation inbox_items: %v", err)
	}
}
