package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	producer "go-judge-system/services/problem/internal/adapter/outbound/outbox"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

const quizAdmissionPolicy = "community-eligibility-v1"

// QuizAdmissionInput identifies one logical submission. Retain these IDs across
// uncertain responses. Owner observations are not part of the retry identity.
type QuizAdmissionInput struct {
	CommandID, RequestID, AdmissionID, ReviewID string
	QuizID, RevisionID                          string
}

func (u *ReviewUnitOfWork) quizAdmissionCommand(ctx context.Context, author string, in QuizAdmissionInput) (reviewlifecycle.Command, error) {
	if !quizUUID(author) || !quizUUID(in.CommandID) || !quizUUID(in.RevisionID) || !quizUUID(in.QuizID) || !quizUUID(in.ReviewID) || !quizUUID(in.RequestID) || !quizUUID(in.AdmissionID) {
		return reviewlifecycle.Command{}, reviewlifecycle.ErrInvalid
	}
	if u == nil || u.primary == nil {
		return reviewlifecycle.Command{}, reviewlifecycle.ErrUnavailable
	}
	// The immutable public-ID mapping survives draft replacement and approval.
	// Resolve it independently of mutable draft state so old commands still replay.
	var content string
	err := u.primary.QueryRowContext(ctx, `SELECT id::text FROM public.review_contents WHERE quiz_id=$1 AND author_id=$2 AND kind='quiz'`, in.QuizID, author).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return reviewlifecycle.Command{}, reviewlifecycle.ErrConflict
	}
	if err != nil {
		return reviewlifecycle.Command{}, reviewUnitError(ctx, err)
	}
	return admissionCommand(author, content, in.CommandID, in.RevisionID, in)
}
func admissionCommand(author, content, command, revision string, payload any) (reviewlifecycle.Command, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return reviewlifecycle.Command{}, reviewlifecycle.ErrInvalid
	}
	sum := sha256.Sum256(raw)
	c := reviewlifecycle.Command{ID: command, AuthorID: author, ActorID: author, ContentID: content, RevisionID: revision, Purpose: "submit", PayloadSHA256: hex.EncodeToString(sum[:])}
	return c, c.Validate()
}

// NewQuizAdmissionLookup scopes the existing authority lookup to a future review.
// It only reads the owning draft. No review exists until AdmitQuiz commits.
func NewQuizAdmissionLookup(primary *sql.DB, verifiedAuthorID, publicQuizID, expectedRevisionID, plannedReviewID string) community.ReviewLookup {
	return &quizAdmissionLookup{primary, verifiedAuthorID, QuizAdmissionInput{QuizID: publicQuizID, RevisionID: expectedRevisionID, ReviewID: plannedReviewID}}
}

type quizAdmissionLookup struct {
	primary *sql.DB
	author  string
	in      QuizAdmissionInput
}

func (l *quizAdmissionLookup) Get(ctx context.Context, reviewID string) (community.Review, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	if l.primary == nil {
		return community.Review{}, reviewlifecycle.ErrUnavailable
	}
	if !quizUUID(l.author) || !quizUUID(l.in.QuizID) || !quizUUID(l.in.RevisionID) || !quizUUID(reviewID) || reviewID != l.in.ReviewID {
		return community.Review{}, reviewlifecycle.ErrInvalid
	}
	return l.in.draft(ctx, l.primary, l.author, false)
}

const admissionDraftSQL = `SELECT q.id::text,c.author_id::text,c.track,c.id::text,r.id::text,v.validator_revision
 FROM public.review_contents c
 JOIN public.quizzes q ON q.id=c.quiz_id AND q.author_id=c.author_id AND q.track=c.track
 JOIN public.content_revisions r ON r.content_id=c.id AND r.id=c.draft_revision_id AND r.kind='quiz'
 JOIN public.quiz_revisions v ON v.revision_id=r.id AND v.kind='quiz'
 WHERE c.author_id=$1 AND c.kind='quiz' AND c.track IN ('dsa','beyond-leetcode')
 AND q.id=$2 AND r.id=$3 AND q.deleted_at IS NULL AND NOT q.is_hidden
 AND NOT EXISTS(SELECT 1 FROM public.content_reviews live WHERE live.content_id=c.id AND live.state IN ('precheck','pending','claimed'))`

func (in QuizAdmissionInput) draft(ctx context.Context, db admissionReader, author string, locked bool) (community.Review, error) {
	query := admissionDraftSQL
	if locked {
		query += " FOR SHARE OF q NOWAIT"
	}
	var current community.Review
	b := &current.Binding
	b.Kind, b.ReviewID = reviewlifecycle.Quiz, in.ReviewID
	err := db.QueryRowContext(ctx, query, author, in.QuizID, in.RevisionID).Scan(&current.Subject, &current.AuthorID, &current.Track, &b.ContentID, &b.RevisionID, &b.ValidatorRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return community.Review{}, reviewlifecycle.ErrConflict
	}
	if err != nil || b.Validate() != nil {
		return community.Review{}, reviewUnitError(ctx, err)
	}
	return current, ctx.Err()
}

// FindQuizAdmission checks the primary before new owner observations. Only
// a genuinely absent command permits the caller to proceed to observation.
func (u *ReviewUnitOfWork) FindQuizAdmission(ctx context.Context, verifiedAuthorID string, in QuizAdmissionInput) (reviewlifecycle.Outcome, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	c, err := u.quizAdmissionCommand(ctx, verifiedAuthorID, in)
	if err != nil {
		return reviewlifecycle.Outcome{}, false, err
	}
	return u.findAdmission(ctx, c, in.ReviewID)
}
func (u *ReviewUnitOfWork) findAdmission(ctx context.Context, c reviewlifecycle.Command, review string) (reviewlifecycle.Outcome, bool, error) {
	result, err := readReviewCommand(ctx, u.primary, c)
	if errors.Is(err, sql.ErrNoRows) {
		return reviewlifecycle.Outcome{}, false, ctx.Err()
	}
	if err != nil {
		return reviewlifecycle.Outcome{}, false, reviewUnitError(ctx, err)
	}
	if result.ID != review {
		return reviewlifecycle.Outcome{}, false, reviewlifecycle.ErrConflict
	}
	if ctx.Err() != nil {
		return reviewlifecycle.Outcome{}, false, ctx.Err()
	}
	return result, true, nil
}

// The common author lock serializes both Quiz and coding reservations. Never
// filter by kind, or silently omit a damaged reservation from the limit.
func admissionReservations(ctx context.Context, tx *sql.Tx, author string) ([]reviewlifecycle.Reservation, error) {
	rows, err := tx.QueryContext(ctx, `SELECT h.author_id::text,r.id::text,r.content_id::text,r.revision_id::text,r.kind,
 COALESCE(r.dataset_id::text,''),COALESCE(r.reference_solution_revision_id::text,''),COALESCE(r.validator_revision,''),r.state
 FROM public.review_reservations h LEFT JOIN public.content_reviews r ON r.id=h.review_id AND r.author_id=h.author_id
 WHERE h.author_id=$1 ORDER BY h.slot`, author)
	if err != nil {
		return nil, reviewUnitError(ctx, err)
	}
	defer rows.Close()
	var held []reviewlifecycle.Reservation
	for rows.Next() {
		var item reviewlifecycle.Reservation
		b := &item.Binding
		if err = rows.Scan(&item.AuthorID, &b.ReviewID, &b.ContentID, &b.RevisionID, &b.Kind, &b.DatasetID, &b.ReferenceSolutionRevisionID, &b.ValidatorRevision, &item.State); err != nil {
			return nil, reviewUnitError(ctx, err)
		}
		switch item.State {
		case reviewlifecycle.Precheck, reviewlifecycle.Pending, reviewlifecycle.Claimed:
		default:
			return nil, reviewlifecycle.ErrUnavailable
		}
		held = append(held, item)
	}
	if err = rows.Err(); err != nil {
		return nil, reviewUnitError(ctx, err)
	}
	return held, nil
}

// AdmitQuiz accepts only a verified internal actor and original observations
// from ObserveAdmission. All remote work precedes this owning transaction.
func (u *ReviewUnitOfWork) AdmitQuiz(ctx context.Context, w *ReviewPublicationWriter, actor community.Actor, in QuizAdmissionInput, e community.AdmissionEvidence) (reviewlifecycle.Outcome, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	if actor.Role.Level() == 0 {
		return reviewlifecycle.Outcome{}, domain.ErrActorUnauthenticated
	}
	c, err := u.quizAdmissionCommand(ctx, actor.ID, in)
	if err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	return u.admit(ctx, w, actor, c, admissionIDs{in.CommandID, in.RequestID, in.AdmissionID, in.ReviewID, in.RevisionID}, e, in.draft)
}

type admissionIDs struct{ CommandID, RequestID, AdmissionID, ReviewID, RevisionID string }
type admissionReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type loadDraft func(context.Context, admissionReader, string, bool) (community.Review, error)

func (u *ReviewUnitOfWork) admit(ctx context.Context, w *ReviewPublicationWriter, actor community.Actor, c reviewlifecycle.Command, in admissionIDs, e community.AdmissionEvidence, draft loadDraft) (reviewlifecycle.Outcome, error) {
	var denied bool
	result, err := u.Execute(ctx, c, func(ctx context.Context, unit outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
		tx, err := owningReviewSQLTx(ctx)
		if err != nil {
			return reviewlifecycle.Outcome{}, err
		}
		current, err := draft(ctx, tx, actor.ID, true)
		if err != nil {
			return reviewlifecycle.Outcome{}, err
		}
		if current.Binding.ContentID != c.ContentID {
			return reviewlifecycle.Outcome{}, reviewlifecycle.ErrConflict
		}
		held, err := admissionReservations(ctx, tx, actor.ID)
		if err != nil {
			return reviewlifecycle.Outcome{}, err
		}
		var now time.Time
		if err = tx.QueryRowContext(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			return reviewlifecycle.Outcome{}, reviewUnitError(ctx, err)
		}
		if err = e.Recheck(actor, in.RequestID, current, quizAdmissionPolicy, 5*time.Second, held, now); err != nil {
			denied = errors.Is(err, domain.ErrPermissionDenied)
			return reviewlifecycle.Outcome{}, err
		}
		if err = in.persist(ctx, tx, unit, w, current, e); err != nil {
			return reviewlifecycle.Outcome{}, err
		}
		return reviewlifecycle.Outcome{ID: in.ReviewID}, nil
	})
	// The generic UoW sanitizes application errors. Preserve explicit policy denial.
	if denied && errors.Is(err, reviewlifecycle.ErrUnavailable) {
		return reviewlifecycle.Outcome{}, domain.ErrPermissionDenied
	}
	return result, err
}

func (in admissionIDs) persist(ctx context.Context, tx *sql.Tx, unit outbound.ReviewTransaction, w *ReviewPublicationWriter, current community.Review, e community.AdmissionEvidence) error {
	account, err := json.Marshal(e.Account)
	if err != nil {
		return reviewlifecycle.ErrInvalid
	}
	solves, err := json.Marshal(e.Solves)
	if err != nil {
		return reviewlifecycle.ErrInvalid
	}
	track, err := json.Marshal(struct {
		Review         community.Review
		PolicyRevision string
		Lifetime       time.Duration
	}{current, e.PolicyRevision, e.Lifetime})
	if err != nil {
		return reviewlifecycle.ErrInvalid
	}
	var submitted time.Time
	err = tx.QueryRowContext(ctx, `INSERT INTO public.content_reviews(id,content_id,revision_id,author_id,kind,validator_revision,admission_id,state,submitted_at,dataset_id,reference_solution_revision_id)
 VALUES($1,$2,$3,$4,$7,NULLIF($5,''),$6,'precheck',clock_timestamp(),NULLIF($8,'')::uuid,NULLIF($9,'')::uuid) ON CONFLICT DO NOTHING RETURNING submitted_at`,
		in.ReviewID, current.Binding.ContentID, in.RevisionID, current.AuthorID, current.Binding.ValidatorRevision, in.AdmissionID, current.Binding.Kind, current.Binding.DatasetID, current.Binding.ReferenceSolutionRevisionID).Scan(&submitted)
	if errors.Is(err, sql.ErrNoRows) {
		return reviewlifecycle.ErrConflict
	}
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	// Enforce exclusive expiry at the actual database submission timestamp.
	if submitted.Before(e.Eligibility.ObservedAt) || !submitted.Before(e.Eligibility.ValidUntil) {
		return reviewlifecycle.ErrUnavailable
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO public.review_admissions
 (id,review_id,content_id,revision_id,author_id,auth_receipt,submission_receipt,track_receipt,observed_at,valid_until)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT DO NOTHING`, in.AdmissionID, in.ReviewID, current.Binding.ContentID, in.RevisionID, current.AuthorID, account, solves, track, e.Eligibility.ObservedAt, e.Eligibility.ValidUntil)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return reviewlifecycle.ErrConflict
	}
	res, err = tx.ExecContext(ctx, `UPDATE public.review_contents SET current_review_id=$2 WHERE id=$1 AND draft_revision_id=$3 AND author_id=$4`, current.Binding.ContentID, in.ReviewID, in.RevisionID, current.AuthorID)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return reviewlifecycle.ErrConflict
	}
	if current.Binding.Kind == reviewlifecycle.Problem {
		if err = dispatchReference(ctx, tx, in.CommandID, current, submitted); err != nil {
			return err
		}
	}
	if err = unit.Reserve(ctx, current.Binding); err != nil {
		return err
	}
	return w.Publish(ctx, []outbound.ReviewPublication{{Type: producer.Submitted, OccurrenceID: in.CommandID, ReviewID: in.ReviewID, ContentID: current.Binding.ContentID, Subject: current.Subject, Kind: string(current.Binding.Kind), UserID: current.AuthorID, OccurredAt: submitted, Origin: "request", OriginatingRequestID: in.RequestID}})
}
