package port

import (
	"context"
	"go-judge-system/pkg/moderation"
	"go-judge-system/services/discussion/internal/domain"
	"time"
)

type Event struct {
	Kind      string
	PostID    string
	Recipient string
	CommentID string
}
type Receipt struct{ TargetID, PostID string }
type Tx interface {
	Replay(actor, id string, hash [32]byte) (*Receipt, error)
	Save(actor, id string, hash [32]byte, r Receipt) error
	Post(id string) (domain.Post, error)
	Comment(post, id string) (domain.Comment, error)
	Submit(id, actor, prior string, d domain.Draft, premium bool) error
	Claim(id, actor string) error
	Decide(id string, d moderation.Decision) error
	Hide(id, actor string) error
	Like(id, actor string, on bool) (bool, error)
	AddComment(id, post, parent, actor, body string) error
	Report(id, actor string) error
	Remove(id, actor string) error
	Emit(event Event, at time.Time) error
}
type Store interface {
	Write(context.Context, func(Tx) error) error
}
