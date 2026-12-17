package application

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/moderation"
	"go-judge-system/services/discussion/internal/application/port"
	"go-judge-system/services/discussion/internal/domain"
)

type Command struct {
	ID, Action, PostID, CommentID, Body string
	Draft                               domain.Draft
	Decision                            moderation.Decision
}
type Commands struct {
	Store port.Store
	Now   func() time.Time
}

func (h Commands) Execute(ctx context.Context, a domain.Actor, c Command) (port.Receipt, error) {
	var zero port.Receipt
	if !a.SignedIn() {
		return zero, domain.ErrDenied
	}
	if !domain.ValidID(c.ID) || (c.PostID != "" && !domain.ValidID(c.PostID)) || (c.Action != "submit" && c.PostID == "") || (c.CommentID != "" && !domain.ValidID(c.CommentID)) {
		return zero, domain.ErrInvalid
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return zero, domain.ErrInvalid
	}
	hash := sha256.Sum256(raw)
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var result port.Receipt
	err = h.Store.Write(ctx, func(tx port.Tx) error {
		existing, err := tx.Replay(a.ID, c.ID, hash)
		if err != nil {
			return err
		}
		if existing != nil {
			// A receipt never replays a mutation or reveals the submitted text.
			post, err := tx.Post(existing.PostID)
			if err != nil {
				return err
			}
			if err = authorize(a, c.Action, post, h.Now()); err != nil {
				return err
			}
			result = *existing
			return nil
		}
		var post domain.Post
		if c.PostID != "" {
			post, err = tx.Post(c.PostID)
			if err != nil {
				return err
			}
			if err = authorize(a, c.Action, post, h.Now()); err != nil {
				return err
			}
		}
		result, err = apply(tx, a, c, post, h.Now().UTC())
		if err != nil {
			return err
		}
		if err = tx.Save(a.ID, c.ID, hash, result); err != nil {
			return err
		}
		if c.Action == "submit" {
			_, err = c.Draft.Admit(a, h.Now())
			return err
		}
		return authorize(a, c.Action, post, h.Now())
	})
	if err != nil {
		return zero, err
	}
	return result, nil
}
func authorize(a domain.Actor, action string, p domain.Post, now time.Time) error {
	switch action {
	case "submit":
		if p.Author != a.ID || p.Premium && !a.Entitled(now) {
			return domain.ErrDenied
		}
	case "claim", "decide", "hide", "remove":
		if !a.Staff() {
			return domain.ErrDenied
		}
	default:
		return p.Interact(a, now)
	}
	return nil
}
func apply(tx port.Tx, a domain.Actor, c Command, p domain.Post, now time.Time) (port.Receipt, error) {
	var err error
	result := port.Receipt{TargetID: p.ID, PostID: p.ID}
	emit := func(kind, recipient, comment string) error {
		if recipient == a.ID && kind != "published" {
			return nil
		}
		return tx.Emit(port.Event{Kind: kind, Recipient: recipient, PostID: p.ID, CommentID: comment}, now)
	}
	switch c.Action {
	case "submit":
		paid, e := c.Draft.Admit(a, now)
		if e != nil {
			return result, e
		}
		if c.PostID != "" {
			if e = p.Revise(a); e != nil {
				return result, e
			}
		}
		id := uuid.NewString()
		result = port.Receipt{TargetID: id, PostID: id}
		err = tx.Submit(id, a.ID, c.PostID, c.Draft, paid)
	case "claim":
		if err = p.Claim(a); err == nil {
			err = tx.Claim(p.ID, a.ID)
		}
	case "decide":
		if err = p.Decide(a, c.Decision); err == nil {
			err = tx.Decide(p.ID, c.Decision)
		}
		if err == nil {
			err = emit(c.Decision.Type, p.Author, "")
		}
		if err == nil && c.Decision.Type == "approved" {
			err = emit("published", p.Author, "")
		}
	case "hide":
		if err = p.Hide(a); err == nil {
			err = tx.Hide(p.ID, a.ID)
		}
	case "like", "unlike":
		var changed bool
		changed, err = tx.Like(p.ID, a.ID, c.Action == "like")
		if err == nil && changed && c.Action == "like" {
			err = emit("liked", p.Author, "")
		}
	case "comment":
		var parent *domain.Comment
		if c.CommentID != "" {
			v, e := tx.Comment(p.ID, c.CommentID)
			if e != nil {
				return result, e
			}
			parent = &v
		}
		if err = p.Comment(a, now, c.Body, parent); err != nil {
			return result, err
		}
		result.TargetID = uuid.NewString()
		err = tx.AddComment(result.TargetID, p.ID, c.CommentID, a.ID, c.Body)
		if err == nil {
			err = emit("commented", p.Author, result.TargetID)
		}
		if err == nil && parent != nil && parent.Author != p.Author {
			err = emit("replied", parent.Author, result.TargetID)
		}
	case "report", "remove":
		if c.CommentID == "" {
			return result, domain.ErrInvalid
		}
		comment, e := tx.Comment(p.ID, c.CommentID)
		if e != nil {
			return result, e
		}
		result.TargetID = c.CommentID
		if c.Action == "report" {
			if comment.Removed {
				return result, domain.ErrMissing
			}
			err = tx.Report(comment.ID, a.ID)
		} else if err = comment.Remove(a); err == nil {
			err = tx.Remove(comment.ID, a.ID)
		}
	default:
		err = domain.ErrInvalid
	}
	return result, err
}
