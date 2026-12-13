package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-judge-system/services/notification/internal/adapter/inbound/kafka"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/application/usecase/moderation"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

func TestModerationSQLAtomicity(t *testing.T) {
	ctx, pool := invariantPool(t, false)
	decoder := moderationFixtureDecoder(t)
	store := NewModerationStore(pool)
	t.Run("concurrent_duplicates", func(t *testing.T) {
		rec, recipient := moderationFixtureRecord(t, "moderation-quiz-rejected", 6101, nil)
		fact, effects, d := moderationFixturePlan(t, decoder, rec)
		const copies = 20
		var workers sync.WaitGroup
		start := make(chan struct{})
		type outcome struct {
			result entity.CommitResult
			err    error
		}
		commits := make(chan outcome, copies)
		for i := range copies {
			workers.Go(func() {
				disposition := d
				disposition.Position.Offset = int64(i)
				<-start
				result, err := store.ApplyFactOnce(ctx, fact, effects, disposition)
				commits <- outcome{result, err}
			})
		}
		close(start)
		workers.Wait()
		close(commits)
		var inserted int
		for commit := range commits {
			if commit.err != nil {
				t.Fatalf("duplicate transaction: %v", commit.err)
			}
			if !commit.result.Existing {
				inserted++
			}
		}
		if inserted != 1 {
			t.Fatalf("new receipts = %d, want 1", inserted)
		}
		requireModerationFixtureRows(t, ctx, pool, fact, recipient, rec.Position, moderationFixtureRows{1, 1, 1, 1, copies})
		if got := moderationFixtureCategories(t, ctx, pool, rec.Position); len(got) != copies {
			t.Fatalf("completed positions = %d, want %d", len(got), copies)
		} else {
			for _, category := range got {
				if category != "completed" {
					t.Fatal("an accepted duplicate recorded a different disposition")
				}
			}
		}
		var target, inbox uuid.UUID
		err := pool.QueryRow(ctx, `SELECT e.target_id, i.id
			FROM effect_receipts e JOIN inbox_items i ON i.id=e.target_id
			WHERE e.source=$1 AND e.event_id=$2 AND i.recipient_id=$3`, fact.Source, fact.ID.String(), recipient.String()).Scan(&target, &inbox)
		if err != nil || target != effects[0].TargetID || inbox != target {
			t.Fatalf("committed effect and inbox do not match the planned target: %v", err)
		}
	})

	t.Run("writer_failure_then_redelivery", func(t *testing.T) {
		rec, recipient := moderationFixtureRecord(t, "moderation-quiz-rejected", 6102, nil)
		fact, effects, d := moderationFixturePlan(t, decoder, rec)
		invalid := effects[0]
		invalid.Reference.ReasonCategory = "b06_invalid_category"
		if _, err := store.ApplyFactOnce(ctx, fact, []entity.Effect{invalid}, d); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("writer failure = %v", err)
		}
		requireModerationFixtureRows(t, ctx, pool, fact, recipient, rec.Position, moderationFixtureRows{})
		if result, err := store.ApplyFactOnce(ctx, fact, effects, d); err != nil || result.Existing {
			t.Fatalf("redelivery after writer rollback = %+v, %v", result, err)
		}
		requireModerationFixtureRows(t, ctx, pool, fact, recipient, rec.Position, moderationFixtureRows{1, 1, 1, 1, 1})
	})

	t.Run("deferred_commit_failure_then_redelivery", func(t *testing.T) {
		rec, recipient := moderationFixtureRecord(t, "moderation-quiz-rejected", 6103, nil)
		fact, effects, d := moderationFixturePlan(t, decoder, rec)
		writer := moderationEffectWriter{fact: fact, createdAt: d.SeenAt}
		// A second receipt with no target exercises the deferred constraint after
		// the real writer has inserted the notice and incremented the version.
		wrote := false
		invalid := Store{Pool: pool, Writer: moderationFixtureWriter(func(ctx context.Context, tx pgx.Tx, effect entity.Effect) error {
			if err := writer.WriteSQL(ctx, tx, effect); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO effect_receipts(source,event_id,recipient_id,effect_kind,target_id)
				VALUES($1,$2,$3,'in_app',$4)`, fact.Source, fact.ID.String(), uuid.NewString(), uuid.NewString()); err != nil {
				return err
			}
			wrote = true
			return nil
		})}
		if _, err := invalid.ApplyFactOnce(ctx, fact, effects, d); !wrote || !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("deferred commit failure = %v, writer completed = %v", err, wrote)
		}
		requireModerationFixtureRows(t, ctx, pool, fact, recipient, rec.Position, moderationFixtureRows{})
		if result, err := store.ApplyFactOnce(ctx, fact, effects, d); err != nil || result.Existing {
			t.Fatalf("redelivery after commit rollback = %+v, %v", result, err)
		}
		requireModerationFixtureRows(t, ctx, pool, fact, recipient, rec.Position, moderationFixtureRows{1, 1, 1, 1, 1})
	})

	t.Run("transport_position_conflict_rolls_back_effect", func(t *testing.T) {
		rec, recipient := moderationFixtureRecord(t, "moderation-quiz-rejected", 6104, nil)
		fact, effects, d := moderationFixturePlan(t, decoder, rec)
		prior := d
		prior.Category = "unsupported"
		prior.Digest = sha256.Sum256([]byte("different synthetic broker bytes"))
		if err := store.RecordDisposition(ctx, prior); err != nil {
			t.Fatalf("seed transport position: %v", err)
		}
		if _, err := store.ApplyFactOnce(ctx, fact, effects, d); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("transport position conflict = %v", err)
		}
		requireModerationFixtureRows(t, ctx, pool, fact, recipient, d.Position, moderationFixtureRows{0, 0, 0, 0, 1})
		var category string
		var fingerprint []byte
		err := pool.QueryRow(ctx, `SELECT category, value_digest FROM transport_dispositions
			WHERE topic=$1 AND partition=$2 AND offset_value=$3`,
			prior.Position.Topic, prior.Position.Partition, prior.Position.Offset).Scan(&category, &fingerprint)
		if err != nil || category != prior.Category || !bytes.Equal(fingerprint, prior.Digest[:]) {
			t.Fatal("conflict changed the earlier disposition")
		}
		// A valid copy at its own position can still commit the rolled-back fact.
		d.Position.Offset++
		if result, err := store.ApplyFactOnce(ctx, fact, effects, d); err != nil || result.Existing {
			t.Fatalf("delivery at an unoccupied position = %+v, %v", result, err)
		}
		requireModerationFixtureRows(t, ctx, pool, fact, recipient, d.Position, moderationFixtureRows{1, 1, 1, 1, 2})
	})
}

func TestModerationSQLReplayAndConflict(t *testing.T) {
	ctx, pool := invariantPool(t, false)
	decoder := moderationFixtureDecoder(t)
	consumer := kafka.NewModerationConsumer(decoder, NewModerationStore(pool), testkit.NewClock(moderationFixtureTime))

	selected, recipient := moderationFixtureRecord(t, "moderation-quiz-rejected", 6201, nil)
	selected.Offset = 9
	fact, effects, _ := moderationFixturePlan(t, decoder, selected)
	unsupported := moderationFixtureChange(t, selected, map[string]string{"type": "astracode.problem.moderation-decided.v2"}, nil)
	malformed := moderationFixtureChange(t, selected, nil, map[string]string{"reason_category": "invalid"})
	routed := selected
	routed.Key = "wrong-fixture-subject"
	unselected := testkit.EventRecord(t, "content-submitted")
	unselected.Partition = selected.Partition
	prefix := []base.Record{unsupported, malformed, routed, unselected}
	for i := range prefix {
		prefix[i].Offset = int64(2*i + 1)
	}
	priorSession := &moderationFixtureSession{ctx: ctx, generation: 1}
	if err := consumeModerationFixture(consumer, priorSession, prefix...); err != nil {
		t.Fatalf("disposition prefix: %v", err)
	}
	requireModerationFixtureRows(t, ctx, pool, fact, recipient, selected.Position, moderationFixtureRows{0, 0, 0, 0, 4})

	conflict := moderationFixtureChange(t, selected, nil, map[string]string{"reason_category": "policy"})
	conflict.Offset = 11
	later, laterRecipient := moderationFixtureRecord(t, "pre-check-quiz-failed", selected.Partition, nil)
	later.Offset = 13
	laterFact, _, _ := moderationFixturePlan(t, decoder, later)
	session := &moderationFixtureSession{ctx: ctx, generation: 2}
	if err := consumeModerationFixture(consumer, session, selected, conflict, later); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("known-field conflict = %v", err)
	}
	if !slices.Equal(session.marks, []int64{10}) {
		t.Fatalf("offsets after conflict = %v, want [10]", session.marks)
	}
	if got := moderationFixtureCategories(t, ctx, pool, selected.Position); !slices.Equal(got,
		[]string{"unsupported", "malformed", "routing_mismatch", "unselected", "completed"}) {
		t.Fatalf("durable disposition categories = %v", got)
	}
	requireModerationFixtureRows(t, ctx, pool, fact, recipient, selected.Position, moderationFixtureRows{1, 1, 1, 1, 5})
	requireModerationFixtureRows(t, ctx, pool, laterFact, laterRecipient, selected.Position, moderationFixtureRows{0, 0, 0, 0, 5})

	replay := &moderationFixtureSession{ctx: ctx, generation: 3}
	if err := consumeModerationFixture(consumer, replay, selected, conflict); !errors.Is(err, domain.ErrConflict) ||
		!slices.Equal(replay.marks, []int64{10}) {
		t.Fatalf("replay marks = %v, error = %v", replay.marks, err)
	}
	var storedDigest []byte
	var reason string
	err := pool.QueryRow(ctx, `SELECT e.known_digest, i.reason_category
		FROM event_receipts e JOIN inbox_items i ON i.source=e.source AND i.event_id=e.event_id
		WHERE e.source=$1 AND e.event_id=$2 AND i.id=$3`, fact.Source, fact.ID.String(), effects[0].TargetID.String()).Scan(&storedDigest, &reason)
	if err != nil || !bytes.Equal(storedDigest, fact.Digest[:]) || reason != effects[0].Reference.ReasonCategory {
		t.Fatalf("original fact or controlled reference changed after replay: %v", err)
	}
	requireModerationFixtureRows(t, ctx, pool, fact, recipient, selected.Position, moderationFixtureRows{1, 1, 1, 1, 5})

	noEffect, noEffectRecipient := moderationFixtureRecord(t, "pre-check-completed", 6202, map[string]string{"outcome": "system_error"})
	emptyFact, plan, _ := moderationFixturePlan(t, decoder, noEffect)
	if len(plan) != 0 {
		t.Fatal("system error proposed an author effect")
	}
	if err := consumeModerationFixture(consumer, &moderationFixtureSession{ctx: ctx, generation: 4}, noEffect); err != nil {
		t.Fatalf("empty selected plan: %v", err)
	}
	requireModerationFixtureRows(t, ctx, pool, emptyFact, noEffectRecipient, noEffect.Position, moderationFixtureRows{1, 0, 0, 0, 1})
}

func TestModerationSQLPrivacy(t *testing.T) {
	ctx, pool := invariantPool(t, false)
	decoder := moderationFixtureDecoder(t)
	consumer := kafka.NewModerationConsumer(decoder, NewModerationStore(pool), testkit.NewClock(moderationFixtureTime))
	markers := map[string]string{
		"comment":         "fixture_private_comment_b06",
		"diagnostic":      "fixture_private_diagnostic_b06",
		"address":         "fixture_private_address_b06",
		"premium_content": "fixture_private_premium_content_b06",
	}
	rec, recipient := moderationFixtureRecord(t, "moderation-quiz-rejected", 6301, markers)
	fact, effects, d := moderationFixturePlan(t, decoder, rec)
	malformed := moderationFixtureChange(t, rec, nil, map[string]string{"reason_category": "invalid"})
	malformed.Offset = 1
	malformedDigest := decoder.Decode(malformed).Digest
	if err := consumeModerationFixture(consumer, &moderationFixtureSession{ctx: ctx, generation: 1}, rec, malformed); err != nil {
		t.Fatalf("privacy fixture claim: %v", err)
	}
	requireModerationFixtureRows(t, ctx, pool, fact, recipient, rec.Position, moderationFixtureRows{1, 1, 1, 1, 2})

	// Capture the whole stored row shape for this synthetic claim. Compare
	// fingerprints separately so raw input is never needed for troubleshooting.
	rows, err := pool.Query(ctx, `SELECT to_jsonb(e)::text FROM event_receipts e WHERE source=$1 AND event_id=$2
		UNION ALL SELECT to_jsonb(r)::text FROM effect_receipts r WHERE source=$1 AND event_id=$2
		UNION ALL SELECT to_jsonb(i)::text FROM inbox_items i WHERE source=$1 AND event_id=$2
		UNION ALL SELECT to_jsonb(d)::text FROM transport_dispositions d WHERE topic=$3 AND partition=$4
		UNION ALL SELECT to_jsonb(s)::text FROM recipient_state s WHERE recipient_id=$5`,
		fact.Source, fact.ID.String(), rec.Topic, rec.Partition, recipient.String())
	if err != nil {
		t.Fatal("cannot capture owning moderation rows")
	}
	defer rows.Close()
	var captured int
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			t.Fatal("cannot decode captured owning row")
		}
		for field, marker := range markers {
			if strings.Contains(row, marker) {
				t.Fatalf("storage retained synthetic %s", field)
			}
		}
		captured++
	}
	if rows.Err() != nil || captured != 6 {
		t.Fatalf("captured rows = %d, want 6", captured)
	}

	ref := effects[0].Reference
	var kind, subject, contentKind, reason string
	var review, decision uuid.UUID
	err = pool.QueryRow(ctx, `SELECT kind,content_id,content_kind,reason_category,review_id,decision_id
		FROM inbox_items WHERE id=$1`, effects[0].TargetID.String()).Scan(&kind, &subject, &contentKind, &reason, &review, &decision)
	if err != nil || kind != string(entity.ModerationRejected) || subject != ref.Subject || contentKind != ref.ContentKind ||
		reason != ref.ReasonCategory || review != ref.ReviewID || decision != ref.DecisionID {
		t.Fatal("stored controlled reference does not match plan")
	}
	for _, want := range []struct {
		offset   int64
		category string
		digest   [32]byte
	}{{rec.Offset, "completed", d.Digest}, {malformed.Offset, "malformed", malformedDigest}} {
		var category string
		var digest []byte
		err = pool.QueryRow(ctx, `SELECT category,value_digest FROM transport_dispositions
			WHERE topic=$1 AND partition=$2 AND offset_value=$3`, rec.Topic, rec.Partition, want.offset).Scan(&category, &digest)
		if err != nil || category != want.category || !bytes.Equal(digest, want.digest[:]) {
			t.Fatal("transport disposition did not retain the expected sanitized category and fingerprint")
		}
	}
	var role string
	var overwriteFact, overwriteReason, deleteReceipt bool
	err = pool.QueryRow(ctx, `SELECT current_user,
		has_column_privilege(current_user,'event_receipts','known_digest','UPDATE'),
		has_column_privilege(current_user,'inbox_items','reason_category','UPDATE'),
		has_table_privilege(current_user,'event_receipts','DELETE')`).Scan(&role, &overwriteFact, &overwriteReason, &deleteReceipt)
	if err != nil || role != "notification_app" || overwriteFact || overwriteReason || deleteReceipt {
		t.Fatal("fixture runtime role could rewrite protected moderation evidence")
	}
}

func TestModerationFixtureRecordsDecode(t *testing.T) {
	decoder := moderationFixtureDecoder(t)
	record, recipient := moderationFixtureRecord(t, "moderation-quiz-rejected", 1, map[string]string{"comment": "fixture_private_comment_b06"})
	fact, effects, _ := moderationFixturePlan(t, decoder, record)
	if len(effects) != 1 || effects[0].RecipientID != recipient || effects[0].Kind != entity.ModerationRejected {
		t.Fatal("fixture mutation changed the rejected quiz plan")
	}
	conflict := moderationFixtureChange(t, record, nil, map[string]string{"reason_category": "policy"})
	changed, plan, _ := moderationFixturePlan(t, decoder, conflict)
	if changed.ID != fact.ID || changed.Digest == fact.Digest || !slices.EqualFunc(plan, effects, func(a, b entity.Effect) bool {
		return a.TargetID == b.TargetID
	}) {
		t.Fatal("conflict fixture must use the same fact and target with different known evidence")
	}
	unsupported := moderationFixtureChange(t, record, map[string]string{"type": "astracode.problem.moderation-decided.v2"}, nil)
	malformed := moderationFixtureChange(t, record, nil, map[string]string{"reason_category": "invalid"})
	mismatch := record
	mismatch.Key = "wrong-fixture-subject"
	for _, want := range []struct {
		record   base.Record
		category string
	}{{unsupported, "unsupported"}, {malformed, "malformed"}, {mismatch, "routing_mismatch"}} {
		if got := decoder.Decode(want.record); got.Category != want.category || got.Fact != nil {
			t.Fatalf("fixture classification = %s, want %s", got.Category, want.category)
		}
	}
}

var moderationFixtureTime = time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC)

func moderationFixtureDecoder(t *testing.T) *base.Decoder {
	t.Helper()
	decoder, err := base.NewDecoder(os.DirFS(testkit.EventAssets()))
	if err != nil {
		t.Fatal(err)
	}
	return decoder
}

func moderationFixtureRecord(t *testing.T, sample string, partition int32, data map[string]string) (base.Record, uuid.UUID) {
	t.Helper()
	recipient := uuid.New()
	fields := make(map[string]string, len(data)+1)
	for key, value := range data {
		fields[key] = value
	}
	fields["user_id"] = recipient.String()
	rec := moderationFixtureChange(t, testkit.EventRecord(t, sample), map[string]string{"id": uuid.NewString()}, fields)
	rec.Partition = partition
	return rec, recipient
}

func moderationFixtureChange(t *testing.T, rec base.Record, envelope, fields map[string]string) base.Record {
	t.Helper()
	var event map[string]json.RawMessage
	if err := json.Unmarshal(rec.Value, &event); err != nil {
		t.Fatal("invalid event asset")
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(event["data"], &data); err != nil {
		t.Fatal("invalid event data asset")
	}
	for key, value := range fields {
		data[key] = moderationFixtureJSON(t, value)
	}
	for key, value := range envelope {
		event[key] = moderationFixtureJSON(t, value)
	}
	event["data"] = moderationFixtureJSON(t, data)
	rec.Value = moderationFixtureJSON(t, event)
	return rec
}

func moderationFixtureJSON(t *testing.T, value any) []byte {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal("cannot serialize synthetic event")
	}
	return b
}

func moderationFixturePlan(t *testing.T, decoder *base.Decoder, rec base.Record) (entity.Fact, []entity.Effect, entity.Disposition) {
	t.Helper()
	decoded := decoder.Decode(rec)
	if decoded.Fact == nil {
		t.Fatalf("fixture event was not accepted: %s", decoded.Category)
	}
	effects, selected := moderation.PlanAuthorOutcome(*decoded.Fact, decoded.Data)
	if !selected {
		t.Fatal("fixture event was not selected by moderation")
	}
	return *decoded.Fact, effects, entity.Disposition{
		Position: rec.Position, Category: "completed", Digest: decoded.Digest, SeenAt: moderationFixtureTime,
	}
}

type moderationFixtureRows struct {
	facts, effects, inbox, version, dispositions int64
}

func requireModerationFixtureRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fact entity.Fact, recipient uuid.UUID, pos entity.Position, want moderationFixtureRows) {
	t.Helper()
	var got moderationFixtureRows
	err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM event_receipts WHERE source=$1 AND event_id=$2),
		(SELECT count(*) FROM effect_receipts WHERE source=$1 AND event_id=$2),
		(SELECT count(*) FROM inbox_items WHERE source=$1 AND event_id=$2),
		COALESCE((SELECT version FROM recipient_state WHERE recipient_id=$3),0),
		(SELECT count(*) FROM transport_dispositions WHERE topic=$4 AND partition=$5)`,
		fact.Source, fact.ID.String(), recipient.String(), pos.Topic, pos.Partition).
		Scan(&got.facts, &got.effects, &got.inbox, &got.version, &got.dispositions)
	if err != nil || got != want {
		t.Fatalf("moderation rows = %+v, want %+v, error = %v", got, want, err)
	}
	if want.version == 0 {
		var stateExists bool
		err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM recipient_state WHERE recipient_id=$1)`, recipient.String()).Scan(&stateExists)
		if err != nil || stateExists {
			t.Fatalf("empty or rolled-back transaction retained recipient state: %v", err)
		}
	}
}

func moderationFixtureCategories(t *testing.T, ctx context.Context, pool *pgxpool.Pool, pos entity.Position) []string {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT category FROM transport_dispositions
		WHERE topic=$1 AND partition=$2 ORDER BY offset_value`, pos.Topic, pos.Partition)
	if err != nil {
		t.Fatal(err)
	}
	categories, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return categories
}

type moderationFixtureWriter func(context.Context, pgx.Tx, entity.Effect) error

func (w moderationFixtureWriter) WriteSQL(ctx context.Context, tx pgx.Tx, effect entity.Effect) error {
	return w(ctx, tx, effect)
}

// This observer checks the consumer call boundary. Broker commits and rebalances
// require their own registered fixture.
type moderationFixtureSession struct {
	ctx        context.Context
	generation int32
	marks      []int64
}

func (s *moderationFixtureSession) Context() context.Context { return s.ctx }
func (s *moderationFixtureSession) GenerationID() int32      { return s.generation }
func (s *moderationFixtureSession) MarkOffset(_ string, _ int32, next int64, _ string) {
	s.marks = append(s.marks, next)
}

func consumeModerationFixture(c *kafka.ModerationConsumer, s *moderationFixtureSession, records ...base.Record) error {
	stream := make(chan base.Record, len(records))
	for _, record := range records {
		stream <- record
	}
	close(stream)
	return c.ConsumeClaim(s, records[0].Topic, records[0].Partition, stream)
}
