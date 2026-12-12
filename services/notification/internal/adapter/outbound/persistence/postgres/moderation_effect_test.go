package postgres

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

func TestModerationEffectWriterBindsOriginAndIncrementsVersion(t *testing.T) {
	writer, effect := moderationWriteFixture()
	for _, test := range []struct {
		kind             entity.Kind
		decision, reason any
	}{
		{entity.PrecheckFailed, nil, nil},
		{entity.ModerationApproved, effect.Reference.DecisionID.String(), nil},
		{entity.ModerationChangesRequested, effect.Reference.DecisionID.String(), nil},
		{entity.ModerationRejected, effect.Reference.DecisionID.String(), effect.Reference.ReasonCategory},
	} {
		t.Run(string(test.kind), func(t *testing.T) {
			effect := effect
			effect.Kind = test.kind
			tx := &moderationTx{recipientExists: true}
			if err := writer.WriteSQL(context.Background(), tx, effect); err != nil {
				t.Fatal(err)
			}
			if len(tx.calls) != 2 {
				t.Fatalf("got %d writes, want insert and version increment", len(tx.calls))
			}
			insert := tx.calls[0]
			if !strings.Contains(insert.sql, "INSERT INTO inbox_items") ||
				!strings.Contains(insert.sql, "source, event_id, fact_recipient, effect_kind") ||
				!strings.Contains(insert.sql, "VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $2,") {
				t.Fatal("inbox insert must bind the recipient and matching fact origin")
			}
			recipient := effect.RecipientID.String()
			want := []any{effect.TargetID.String(), recipient, string(test.kind), effect.LogicalKey,
				writer.fact.OccurredAt, writer.createdAt, writer.fact.Source, writer.fact.ID.String(), effect.Channel,
				effect.Reference.ContentKind, effect.Reference.Subject, effect.Reference.ReviewID.String(), test.decision, test.reason}
			if !reflect.DeepEqual(insert.args, want) {
				t.Fatal("inbox insert did not bind the target, fact and safe reference")
			}
			update := tx.calls[1]
			if update.sql != "UPDATE recipient_state SET version = version + 1 WHERE recipient_id = $1" ||
				!reflect.DeepEqual(update.args, []any{recipient}) {
				t.Fatal("recipient version must increment once after inserting its item")
			}
		})
	}
}

func TestModerationEffectWriterReturnsFailureToTransactionOwner(t *testing.T) {
	writer, effect := moderationWriteFixture()
	for _, test := range []struct {
		name    string
		tx      moderationTx
		wantErr error
		writes  int
	}{
		{"insert failed", moderationTx{failAt: 1}, domain.ErrUnavailable, 1},
		{"update failed", moderationTx{failAt: 2}, domain.ErrUnavailable, 2},
		{"recipient missing", moderationTx{}, domain.ErrConflict, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := writer.WriteSQL(context.Background(), &test.tx, effect); !errors.Is(err, test.wantErr) {
				t.Fatalf("got %v, want %v", err, test.wantErr)
			}
			if len(test.tx.calls) != test.writes {
				t.Fatalf("got %d writes, want %d", len(test.tx.calls), test.writes)
			}
		})
	}
}

func TestModerationEffectWriterRejectsWrongChannelKindOrSubject(t *testing.T) {
	writer, effect := moderationWriteFixture()
	for _, test := range []struct {
		channel string
		kind    entity.Kind
		subject string
	}{
		{string(entity.Email), effect.Kind, effect.Reference.Subject},
		{effect.Channel, entity.ModeratorDigest, effect.Reference.Subject},
		{effect.Channel, effect.Kind, "17"},
	} {
		invalid := effect
		invalid.Channel, invalid.Kind, invalid.Reference.Subject = test.channel, test.kind, test.subject
		tx := &moderationTx{}
		if err := writer.WriteSQL(context.Background(), tx, invalid); !errors.Is(err, domain.ErrConflict) || len(tx.calls) != 0 {
			t.Fatal("invalid moderation effect reached SQL")
		}
	}
}

type moderationWrite struct {
	sql  string
	args []any
}

type moderationTx struct {
	pgx.Tx          // Only Exec is supplied. A transaction lifecycle call fails the test.
	calls           []moderationWrite
	failAt          int
	recipientExists bool
}

func (tx *moderationTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	tx.calls = append(tx.calls, moderationWrite{sql: sql, args: args})
	if tx.failAt == len(tx.calls) {
		return pgconn.CommandTag{}, errors.New("synthetic database failure")
	}
	if len(tx.calls) == 1 {
		return pgconn.NewCommandTag("INSERT 0 1"), nil
	}
	if !tx.recipientExists {
		return pgconn.NewCommandTag("UPDATE 0"), nil
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func moderationWriteFixture() (moderationEffectWriter, entity.Effect) {
	fact := entity.Fact{
		Source:     "astracode/problem-service",
		ID:         uuid.MustParse("f7314b9f-95bb-4a5a-867c-000000000001"),
		Subject:    "9223372036854775807",
		OccurredAt: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC),
	}
	writer := moderationEffectWriter{fact: fact, createdAt: fact.OccurredAt.Add(time.Second)}
	return writer, entity.Effect{
		RecipientID: uuid.MustParse("f7314b9f-95bb-4a5a-867c-000000000002"),
		TargetID:    uuid.MustParse("f7314b9f-95bb-4a5a-867c-000000000003"),
		Channel:     string(entity.InApp),
		Kind:        entity.ModerationRejected,
		LogicalKey:  "moderation:synthetic",
		Reference: entity.Reference{
			ContentKind:    "problem",
			Subject:        fact.Subject,
			ReviewID:       uuid.MustParse("f7314b9f-95bb-4a5a-867c-000000000004"),
			DecisionID:     uuid.MustParse("f7314b9f-95bb-4a5a-867c-000000000005"),
			ReasonCategory: "quality",
		},
	}
}
