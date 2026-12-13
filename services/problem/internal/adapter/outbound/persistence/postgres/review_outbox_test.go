package postgres

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	producer "go-judge-system/services/problem/internal/adapter/outbound/outbox"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"gorm.io/gorm"
)

const producerTestID = "11111111-1111-4111-8111-111111111111"

func producerItem(typ string) outbound.ReviewPublication {
	return outbound.ReviewPublication{OccurrenceID: producerTestID, ReviewID: producerTestID, ContentID: producerTestID, Kind: "problem", Subject: "9223372036854775807", UserID: producerTestID, Type: typ, OccurredAt: time.Date(2026, 12, 10, 9, 0, 0, 123456789, time.UTC), Origin: "unknown"}
}
func publicationFixture(t *testing.T) (*ReviewPublicationWriter, sqlmock.Sqlmock, *sql.Tx, context.Context, *reviewTransaction) {
	t.Helper()
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	w, err := NewReviewPublicationWriter(db)
	if err != nil {
		t.Fatal(err)
	}
	m.ExpectBegin()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	unit := &reviewTransaction{tx: tx}
	ctx := context.WithValue(context.Background(), reviewSQLTxKey{}, unit)
	return w, m, tx, ctx, unit
}
func producerFingerprint() string { r, _ := producer.Registry(); return r.Fingerprint() }
func expectFactMissing(m sqlmock.Sqlmock, item outbound.ReviewPublication) {
	m.ExpectQuery(regexp.QuoteMeta(reviewFactRead)).WithArgs(item.ReviewID, item.Type, item.OccurrenceID, producerFingerprint(), item.OccurredAt.UTC().Format(time.RFC3339Nano)).WillReturnError(sql.ErrNoRows)
}
func factRows(item outbound.ReviewPublication, exists bool) *sqlmock.Rows {
	p, _ := producer.Prepare(item, producerTestID, producerTestID)
	return sqlmock.NewRows([]string{"event", "publication", "content", "origin", "request", "payload", "exists"}).AddRow(producerTestID, producerTestID, item.ContentID, item.Origin, nil, p.Records()[0].Input.Payload, exists)
}
func TestReviewPublicationsReplayPreservesIDsAndBytes(t *testing.T) {
	w, m, tx, ctx, _ := publicationFixture(t)
	item := producerItem(producer.Submitted)
	m.ExpectQuery(regexp.QuoteMeta(reviewFactRead)).WithArgs(item.ReviewID, item.Type, item.OccurrenceID, producerFingerprint(), item.OccurredAt.UTC().Format(time.RFC3339Nano)).WillReturnRows(factRows(item, true))
	if err := w.Publish(ctx, []outbound.ReviewPublication{item}); err != nil {
		t.Fatal(err)
	}
	// Any enqueue/ID generation that reaches SQL would violate these expectations.
	m.ExpectRollback()
	_ = tx.Rollback()
}
func TestReviewPublicationsRejectReplayDriftAndMissingPublication(t *testing.T) {
	for _, mode := range []string{"drift", "missing-publication", "partial-pair"} {
		t.Run(mode, func(t *testing.T) {
			w, m, tx, ctx, unit := publicationFixture(t)
			item := producerItem(producer.Submitted)
			stored := item
			exists := true
			items := []outbound.ReviewPublication{item}
			if mode == "drift" {
				stored.UserID = "22222222-2222-4222-8222-222222222222"
			}
			if mode == "missing-publication" {
				exists = false
			}
			if mode == "partial-pair" {
				item.Type = producer.PrecheckCompleted
				item.Outcome = "passed"
				stored = item
				next := item
				next.Type = producer.Pending
				next.Outcome = ""
				items = []outbound.ReviewPublication{item, next}
			}
			m.ExpectQuery(regexp.QuoteMeta(reviewFactRead)).WithArgs(item.ReviewID, item.Type, item.OccurrenceID, producerFingerprint(), item.OccurredAt.UTC().Format(time.RFC3339Nano)).WillReturnRows(factRows(stored, exists))
			if mode == "partial-pair" {
				expectFactMissing(m, items[1])
			}
			if err := w.Publish(ctx, items); err == nil || unit.failed == nil {
				t.Fatal("accepted broken replay or failed to latch")
			}
			m.ExpectRollback()
			_ = tx.Rollback()
		})
	}
}
func TestReviewPublicationsFailClosedAndLatchIgnoredErrors(t *testing.T) {
	w, m, tx, ctx, unit := publicationFixture(t)
	bad := producerItem(producer.Pending)
	if err := w.Publish(ctx, []outbound.ReviewPublication{bad}); err != reviewlifecycle.ErrInvalid || unit.failed == nil {
		t.Fatal(err)
	}
	if _, err := owningReviewSQLTx(ctx); err == nil {
		t.Fatal("ignored error did not poison owning transaction")
	}
	if err := w.Publish(context.Background(), []outbound.ReviewPublication{producerItem(producer.Submitted)}); err != reviewlifecycle.ErrUnavailable {
		t.Fatal(err)
	}
	m.ExpectRollback()
	_ = tx.Rollback()
}

type captureUUID struct{ target *string }

func (a captureUUID) Match(value driver.Value) bool {
	s, ok := value.(string)
	u, err := uuid.Parse(s)
	if !ok || err != nil || u == uuid.Nil || u.String() != s {
		return false
	}
	*a.target = s
	return true
}

type sameString struct{ target *string }

func (a sameString) Match(value driver.Value) bool { return value == *a.target }

type publicationPayload struct {
	item                   outbound.ReviewPublication
	eventID, publicationID *string
	target                 *[]byte
}

func (a publicationPayload) Match(value driver.Value) bool {
	raw, ok := value.([]byte)
	if !ok {
		return false
	}
	prepared, err := producer.Prepare(a.item, *a.eventID, *a.publicationID)
	if err != nil || !bytes.Equal(prepared.Records()[0].Input.Payload, raw) {
		return false
	}
	*a.target = append([]byte(nil), raw...)
	return true
}

type samePayload struct{ target *[]byte }

func (a samePayload) Match(value driver.Value) bool {
	raw, ok := value.([]byte)
	return ok && bytes.Equal(raw, *a.target)
}
func expectNewPublication(m sqlmock.Sqlmock, item outbound.ReviewPublication, sequence int64, fail bool) {
	var eventID, publicationID string
	var payload []byte
	m.ExpectExec(regexp.QuoteMeta(reviewFactInsert)).WithArgs(item.ReviewID, item.Type, item.OccurrenceID, item.ContentID, captureUUID{&eventID}, captureUUID{&publicationID}, item.Origin, nil, publicationPayload{item, &eventID, &publicationID, &payload}, item.UserID, item.Kind, item.Subject).WillReturnResult(sqlmock.NewResult(0, 1))
	registry, _ := producer.Registry()
	fp := registry.Fingerprint()
	m.ExpectExec(regexp.QuoteMeta(`SELECT set_config('lock_timeout','2s',true),set_config('statement_timeout','3s',true)`)).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectExec(regexp.QuoteMeta(`INSERT INTO outbox_registry_versions(version,fingerprint) VALUES($1,$2) ON CONFLICT DO NOTHING`)).WithArgs(producer.RegistryVersion, fp).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectQuery(regexp.QuoteMeta(`SELECT fingerprint FROM outbox_registry_versions WHERE version=$1 FOR SHARE`)).WithArgs(producer.RegistryVersion).WillReturnRows(sqlmock.NewRows([]string{"fingerprint"}).AddRow(fp))
	m.ExpectExec(regexp.QuoteMeta(`INSERT INTO outbox_streams(producer,kind,aggregate_key,mapping_version,mapping_fingerprint) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`)).WithArgs("problem", item.Kind, item.Subject, producer.RegistryVersion, fp).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectQuery(regexp.QuoteMeta(`SELECT mapping_version,mapping_fingerprint,next_sequence FROM outbox_streams WHERE producer=$1 AND kind=$2 AND aggregate_key=$3 FOR UPDATE`)).WithArgs("problem", item.Kind, item.Subject).WillReturnRows(sqlmock.NewRows([]string{"version", "fingerprint", "sequence"}).AddRow(producer.RegistryVersion, fp, sequence-1))
	m.ExpectExec(regexp.QuoteMeta(`UPDATE outbox_streams SET next_sequence=$4 WHERE producer=$1 AND kind=$2 AND aggregate_key=$3`)).WithArgs("problem", item.Kind, item.Subject, sequence).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectExec(regexp.QuoteMeta(`INSERT INTO outbox_facts(id,event_id,producer,kind,aggregate_key,source,fact_time,sequence,mapping_version,mapping_fingerprint) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`)).WithArgs(sameString{&eventID}, sameString{&eventID}, "problem", item.Kind, item.Subject, producer.Source, item.OccurredAt.UTC().Format(time.RFC3339Nano), sequence, producer.RegistryVersion, fp).WillReturnResult(sqlmock.NewResult(0, 1))
	q := m.ExpectExec(regexp.QuoteMeta(`INSERT INTO outbox_publications(id,fact_id,full_type,destination,message_key,lane,payload) VALUES($1,$2,$3,$4,$5,$6,$7)`)).WithArgs(sameString{&publicationID}, sameString{&eventID}, item.Type, producer.Topic, item.Subject, producer.Lane, samePayload{&payload})
	if fail {
		q.WillReturnError(errors.New("private database detail"))
	} else {
		q.WillReturnResult(sqlmock.NewResult(0, 1))
	}
}
func TestReviewPublicationsPassPendingAtomicSameTransaction(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "commit", true: "second-failure-rollback"}[fail], func(t *testing.T) {
			w, m, tx, ctx, unit := publicationFixture(t)
			pass := producerItem(producer.PrecheckCompleted)
			pass.Outcome = "passed"
			pending := producerItem(producer.Pending)
			expectFactMissing(m, pass)
			expectFactMissing(m, pending)
			expectNewPublication(m, pass, 1, false)
			expectNewPublication(m, pending, 2, fail)
			err := w.Publish(ctx, []outbound.ReviewPublication{pass, pending})
			if fail {
				if err != reviewlifecycle.ErrUnavailable || unit.failed == nil {
					t.Fatal(err)
				}
				m.ExpectRollback()
				_ = tx.Rollback()
			} else {
				if err != nil {
					t.Fatal(err)
				}
				m.ExpectCommit()
				if err = tx.Commit(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestReviewPublicationsSameLegacyGORMTransactionAndCancellation(t *testing.T) {
	w, m, tx, _, _ := publicationFixture(t)
	latch := &reviewFailure{}
	ctx := context.WithValue(context.Background(), problemTxKey{}, &gorm.DB{Statement: &gorm.Statement{ConnPool: tx}})
	ctx = context.WithValue(ctx, reviewFailureKey{}, latch)
	item := producerItem(producer.Submitted)
	m.ExpectQuery(regexp.QuoteMeta(reviewFactRead)).WithArgs(item.ReviewID, item.Type, item.OccurrenceID, producerFingerprint(), item.OccurredAt.UTC().Format(time.RFC3339Nano)).WillReturnRows(factRows(item, true))
	if err := w.Publish(ctx, []outbound.ReviewPublication{item}); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := w.Publish(cancelled, []outbound.ReviewPublication{item}); err != context.Canceled || latch.err == nil {
		t.Fatal(err)
	}
	m.ExpectRollback()
	_ = tx.Rollback()
}
