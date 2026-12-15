package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	producer "go-judge-system/services/problem/internal/adapter/outbound/outbox"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type codingResult d.ReferenceResult

func (r codingResult) ReadReferenceResult(_ context.Context, id string) (d.ReferenceResult, error) {
	if id != r.Attempt.AttemptID {
		return d.ReferenceResult{}, d.ErrConflict
	}
	return d.ReferenceResult(r), nil
}
func TestCodingPrecheckPostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	store, err := NewCodingCompletions(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, status := range []string{"ACCEPTED", "WRONG_ANSWER"} {
		t.Run(status, func(t *testing.T) {
			attemptID := uuid.NewString()
			f := seedLookupWithAttempt(t, db, "problem", attemptID)
			b := d.FrozenBinding{Kind: d.Problem, ReviewID: f.review, ContentID: f.content, RevisionID: f.revision, DatasetID: f.dataset, ReferenceSolutionRevisionID: f.reference}
			source := sha256.Sum256([]byte("Synthetic private source"))
			a := d.ReferenceAttempt{Binding: b, AttemptID: attemptID, SourceSHA256: hex.EncodeToString(source[:]), DatasetSHA256: strings.Repeat("a", 64), TestCount: 1, DatasetVersion: 1}
			in := community.CodingCheck{Attempt: a, CommandID: uuid.NewString(), PrecheckID: uuid.NewString(), AuthorID: f.author}
			cmd := d.Command{ID: uuid.NewString(), ActorID: f.author, AuthorID: f.author, ContentID: f.content, RevisionID: f.revision, Purpose: "submit", PayloadSHA256: strings.Repeat("a", 64)}
			_, err := store.unit.Execute(ctx, cmd, func(ctx context.Context, _ outbound.ReviewTransaction) (d.Outcome, error) {
				var at time.Time
				tx, err := owningReviewSQLTx(ctx)
				if err != nil {
					return d.Outcome{}, err
				}
				if err = tx.QueryRowContext(ctx, "SELECT submitted_at FROM content_reviews WHERE id=$1", f.review).Scan(&at); err != nil {
					return d.Outcome{}, err
				}
				return d.Outcome{ID: f.review}, store.writer.Publish(ctx, []outbound.ReviewPublication{{OccurrenceID: cmd.ID, ReviewID: f.review, ContentID: f.content, Kind: "problem", Subject: fmt.Sprint(f.problem), UserID: f.author, Type: producer.Submitted, OccurredAt: at, Origin: "unknown"}})
			})
			if err != nil {
				t.Fatal("submit", err)
			}
			if _, err = store.CommitCodingCompletion(ctx, in, community.CodingPrecheckEvidence{}); !errors.Is(err, d.ErrInvalid) {
				t.Fatal("untrusted evidence", err)
			}
			fake := in
			fake.Attempt.DatasetVersion++
			result := codingResult{Attempt: fake.Attempt, Status: status, Cases: []d.ReferenceCase{{Index: 1, Status: status}}}
			if _, err = community.CompleteCodingPrecheck(ctx, store, result, fake); !errors.Is(err, d.ErrConflict) {
				t.Fatal("drift", err)
			}
			result.Attempt = a
			broken := *store
			broken.writer = nil
			if _, failure := community.CompleteCodingPrecheck(ctx, &broken, result, in); failure == nil {
				t.Fatal("missing publication writer accepted")
			}
			var intact bool
			if err := db.QueryRowContext(ctx, `SELECT r.state='precheck'
            AND EXISTS (SELECT FROM review_reservations WHERE review_id=r.id)
            AND NOT EXISTS (SELECT FROM review_prechecks WHERE review_id=r.id)
            AND NOT EXISTS (SELECT FROM review_commands WHERE command_id=$2)
            FROM content_reviews r WHERE id=$1`, f.review, in.CommandID).Scan(&intact); err != nil || !intact {
				t.Fatal("publication failure left a partial transition", err)
			}
			done := make(chan error, 6)
			for range 6 {
				go func() {
					out, err := community.CompleteCodingPrecheck(ctx, store, result, in)
					if err == nil && out.ID != in.PrecheckID {
						err = errors.New("incorrect replay identity")
					}
					done <- err
				}()
			}
			for range 6 {
				if err := <-done; err != nil {
					t.Fatal("concurrent completion", err)
				}
			}
			out, err := community.CompleteCodingPrecheck(ctx, store, result, in)
			if err != nil || out.ID != in.PrecheckID {
				t.Fatal("complete", err)
			}
			if replay, err := community.CompleteCodingPrecheck(ctx, store, nil, in); err != nil || replay != out {
				t.Fatal("replay", err)
			}
			if _, err = community.CompleteCodingPrecheck(ctx, store, result, fake); !errors.Is(err, d.ErrConflict) {
				t.Fatal("command collision", err)
			}
			var state string
			var held, checks, facts int
			err = db.QueryRowContext(ctx, `SELECT state,(SELECT count(*) FROM review_reservations WHERE review_id=r.id),
 (SELECT count(*) FROM review_prechecks WHERE review_id=r.id AND position('private source' in convert_from(authority_receipt,'UTF8'))=0),
 (SELECT count(*) FROM review_publication_facts WHERE review_id=r.id) FROM content_reviews r WHERE id=$1`, f.review).Scan(&state, &held, &checks, &facts)
			if err != nil || checks != 1 || status == "ACCEPTED" && (state != "pending" || held != 1 || facts != 3) || status == "WRONG_ANSWER" && (state != "precheck_failed" || held != 0 || facts != 2) {
				t.Fatal(err, state, held, checks, facts)
			}
		})
	}
}
