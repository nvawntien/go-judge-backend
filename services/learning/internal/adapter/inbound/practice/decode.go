package practice

import (
	"go-judge-system/pkg/activityevent"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/domain"
	"time"
)

const maxValueBytes = activityevent.MaxValueBytes
const judgedType = activityevent.JudgedType
const answeredType = activityevent.AnsweredType

var ErrInvalid = activityevent.ErrInvalid
var ErrUnsupported = activityevent.ErrUnsupported

// UUID identities are normalized to canonical lowercase; Subject retains the
// exact transport identity for key binding.
// Fact reports only what the owner event says. Success is accepted/correct, not
// practice eligibility. Callers must separately establish trusted delivery and
// owner eligibility/correction semantics before any durable effect.
type Fact struct {
	Source, EventID, EventType, Subject, UserID string
	Item                                        domain.Item
	Success                                     bool
	Track                                       contenttrack.Track
	Time                                        time.Time
	AttemptID                                   string
	SubmissionID, AttemptRevision               int64
	SubmittedAt, CompletedAt                    time.Time
	Contest                                     *ContestContext
}

type ContestContext = activityevent.ContestContext

func Decode(topic string, key, value []byte) (Fact, error) {
	f, e := activityevent.Decode(topic, key, value)
	if e != nil {
		return Fact{}, e
	}
	return Fact{Source: f.Source, EventID: f.EventID, EventType: f.EventType, Subject: f.Subject, UserID: f.UserID,
		Item: domain.Item{Kind: domain.PracticeKind(f.Item.Kind), ID: f.Item.ID}, Success: f.Success, Track: f.Track, Time: f.Time,
		AttemptID: f.AttemptID, SubmissionID: f.SubmissionID, AttemptRevision: f.AttemptRevision, SubmittedAt: f.SubmittedAt,
		CompletedAt: f.CompletedAt, Contest: f.Contest}, nil
}
