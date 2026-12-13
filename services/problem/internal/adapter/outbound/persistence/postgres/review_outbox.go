package postgres

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	store "go-judge-system/pkg/outbox/postgres"
	producer "go-judge-system/services/problem/internal/adapter/outbound/outbox"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// ReviewPublicationWriter is dormant. It requires the owner's reviewed journal
// and Outbox schema; no runtime DDL, listener, relay or second transaction exists.
type ReviewPublicationWriter struct {
	store       *store.Store
	fingerprint string
}

var _ outbound.ReviewPublications = (*ReviewPublicationWriter)(nil)

func NewReviewPublicationWriter(primary *sql.DB) (*ReviewPublicationWriter, error) {
	registry, err := producer.Registry()
	if err != nil {
		return nil, reviewlifecycle.ErrInvalid
	}
	s, err := store.New(primary, registry)
	if err != nil {
		return nil, reviewlifecycle.ErrInvalid
	}
	return &ReviewPublicationWriter{store: s, fingerprint: registry.Fingerprint()}, nil
}

const reviewFactRead = `SELECT j.event_id::text,j.publication_id::text,j.content_id::text,j.origin,j.originating_request_id,j.payload,
 EXISTS (SELECT 1 FROM public.outbox_facts f JOIN public.outbox_publications p ON p.fact_id=f.id
 WHERE f.id=j.event_id::text AND f.event_id=j.event_id::text AND p.id=j.publication_id::text
 AND p.payload=j.payload AND p.full_type=j.full_type AND f.producer='problem'
 AND f.kind=c.kind AND f.aggregate_key=CASE WHEN c.kind='problem' THEN c.problem_id::text ELSE c.quiz_id::text END
 AND p.destination='astracode.problem.events' AND p.message_key=f.aggregate_key AND p.lane='content-review.v1'
 AND f.mapping_version='problem-notification-v1' AND f.mapping_fingerprint=$4
 AND f.source='astracode/problem-service' AND f.fact_time=$5)
 FROM public.review_publication_facts j JOIN public.review_contents c ON c.id=j.content_id
 WHERE j.review_id=$1 AND j.full_type=$2 AND j.occurrence_id=$3 FOR UPDATE OF j`
const reviewFactInsert = `INSERT INTO public.review_publication_facts
 (review_id,full_type,occurrence_id,content_id,event_id,publication_id,origin,originating_request_id,payload)
 SELECT $1,$2,$3,c.id,$5,$6,$7,$8,$9 FROM public.review_contents c
 JOIN public.content_reviews r ON r.content_id=c.id AND r.id=$1
 WHERE c.id=$4 AND c.author_id=$10 AND c.kind=$11
 AND CASE WHEN c.kind='problem' THEN c.problem_id::text ELSE c.quiz_id::text END=$12
 ON CONFLICT (review_id,full_type,occurrence_id) DO NOTHING`

func (w *ReviewPublicationWriter) Publish(ctx context.Context, items []outbound.ReviewPublication) (err error) {
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	defer func() {
		if err != nil {
			failReviewSQLTx(ctx, err)
		}
	}()
	if err = ctx.Err(); err != nil {
		return err
	}
	items = append([]outbound.ReviewPublication(nil), items...)
	if w == nil || w.store == nil || producer.ValidateBatch(items) != nil {
		return reviewlifecycle.ErrInvalid
	}
	tx, err := owningReviewSQLTx(ctx)
	if err != nil {
		return err
	}
	recovered := 0
	for _, item := range items {
		replay, e := w.recover(ctx, tx, item)
		if e != nil {
			return e
		}
		if replay {
			recovered++
		}
	}
	if recovered == len(items) {
		return ctx.Err()
	}
	if recovered != 0 {
		return reviewlifecycle.ErrUnavailable
	}
	for _, item := range items {
		if err = w.publishOne(ctx, tx, item); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (w *ReviewPublicationWriter) publishOne(ctx context.Context, tx *sql.Tx, item outbound.ReviewPublication) error {
	eventID, publicationID := uuid.NewString(), uuid.NewString()
	prepared, err := producer.Prepare(item, eventID, publicationID)
	if err != nil {
		return reviewlifecycle.ErrInvalid
	}
	payload := prepared.Records()[0].Input.Payload
	var request any
	if item.OriginatingRequestID != "" {
		request = item.OriginatingRequestID
	}
	r, err := tx.ExecContext(ctx, reviewFactInsert, item.ReviewID, item.Type, item.OccurrenceID, item.ContentID, eventID, publicationID, item.Origin, request, payload, item.UserID, item.Kind, item.Subject)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	n, err := r.RowsAffected()
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	if n != 1 {
		return reviewlifecycle.ErrUnavailable
	}
	if err = w.store.Enqueue(ctx, tx, prepared); err != nil {
		return reviewUnitError(ctx, err)
	}
	return ctx.Err()
}

func (w *ReviewPublicationWriter) recover(ctx context.Context, tx *sql.Tx, item outbound.ReviewPublication) (bool, error) {
	var eventID, publicationID, contentID, origin string
	var request sql.NullString
	var payload []byte
	var exists bool
	err := tx.QueryRowContext(ctx, reviewFactRead, item.ReviewID, item.Type, item.OccurrenceID, w.fingerprint, item.OccurredAt.UTC().Format(time.RFC3339Nano)).Scan(&eventID, &publicationID, &contentID, &origin, &request, &payload, &exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, reviewUnitError(ctx, err)
	}
	prepared, err := producer.Prepare(item, eventID, publicationID)
	if err != nil {
		return false, reviewlifecycle.ErrInvalid
	}
	if contentID != item.ContentID || origin != item.Origin || request.String != item.OriginatingRequestID || !bytes.Equal(prepared.Records()[0].Input.Payload, payload) {
		return false, reviewlifecycle.ErrConflict
	}
	if !exists {
		return false, reviewlifecycle.ErrUnavailable
	}
	return true, ctx.Err()
}
