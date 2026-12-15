package community

import (
	"context"
	"encoding/base64"
	"strings"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// ModeratorRecord is an owning, consistent read of a current review. It is not
// a public projection or mutation authority. Quiz is absent in queue reads.
type ModeratorRecord struct {
	ReviewID, ContentID, RevisionID, QuizID string
	Kind                                    reviewlifecycle.Kind
	State                                   reviewlifecycle.State
	Track                                   contenttrack.Track
	PendingAt                               time.Time
	ClaimedBy, DecisionID                   string
	Consistent                              bool
	Quiz                                    *reviewlifecycle.QuizRevision
}

type ReviewCursor struct {
	PendingAt time.Time
	ReviewID  string
}

// ModeratorReadStore reads only Problem's primary. Queue returns at most limit
// rows after the exclusive cursor; the application requests one lookahead row.
type ModeratorReadStore interface {
	Queue(context.Context, *ReviewCursor, int) ([]ModeratorRecord, error)
	Detail(context.Context, string) (ModeratorRecord, error)
}

type ModeratorReviewSummary struct {
	ReviewID    string                `json:"review_id"`
	ContentID   string                `json:"content_id"`
	RevisionID  string                `json:"revision_id"`
	QuizID      string                `json:"quiz_id"`
	Kind        reviewlifecycle.Kind  `json:"kind"`
	State       reviewlifecycle.State `json:"state"`
	PendingAt   time.Time             `json:"pending_at"`
	ClaimStatus string                `json:"claim_status"`
	CanClaim    bool                  `json:"can_claim"`
	CanDecide   bool                  `json:"can_decide"`
}
type ModeratorQueue struct {
	Items      []ModeratorReviewSummary `json:"items"`
	NextCursor *string                  `json:"next_cursor"`
}
type ModeratorQuiz struct {
	Question      string    `json:"question"`
	Options       [4]string `json:"options"`
	CorrectOption int       `json:"correct_option"`
	Explanation   string    `json:"explanation"`
}
type ModeratorDetail struct {
	Review     ModeratorReviewSummary `json:"review"`
	Quiz       *ModeratorQuiz         `json:"quiz"`
	DecisionID *string                `json:"decision_id"`
}
type ModeratorReads struct{ store ModeratorReadStore }

func NewModeratorReads(store ModeratorReadStore) *ModeratorReads {
	return &ModeratorReads{store: store}
}

func (u *ModeratorReads) authorize(ctx context.Context, actor Actor) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := actor.validate(); err != nil {
		return err
	}
	if !actor.Role.AtLeast(rbac.RoleModerator) {
		return domain.ErrPermissionDenied
	}
	if u == nil || u.store == nil {
		return reviewlifecycle.ErrUnavailable
	}
	return nil
}
func encodeReviewCursor(c ReviewCursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.PendingAt.UTC().Format(time.RFC3339Nano) + "|" + c.ReviewID))
}
func decodeReviewCursor(raw string) (*ReviewCursor, error) {
	if raw == "" {
		return nil, nil
	}
	if len(raw) > 128 {
		return nil, reviewlifecycle.ErrInvalid
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil {
		return nil, reviewlifecycle.ErrInvalid
	}
	parts := strings.Split(string(b), "|")
	if len(parts) != 2 || !validID(parts[1]) {
		return nil, reviewlifecycle.ErrInvalid
	}
	t, err := time.Parse(time.RFC3339Nano, parts[0])
	c := ReviewCursor{t, parts[1]}
	if err != nil || !validReviewTime(t) || encodeReviewCursor(c) != raw {
		return nil, reviewlifecycle.ErrInvalid
	}
	return &c, nil
}
func validReviewTime(t time.Time) bool { return !t.IsZero() && t.Year() >= 1 && t.Year() <= 9999 }
func afterReview(a, b ReviewCursor) bool {
	return a.PendingAt.After(b.PendingAt) || a.PendingAt.Equal(b.PendingAt) && a.ReviewID > b.ReviewID
}

func moderatorSummary(r ModeratorRecord, actor Actor) (ModeratorReviewSummary, error) {
	if !r.Consistent || !validID(r.ReviewID) || !validID(r.ContentID) || !validID(r.RevisionID) || !validID(r.QuizID) || r.Kind != reviewlifecycle.Quiz || !r.Track.Valid() || !validReviewTime(r.PendingAt) {
		return ModeratorReviewSummary{}, reviewlifecycle.ErrUnavailable
	}
	s := ModeratorReviewSummary{ReviewID: r.ReviewID, ContentID: r.ContentID, RevisionID: r.RevisionID, QuizID: r.QuizID, Kind: r.Kind, State: r.State, PendingAt: r.PendingAt.UTC(), ClaimStatus: "unclaimed"}
	switch r.State {
	case reviewlifecycle.Pending:
		if r.ClaimedBy != "" || r.DecisionID != "" {
			return s, reviewlifecycle.ErrUnavailable
		}
		s.CanClaim = true
	case reviewlifecycle.Claimed, reviewlifecycle.Decided:
		if !validID(r.ClaimedBy) || (r.State == reviewlifecycle.Claimed && r.DecisionID != "") || (r.State == reviewlifecycle.Decided && !validID(r.DecisionID)) {
			return s, reviewlifecycle.ErrUnavailable
		}
		s.ClaimStatus = "other"
		if r.ClaimedBy == actor.ID {
			s.ClaimStatus = "mine"
			s.CanDecide = r.State == reviewlifecycle.Claimed
		}
	default:
		return s, reviewlifecycle.ErrUnavailable
	}
	return s, nil
}

func (u *ModeratorReads) Queue(ctx context.Context, actor Actor, limit int, cursor string) (ModeratorQueue, error) {
	if err := u.authorize(ctx, actor); err != nil {
		return ModeratorQueue{}, err
	}
	if limit < 1 || limit > 100 {
		return ModeratorQueue{}, reviewlifecycle.ErrInvalid
	}
	after, err := decodeReviewCursor(cursor)
	if err != nil {
		return ModeratorQueue{}, err
	}
	rows, err := u.store.Queue(ctx, after, limit+1)
	if err != nil {
		return ModeratorQueue{}, operationError(ctx, err)
	}
	if err = ctx.Err(); err != nil {
		return ModeratorQueue{}, err
	}
	if len(rows) > limit+1 {
		return ModeratorQueue{}, reviewlifecycle.ErrUnavailable
	}
	page := ModeratorQueue{Items: make([]ModeratorReviewSummary, 0, limit)}
	previous := after
	for i, r := range rows {
		s, err := moderatorSummary(r, actor)
		if err != nil || (r.State != reviewlifecycle.Pending && r.State != reviewlifecycle.Claimed) {
			return ModeratorQueue{}, reviewlifecycle.ErrUnavailable
		}
		position := ReviewCursor{r.PendingAt, r.ReviewID}
		if previous != nil && !afterReview(position, *previous) {
			return ModeratorQueue{}, reviewlifecycle.ErrUnavailable
		}
		previous = &position
		if i < limit {
			page.Items = append(page.Items, s)
		}
	}
	if len(rows) > limit {
		value := encodeReviewCursor(ReviewCursor{rows[limit-1].PendingAt, rows[limit-1].ReviewID})
		page.NextCursor = &value
	}
	return page, ctx.Err()
}
func (u *ModeratorReads) Detail(ctx context.Context, actor Actor, reviewID string) (ModeratorDetail, error) {
	if err := u.authorize(ctx, actor); err != nil {
		return ModeratorDetail{}, err
	}
	if !validID(reviewID) {
		return ModeratorDetail{}, reviewlifecycle.ErrInvalid
	}
	r, err := u.store.Detail(ctx, reviewID)
	if err != nil {
		return ModeratorDetail{}, operationError(ctx, err)
	}
	if err = ctx.Err(); err != nil {
		return ModeratorDetail{}, err
	}
	s, err := moderatorSummary(r, actor)
	if err != nil || r.ReviewID != reviewID {
		return ModeratorDetail{}, reviewlifecycle.ErrUnavailable
	}
	d := ModeratorDetail{Review: s}
	if r.State == reviewlifecycle.Decided {
		id := r.DecisionID
		d.DecisionID = &id
		return d, ctx.Err()
	}
	if r.Quiz == nil || r.Quiz.Validate() != nil || r.Quiz.Track() != r.Track || r.Quiz.ID() != r.RevisionID || r.Quiz.ContentID() != r.ContentID {
		return ModeratorDetail{}, reviewlifecycle.ErrUnavailable
	}
	d.Quiz = &ModeratorQuiz{Question: r.Quiz.Question(), Options: r.Quiz.Options(), CorrectOption: r.Quiz.CorrectOption(), Explanation: r.Quiz.Explanation()}
	return d, ctx.Err()
}
