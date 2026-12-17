package inbox

import (
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	usecase "go-judge-system/services/notification/internal/application/usecase/inbox"
	"go-judge-system/services/notification/internal/domain/entity"
)

const maxSafeJSInt int64 = 9007199254740991

// InboxPageDTO matches the OpenAPI r1 InboxPage schema.
type InboxPageDTO struct {
	Items       []NotificationDTO `json:"items"`
	Page        int               `json:"page"`
	Limit       int               `json:"limit"`
	Total       int64             `json:"total"`
	TotalPages  int64             `json:"total_pages"`
	Version     string            `json:"version"`
	UnreadCount int64             `json:"unread_count"`
}

// NotificationDTO matches the OpenAPI r3 Notification schema.
type NotificationDTO struct {
	ID             string  `json:"id"`
	Kind           string  `json:"kind"`
	Reference      any     `json:"reference"`
	ReasonCategory string  `json:"reason_category,omitempty"`
	OccurredAt     string  `json:"occurred_at"`
	CreatedAt      string  `json:"created_at"`
	ReadAt         *string `json:"read_at"`
}

type moderationReferenceDTO struct {
	ContentKind string `json:"content_kind"`
	Subject     string `json:"subject"`
	ReviewID    string `json:"review_id"`
	DecisionID  string `json:"decision_id,omitempty"`
}

type contestReferenceDTO struct {
	ContestID        string `json:"contest_id"`
	ScheduleRevision string `json:"schedule_revision"`
	StartsAt         string `json:"starts_at"`
}

type digestReferenceDTO struct {
	LocalDate    string `json:"local_date"`
	ProblemCount int64  `json:"problem_count"`
	QuizCount    int64  `json:"quiz_count"`
}

// UnreadCountDTO matches the OpenAPI r1 UnreadCount schema.
type UnreadCountDTO struct {
	UnreadCount int64  `json:"unread_count"`
	Version     string `json:"version"`
}

// ReadStateDTO matches the OpenAPI r1 ReadState schema.
type ReadStateDTO struct {
	ID          string `json:"id"`
	ReadAt      string `json:"read_at"`
	Version     string `json:"version"`
	UnreadCount int64  `json:"unread_count"`
}

func projectListResult(res usecase.ListResult) (InboxPageDTO, error) {
	if res.Page < 1 || res.Limit < 1 || res.Limit > usecase.MaxLimit ||
		res.Total < 0 || res.Total > maxSafeJSInt ||
		res.TotalPages < 0 || res.TotalPages > maxSafeJSInt ||
		res.UnreadCount < 0 || res.UnreadCount > maxSafeJSInt ||
		res.Version < 0 {
		return InboxPageDTO{}, errors.New("invalid list snapshot values")
	}

	items := make([]NotificationDTO, 0, len(res.Items))
	for _, item := range res.Items {
		projected, err := projectNotification(item)
		if err != nil {
			return InboxPageDTO{}, err
		}
		items = append(items, projected)
	}

	return InboxPageDTO{
		Items:       items,
		Page:        res.Page,
		Limit:       res.Limit,
		Total:       res.Total,
		TotalPages:  res.TotalPages,
		Version:     strconv.FormatInt(res.Version, 10),
		UnreadCount: res.UnreadCount,
	}, nil
}

func projectUnreadCount(res usecase.UnreadCountResult) (UnreadCountDTO, error) {
	if res.UnreadCount < 0 || res.UnreadCount > maxSafeJSInt || res.Version < 0 {
		return UnreadCountDTO{}, errors.New("invalid unread count snapshot values")
	}
	return UnreadCountDTO{
		UnreadCount: res.UnreadCount,
		Version:     strconv.FormatInt(res.Version, 10),
	}, nil
}

func projectReadState(state entity.ReadState) (ReadStateDTO, error) {
	if state.ID == uuid.Nil || state.ReadAt.IsZero() || state.UnreadCount < 0 || state.UnreadCount > maxSafeJSInt || state.Version < 0 {
		return ReadStateDTO{}, errors.New("invalid read state values")
	}
	return ReadStateDTO{
		ID:          state.ID.String(),
		ReadAt:      formatRFC3339UTC(state.ReadAt),
		Version:     strconv.FormatInt(state.Version, 10),
		UnreadCount: state.UnreadCount,
	}, nil
}

func projectNotification(item entity.Item) (NotificationDTO, error) {
	if item.ID == uuid.Nil || item.OccurredAt.IsZero() || item.CreatedAt.IsZero() {
		return NotificationDTO{}, errors.New("missing notification metadata")
	}

	var readAt *string
	if item.ReadAt != nil {
		if item.ReadAt.IsZero() {
			return NotificationDTO{}, errors.New("invalid notification read_at timestamp")
		}
		formatted := formatRFC3339UTC(*item.ReadAt)
		readAt = &formatted
	}

	dto := NotificationDTO{
		ID:         item.ID.String(),
		Kind:       string(item.Kind),
		OccurredAt: formatRFC3339UTC(item.OccurredAt),
		CreatedAt:  formatRFC3339UTC(item.CreatedAt),
		ReadAt:     readAt,
	}

	switch item.Kind {
	case entity.DiscussionApproved, entity.DiscussionChangesRequested, entity.DiscussionRejected, entity.DiscussionPublished, entity.DiscussionLiked, entity.DiscussionCommented, entity.DiscussionReplied, entity.PremiumGranted, entity.PremiumExpiring, entity.PremiumExpired, entity.UserFollowed, entity.DesignGraded:
		if item.Reference != (entity.Reference{}) {
			return NotificationDTO{}, errors.New("invalid social reference")
		}
		dto.Reference = struct{}{}
	case entity.ModerationApproved, entity.ModerationChangesRequested, entity.ModerationRejected:
		if !validContentSubject(item.Reference.ContentKind, item.Reference.Subject) || item.Reference.ReviewID == uuid.Nil || item.Reference.DecisionID == uuid.Nil {
			return NotificationDTO{}, errors.New("invalid moderation notification reference")
		}
		if item.Kind == entity.ModerationRejected {
			if !validReasonCategory(item.Reference.ReasonCategory) {
				return NotificationDTO{}, errors.New("invalid moderation rejection reason category")
			}
			dto.ReasonCategory = item.Reference.ReasonCategory
		}
		dto.Reference = moderationReferenceDTO{
			ContentKind: item.Reference.ContentKind,
			Subject:     item.Reference.Subject,
			ReviewID:    item.Reference.ReviewID.String(),
			DecisionID:  item.Reference.DecisionID.String(),
		}
	case entity.PrecheckFailed:
		if !validContentSubject(item.Reference.ContentKind, item.Reference.Subject) || item.Reference.ReviewID == uuid.Nil {
			return NotificationDTO{}, errors.New("invalid precheck notification reference")
		}
		dto.Reference = moderationReferenceDTO{
			ContentKind: item.Reference.ContentKind,
			Subject:     item.Reference.Subject,
			ReviewID:    item.Reference.ReviewID.String(),
		}
	case entity.ContestStartingSoon:
		if item.Reference.ContestID == uuid.Nil || item.Reference.ScheduleRevision <= 0 || item.Reference.StartsAt.IsZero() {
			return NotificationDTO{}, errors.New("invalid contest notification reference")
		}
		dto.Reference = contestReferenceDTO{
			ContestID:        item.Reference.ContestID.String(),
			ScheduleRevision: strconv.FormatInt(item.Reference.ScheduleRevision, 10),
			StartsAt:         formatRFC3339UTC(item.Reference.StartsAt),
		}
	case entity.ModeratorDigest:
		if _, err := time.Parse("2006-01-02", item.Reference.BatchDate); err != nil ||
			item.Reference.ProblemCount < 0 || item.Reference.ProblemCount > maxSafeJSInt ||
			item.Reference.QuizCount < 0 || item.Reference.QuizCount > maxSafeJSInt {
			return NotificationDTO{}, errors.New("invalid moderator digest reference")
		}
		dto.Reference = digestReferenceDTO{
			LocalDate:    item.Reference.BatchDate,
			ProblemCount: item.Reference.ProblemCount,
			QuizCount:    item.Reference.QuizCount,
		}
	default:
		return NotificationDTO{}, errors.New("unsupported notification kind")
	}

	return dto, nil
}

func formatRFC3339UTC(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func validContentSubject(contentKind, subject string) bool {
	switch contentKind {
	case "problem":
		if subject == "" || len(subject) > 19 || subject[0] < '1' || subject[0] > '9' {
			return false
		}
		for i := 1; i < len(subject); i++ {
			if subject[i] < '0' || subject[i] > '9' {
				return false
			}
		}
		_, err := strconv.ParseInt(subject, 10, 64)
		return err == nil
	case "quiz":
		id, err := uuid.Parse(subject)
		return err == nil && id != uuid.Nil && id.String() == subject
	default:
		return false
	}
}

func validReasonCategory(category string) bool {
	switch category {
	case "broken", "quality", "duplicate", "policy", "other":
		return true
	default:
		return false
	}
}
