package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// ModeratorReadStore observes current Quiz reviews on the owning primary. The
// application owns actor authorization; these snapshots never authorize writes.
type ModeratorReadStore struct{ primary *sql.DB }

var _ community.ModeratorReadStore = (*ModeratorReadStore)(nil)

func NewModeratorReadStore(primary *sql.DB) *ModeratorReadStore {
	return &ModeratorReadStore{primary: primary}
}

// Missing evidence stays in the result and fails consistency, rather than
// disappearing through an inner join. Eligibility is checked at submission:
// comparing the retained admission window with today's time would be incorrect.
const moderatorReadJoins = `
 FROM public.content_reviews r
 LEFT JOIN public.review_contents c ON c.id=r.content_id
 LEFT JOIN public.quizzes q ON q.id=c.quiz_id
 LEFT JOIN public.content_revisions v ON v.id=r.revision_id
 LEFT JOIN public.quiz_revisions qr ON qr.revision_id=v.id
 LEFT JOIN public.review_admissions a ON a.id=r.admission_id
 LEFT JOIN public.review_prechecks pc ON pc.id=r.successful_precheck_id
 LEFT JOIN public.review_reservations held ON held.review_id=r.id
 LEFT JOIN public.review_decisions d ON d.review_id=r.id`

const moderatorReadConsistency = `(c.id=r.content_id AND c.kind='quiz' AND c.problem_id IS NULL
 AND c.author_id=r.author_id AND c.quiz_id=q.id AND q.author_id=c.author_id
 AND c.track=q.track AND c.track='dsa' AND r.kind='quiz'
 AND v.id=r.revision_id AND v.content_id=c.id AND v.kind='quiz' AND v.revision_number>0
 AND qr.revision_id=v.id AND qr.kind='quiz' AND qr.validator_revision=r.validator_revision
 AND r.validator_revision='quiz-v1' AND r.dataset_id IS NULL AND r.reference_solution_revision_id IS NULL
 AND NOT EXISTS (SELECT 1 FROM public.problem_review_revisions pr WHERE pr.revision_id=v.id)
 AND a.id=r.admission_id AND a.review_id=r.id AND a.content_id=c.id
 AND a.revision_id=v.id AND a.author_id=c.author_id
 AND a.observed_at<=r.submitted_at AND r.submitted_at<a.valid_until
 AND pc.id=r.successful_precheck_id AND pc.review_id=r.id AND pc.content_id=c.id
 AND pc.revision_id=v.id AND pc.outcome='passed' AND pc.validator_revision=r.validator_revision
 AND pc.dataset_id IS NULL AND pc.reference_solution_revision_id IS NULL
 AND pc.completed_at BETWEEN r.submitted_at AND r.pending_at
 AND r.pending_at>=r.submitted_at AND r.terminal_precheck_id IS NULL
 AND CASE WHEN r.state IN ('pending','claimed') THEN
   held.review_id=r.id AND held.author_id=c.author_id AND held.slot BETWEEN 1 AND 3
   AND c.draft_revision_id=v.id AND d.id IS NULL
 ELSE held.review_id IS NULL AND d.id IS NOT NULL AND d.content_id=c.id AND d.revision_id=v.id
   AND d.decided_by=r.claimed_by AND d.decided_at>=r.claimed_at
   AND d.decision_type IN ('approved','changes_requested','rejected') END
 AND CASE WHEN r.state='pending' THEN r.claimed_by IS NULL AND r.claimed_at IS NULL
 ELSE r.claimed_by IS NOT NULL AND r.claimed_at>=r.pending_at END)`

const moderatorReadColumns = `r.id::text,r.content_id::text,r.revision_id::text,c.quiz_id::text,
 r.kind,r.state,c.track,r.pending_at,r.claimed_by::text,d.id::text,` + moderatorReadConsistency

// Publication absence is an ordinary submitted draft, not independent hiding.
// Absent anchors/Quiz witnesses are retained to report corruption as unavailable.
const moderatorReadVisible = ` AND (c.id IS NULL OR c.current_review_id=r.id)
 AND (q.id IS NULL OR (q.deleted_at IS NULL AND NOT q.is_hidden AND q.track='dsa'))`

const moderatorQueueSQL = `SELECT ` + moderatorReadColumns + moderatorReadJoins + `
 WHERE r.kind='quiz' AND r.state IN ('pending','claimed')` + moderatorReadVisible + `
 AND ($1::timestamptz IS NULL OR r.pending_at IS NULL OR (r.pending_at,r.id)>($1::timestamptz,$2::uuid))
 ORDER BY r.pending_at ASC NULLS FIRST,r.id ASC LIMIT $3`

// CASE prevents even fetching private Quiz fields for a finalized review. The
// immutable submitted revision is r.revision_id, never the current draft/public.
const moderatorDetailSQL = `SELECT ` + moderatorReadColumns + `,
 CASE WHEN r.state<>'decided' THEN v.revision_number END,
 CASE WHEN r.state<>'decided' THEN qr.question END,
 CASE WHEN r.state<>'decided' THEN to_json(qr.options)::text END,
 CASE WHEN r.state<>'decided' THEN qr.correct_option END,
 CASE WHEN r.state<>'decided' THEN qr.explanation END` + moderatorReadJoins + `
 WHERE r.id=$1 AND r.kind='quiz' AND r.state IN ('pending','claimed','decided')` + moderatorReadVisible

func moderatorReadError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return reviewlifecycle.ErrUnavailable
}

func moderatorReadTime(t time.Time) bool {
	return !t.IsZero() && t.Year() >= 1 && t.Year() <= 9999
}

func scanModeratorRecord(row quizRow, extra ...any) (community.ModeratorRecord, error) {
	var r community.ModeratorRecord
	var claimed, decision sql.NullString
	var consistent sql.NullBool
	dest := []any{&r.ReviewID, &r.ContentID, &r.RevisionID, &r.QuizID, &r.Kind, &r.State,
		&r.Track, &r.PendingAt, &claimed, &decision, &consistent}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return community.ModeratorRecord{}, err
	}
	r.ClaimedBy, r.DecisionID = claimed.String, decision.String
	if !consistent.Valid || !consistent.Bool || !communityLookupUUID(r.ReviewID) ||
		!communityLookupUUID(r.ContentID) || !communityLookupUUID(r.RevisionID) || !communityLookupUUID(r.QuizID) ||
		r.Kind != reviewlifecycle.Quiz || r.Track != contenttrack.DSA || !moderatorReadTime(r.PendingAt) {
		return community.ModeratorRecord{}, reviewlifecycle.ErrUnavailable
	}
	switch r.State {
	case reviewlifecycle.Pending:
		if claimed.Valid || decision.Valid {
			return community.ModeratorRecord{}, reviewlifecycle.ErrUnavailable
		}
	case reviewlifecycle.Claimed, reviewlifecycle.Decided:
		if !claimed.Valid || !communityLookupUUID(claimed.String) ||
			(r.State == reviewlifecycle.Claimed && decision.Valid) ||
			(r.State == reviewlifecycle.Decided && (!decision.Valid || !communityLookupUUID(decision.String))) {
			return community.ModeratorRecord{}, reviewlifecycle.ErrUnavailable
		}
	default:
		return community.ModeratorRecord{}, reviewlifecycle.ErrUnavailable
	}
	r.Consistent = true
	r.PendingAt = r.PendingAt.UTC()
	return r, nil
}

func (s *ModeratorReadStore) Queue(ctx context.Context, cursor *community.ReviewCursor, limit int) ([]community.ModeratorRecord, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 101 || (cursor != nil && (!moderatorReadTime(cursor.PendingAt) || !communityLookupUUID(cursor.ReviewID))) {
		return nil, reviewlifecycle.ErrInvalid
	}
	if s == nil || s.primary == nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	var afterTime, afterID any
	var previous community.ReviewCursor
	if cursor != nil {
		previous = *cursor
		afterTime, afterID = previous.PendingAt, previous.ReviewID
	}
	rows, err := s.primary.QueryContext(ctx, moderatorQueueSQL, afterTime, afterID, limit)
	if err != nil {
		return nil, moderatorReadError(ctx)
	}
	defer rows.Close()
	result := make([]community.ModeratorRecord, 0, limit)
	for rows.Next() {
		r, err := scanModeratorRecord(rows)
		if err != nil || (r.State != reviewlifecycle.Pending && r.State != reviewlifecycle.Claimed) || len(result) >= limit {
			return nil, moderatorReadError(ctx)
		}
		if (cursor != nil || len(result) != 0) && !(r.PendingAt.After(previous.PendingAt) ||
			r.PendingAt.Equal(previous.PendingAt) && r.ReviewID > previous.ReviewID) {
			return nil, moderatorReadError(ctx)
		}
		previous = community.ReviewCursor{PendingAt: r.PendingAt, ReviewID: r.ReviewID}
		result = append(result, r)
	}
	if rows.Err() != nil {
		return nil, moderatorReadError(ctx)
	}
	if err := rows.Close(); err != nil {
		return nil, moderatorReadError(ctx)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *ModeratorReadStore) Detail(ctx context.Context, reviewID string) (community.ModeratorRecord, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return community.ModeratorRecord{}, err
	}
	if !communityLookupUUID(reviewID) {
		return community.ModeratorRecord{}, domain.ErrProblemNotFound
	}
	if s == nil || s.primary == nil {
		return community.ModeratorRecord{}, reviewlifecycle.ErrUnavailable
	}
	var number, correct sql.NullInt64
	var question, options, explanation sql.NullString
	r, err := scanModeratorRecord(s.primary.QueryRowContext(ctx, moderatorDetailSQL, reviewID),
		&number, &question, &options, &correct, &explanation)
	if ctx.Err() != nil {
		return community.ModeratorRecord{}, ctx.Err()
	}
	if errors.Is(err, sql.ErrNoRows) {
		return community.ModeratorRecord{}, domain.ErrProblemNotFound
	}
	if err != nil || r.ReviewID != reviewID {
		return community.ModeratorRecord{}, moderatorReadError(ctx)
	}
	if r.State == reviewlifecycle.Decided {
		if number.Valid || question.Valid || options.Valid || correct.Valid || explanation.Valid {
			return community.ModeratorRecord{}, moderatorReadError(ctx)
		}
	} else {
		var values []string
		if !number.Valid || !question.Valid || !options.Valid || !correct.Valid || !explanation.Valid ||
			correct.Int64 < 1 || correct.Int64 > 4 || json.Unmarshal([]byte(options.String), &values) != nil {
			return community.ModeratorRecord{}, moderatorReadError(ctx)
		}
		revision, err := reviewlifecycle.NewQuizRevision(r.RevisionID, r.ContentID, number.Int64, string(r.Track),
			question.String, values, int(correct.Int64), explanation.String)
		if err != nil || revision.Question() != question.String || revision.Explanation() != explanation.String {
			return community.ModeratorRecord{}, moderatorReadError(ctx)
		}
		canonical := revision.Options()
		for i, value := range values {
			if canonical[i] != value {
				return community.ModeratorRecord{}, moderatorReadError(ctx)
			}
		}
		r.Quiz = &revision
	}
	if err := ctx.Err(); err != nil {
		return community.ModeratorRecord{}, err
	}
	return r, nil
}
