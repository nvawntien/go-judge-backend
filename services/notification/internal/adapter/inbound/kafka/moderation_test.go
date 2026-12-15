package kafka_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"go-judge-system/services/notification/internal/adapter/inbound/kafka"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

func TestModerationClaimMarksCommittedRecordsAcrossNumericGaps(t *testing.T) {
	tx := testkit.NewTransactions()
	session := newSession(context.Background(), 1)
	effectCalls := 0
	consumer := newConsumer(t, &transactions{
		EffectUnitOfWork: tx,
		apply: func(ctx context.Context, fact entity.Fact, effects []entity.Effect, d entity.Disposition) (entity.CommitResult, error) {
			if len(session.marks) != effectCalls || d.Category != "completed" {
				t.Fatal("offset marked before commit or wrong disposition")
			}
			effectCalls++
			return tx.ApplyFactOnce(ctx, fact, effects, d)
		},
	})
	failed := testkit.EventRecord(t, "pre-check-problem-failed")
	passed := testkit.EventRecord(t, "pre-check-completed")
	systemError := replaceValue(t, passed, `"passed"`, `"system_error"`)
	systemError = replaceValue(t, systemError, `"fa9b767f-be10-48e4-9640-000000000002"`, `"34d951e0-17a9-424a-a2cb-000000000006"`)
	failed.Offset, passed.Offset, systemError.Offset = 10, 14, 19
	if err := consume(consumer, session, failed, passed, systemError); err != nil {
		t.Fatal(err)
	}
	assertMarks(t, session, failed.Position, 11, 15, 20)
	assertCounts(t, tx, 3, 1, 3)
}

func TestModerationClaimLeavesConflictAndLaterRecordUnresolved(t *testing.T) {
	tx := testkit.NewTransactions()
	consumer := newConsumer(t, tx)
	original := testkit.EventRecord(t, "moderation-problem-rejected")
	conflict := replaceValue(t, original, `"quality"`, `"policy"`)
	later := testkit.EventRecord(t, "pre-check-problem-failed")
	original.Offset, conflict.Offset, later.Offset = 10, 14, 19
	session := newSession(context.Background(), 1)
	if err := consume(consumer, session, original, conflict, later); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("got %v, want unresolved conflict", err)
	}
	assertMarks(t, session, original.Position, 11)
	assertCounts(t, tx, 1, 1, 1)

	// A replay of the claim still recognizes the original fact and stops at the conflict.
	replay := newSession(context.Background(), 2)
	if err := consume(consumer, replay, original, conflict, later); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("got %v, want conflict again on redelivery", err)
	}
	assertMarks(t, replay, original.Position, 11)
	assertCounts(t, tx, 1, 1, 1)
}

func TestModerationClaimStopsOnTransactionFailure(t *testing.T) {
	for _, example := range []string{"pre-check-quiz-failed", "content-submitted"} {
		t.Run(example, func(t *testing.T) {
			tx := testkit.NewTransactions()
			tx.FailNext()
			session := newSession(context.Background(), 1)
			record := testkit.EventRecord(t, example)
			later := testkit.EventRecord(t, "moderation-problem-rejected")
			later.Offset = 2
			if err := consume(newConsumer(t, tx), session, record, later); !errors.Is(err, domain.ErrUnavailable) {
				t.Fatalf("got %v, want transaction failure", err)
			}
			assertMarks(t, session, record.Position)
			assertCounts(t, tx, 0, 0, 0)
		})
	}
}

func TestModerationClaimReplaysCommitWithoutOffset(t *testing.T) {
	for _, name := range []string{"cancelled generation", "lost commit response"} {
		t.Run(name, func(t *testing.T) {
			tx := testkit.NewTransactions()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			wantErr := error(domain.ErrUnavailable)
			if name == "cancelled generation" {
				wantErr = context.Canceled
			}
			session := newSession(ctx, 1)
			consumer := newConsumer(t, &transactions{
				EffectUnitOfWork: tx,
				apply: func(ctx context.Context, fact entity.Fact, effects []entity.Effect, d entity.Disposition) (entity.CommitResult, error) {
					result, err := tx.ApplyFactOnce(ctx, fact, effects, d)
					if err == nil && !result.Existing {
						if name == "cancelled generation" {
							cancel()
						} else {
							err = domain.ErrUnavailable
						}
					}
					return result, err
				},
			})
			record := testkit.EventRecord(t, "moderation-quiz-approved")
			if err := consume(consumer, session, record); !errors.Is(err, wantErr) {
				t.Fatalf("got %v, want %v", err, wantErr)
			}
			assertMarks(t, session, record.Position)
			assertCounts(t, tx, 1, 1, 1)

			newGeneration := newSession(context.Background(), 2)
			if err := consume(consumer, newGeneration, record); err != nil {
				t.Fatal(err)
			}
			assertMarks(t, newGeneration, record.Position, record.Offset+1)
			assertCounts(t, tx, 1, 1, 1)
		})
	}
}

func TestModerationClaimConcurrentDuplicates(t *testing.T) {
	tx := testkit.NewTransactions()
	consumer := newConsumer(t, tx)
	record := testkit.EventRecord(t, "moderation-quiz-rejected")
	var workers sync.WaitGroup
	for i := range 20 {
		workers.Go(func() {
			duplicate := record
			duplicate.Partition = int32(i)
			session := newSession(context.Background(), 1)
			if err := consume(consumer, session, duplicate); err != nil {
				t.Errorf("duplicate claim failed: %v", err)
			} else if len(session.marks) != 1 || session.marks[0].Offset != duplicate.Offset+1 {
				t.Error("committed duplicate was not acknowledged")
			}
		})
	}
	workers.Wait()
	assertCounts(t, tx, 1, 1, 20)
}

func TestModerationClaimSanitizedDispositionsAllowSelectedReplay(t *testing.T) {
	selected := testkit.EventRecord(t, "pre-check-quiz-failed")
	routingMismatch := selected
	routingMismatch.Key = "wrong-subject"
	for _, probe := range []struct {
		record   base.Record
		category string
	}{
		{replaceValue(t, selected, "pre-check-completed.v1", "pre-check-completed.v2"), "unsupported"},
		{replaceValue(t, selected, `"failed"`, `"invalid"`), "malformed"},
		{routingMismatch, "routing_mismatch"},
		{testkit.EventRecord(t, "content-submitted"), "unselected"},
		{testkit.EventRecord(t, "reminder-first"), "unselected"},
	} {
		t.Run(probe.category, func(t *testing.T) {
			tx := testkit.NewTransactions()
			consumer := newConsumer(t, &transactions{
				EffectUnitOfWork: tx,
				record: func(ctx context.Context, got entity.Disposition) error {
					want := entity.Disposition{
						Position: probe.record.Position,
						Digest:   sha256.Sum256(probe.record.Value),
						Category: probe.category,
						SeenAt:   testTime,
					}
					if got != want {
						t.Fatal("wrong sanitized disposition")
					}
					return tx.RecordDisposition(ctx, got)
				},
			})
			session := newSession(context.Background(), 1)
			if err := consume(consumer, session, probe.record); err != nil {
				t.Fatal(err)
			}
			assertMarks(t, session, probe.record.Position, probe.record.Offset+1)
			assertCounts(t, tx, 0, 0, 1)
			replay := selected
			replay.Offset = probe.record.Offset + 1
			newGeneration := newSession(context.Background(), 2)
			if err := consume(consumer, newGeneration, replay); err != nil {
				t.Fatal(err)
			}
			assertMarks(t, newGeneration, replay.Position, replay.Offset+1)
			assertCounts(t, tx, 1, 1, 2)
		})
	}
}

func TestModerationClaimPassesOnlyControlledEvidence(t *testing.T) {
	record := testkit.EventRecord(t, "moderation-quiz-rejected")
	record = replaceValue(t, record, `"reason_category"`, `"comment":"fixture_private_comment_b06",
		"diagnostic":"fixture_private_diagnostic_b06","address":"fixture_private_address_b06",
		"premium_content":"fixture_private_premium_b06","reason_category"`)
	invalid := replaceValue(t, record, `"quality"`, `"invalid"`)
	invalid.Offset = record.Offset + 1
	store := testkit.NewTransactions()
	var applied, rejected int
	assertPrivateMarkerAbsent := func(v any) {
		t.Helper()
		out, err := json.Marshal(v)
		if err != nil || bytes.Contains(out, []byte("fixture_private_")) {
			t.Fatal("storage port received private input")
		}
	}
	consumer := newConsumer(t, &transactions{
		EffectUnitOfWork: store,
		apply: func(ctx context.Context, fact entity.Fact, effects []entity.Effect, d entity.Disposition) (entity.CommitResult, error) {
			applied++
			assertPrivateMarkerAbsent(fact)
			assertPrivateMarkerAbsent(effects)
			assertPrivateMarkerAbsent(d)
			if len(effects) != 1 || effects[0].Kind != entity.ModerationRejected ||
				effects[0].Reference.ReasonCategory != "quality" || d.Digest != sha256.Sum256(record.Value) {
				t.Fatal("accepted record lost controlled reference or fingerprint")
			}
			return store.ApplyFactOnce(ctx, fact, effects, d)
		},
		record: func(ctx context.Context, d entity.Disposition) error {
			rejected++
			assertPrivateMarkerAbsent(d)
			if d.Category != "malformed" || d.Digest != sha256.Sum256(invalid.Value) {
				t.Fatal("invalid record lost sanitized category or fingerprint")
			}
			return store.RecordDisposition(ctx, d)
		},
	})
	session := newSession(t.Context(), 1)
	if err := consume(consumer, session, record, invalid); err != nil {
		t.Fatal(err)
	}
	if applied != 1 || rejected != 1 {
		t.Fatalf("accepted/disposition writes = %d/%d, want 1/1", applied, rejected)
	}
	assertMarks(t, session, record.Position, record.Offset+1, invalid.Offset+1)
	assertCounts(t, store, 1, 1, 2)
}

type transactions struct {
	outbound.EffectUnitOfWork
	apply  func(context.Context, entity.Fact, []entity.Effect, entity.Disposition) (entity.CommitResult, error)
	record func(context.Context, entity.Disposition) error
}

func (tx *transactions) ApplyFactOnce(ctx context.Context, fact entity.Fact, effects []entity.Effect, d entity.Disposition) (entity.CommitResult, error) {
	if tx.apply != nil {
		return tx.apply(ctx, fact, effects, d)
	}
	return tx.EffectUnitOfWork.ApplyFactOnce(ctx, fact, effects, d)
}

func (tx *transactions) RecordDisposition(ctx context.Context, d entity.Disposition) error {
	if tx.record != nil {
		return tx.record(ctx, d)
	}
	return tx.EffectUnitOfWork.RecordDisposition(ctx, d)
}

type brokerSession struct {
	ctx        context.Context
	generation int32
	marks      []entity.Position
}

func newSession(ctx context.Context, generation int32) *brokerSession {
	return &brokerSession{ctx: ctx, generation: generation}
}

func (s *brokerSession) Context() context.Context { return s.ctx }
func (s *brokerSession) GenerationID() int32      { return s.generation }
func (s *brokerSession) MarkOffset(topic string, partition int32, offset int64, _ string) {
	s.marks = append(s.marks, entity.Position{Topic: topic, Partition: partition, Offset: offset})
}

var testTime = time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)

func newConsumer(t *testing.T, tx outbound.EffectUnitOfWork) *kafka.ModerationConsumer {
	t.Helper()
	decoder, err := base.NewDecoder(os.DirFS(testkit.EventAssets()))
	if err != nil {
		t.Fatal(err)
	}
	return kafka.NewModerationConsumer(decoder, tx, testkit.NewClock(testTime))
}

func consume(consumer *kafka.ModerationConsumer, session *brokerSession, records ...base.Record) error {
	stream := make(chan base.Record, len(records))
	for _, record := range records {
		stream <- record
	}
	close(stream)
	return consumer.ConsumeClaim(session, records[0].Topic, records[0].Partition, stream)
}

func replaceValue(t *testing.T, record base.Record, old, new string) base.Record {
	t.Helper()
	if !bytes.Contains(record.Value, []byte(old)) {
		t.Fatal("accepted example field not found")
	}
	record.Value = bytes.Replace(record.Value, []byte(old), []byte(new), 1)
	return record
}

func assertMarks(t *testing.T, session *brokerSession, position entity.Position, offsets ...int64) {
	t.Helper()
	var want []entity.Position
	for _, offset := range offsets {
		position.Offset = offset
		want = append(want, position)
	}
	if !slices.Equal(session.marks, want) {
		t.Fatalf("marks = %v, want %v", session.marks, want)
	}
}

func assertCounts(t *testing.T, tx *testkit.MemoryTransactions, facts, effects, dispositions int) {
	t.Helper()
	f, e, d := tx.Counts()
	if f != facts || e != effects || d != dispositions {
		t.Fatalf("facts/effects/dispositions = %d/%d/%d, want %d/%d/%d", f, e, d, facts, effects, dispositions)
	}
}

func TestFollowClaimReplayAndPrivacy(t *testing.T) {
	record := testkit.EventRecord(t, "user-followed")
	tx := testkit.NewTransactions()
	for generation := int32(1); generation <= 2; generation++ {
		consumer := newConsumer(t, &transactions{
			EffectUnitOfWork: tx,
			apply: func(ctx context.Context, fact entity.Fact, effects []entity.Effect, d entity.Disposition) (entity.CommitResult, error) {
				if len(effects) != 1 || effects[0].Kind != entity.UserFollowed || effects[0].Reference != (entity.Reference{}) || effects[0].RecipientID.String() != record.Key || effects[0].Channel != "in_app" {
					t.Fatal("unexpected social effect")
				}
				return tx.ApplyFactOnce(ctx, fact, effects, d)
			},
		})
		consumer.IncludeFollow()
		session := newSession(context.Background(), generation)
		if err := consume(consumer, session, record); err != nil {
			t.Fatal(err)
		}
		assertMarks(t, session, record.Position, record.Offset+1)
		assertCounts(t, tx, 1, 1, 1)
	}
}
