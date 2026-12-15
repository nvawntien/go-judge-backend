package application

import (
	"context"
	"go-judge-system/services/discussion/internal/application/port"
	"go-judge-system/services/discussion/internal/domain"
	"strings"
	"time"
	"unicode/utf8"
)

type Reads struct {
	Posts     port.Reader
	Directory port.PublicHandles
	Now       func() time.Time
}

func (h Reads) Read(ctx context.Context, a domain.Actor, q port.Query) (port.Page, error) {
	var empty port.Page
	if q.Page < 1 || q.Page > 10000 || len(q.Text) > 128 || !utf8.ValidString(q.Text) || strings.ContainsRune(q.Text, 0) || q.Tag != "" && !domain.ValidTag(q.Tag) || q.Sort != "latest" && q.Sort != "popular" {
		return empty, domain.ErrInvalid
	}
	if q.Scope != "public" && (q.Text != "" || q.Tag != "" || q.Sort != "latest" || q.PostID != "") {
		return empty, domain.ErrInvalid
	}
	if q.PostID != "" && (!domain.ValidID(q.PostID) || q.Text != "" || q.Tag != "" || q.Sort != "latest") {
		return empty, domain.ErrInvalid
	}
	staff := false
	switch q.Scope {
	case "queue", "reports", "published":
		if !a.Staff() {
			return empty, domain.ErrDenied
		}
		staff = true
	case "history":
		if !a.SignedIn() {
			return empty, domain.ErrDenied
		}
	case "public":
	default:
		return empty, domain.ErrInvalid
	}
	if a.ID != "" && !a.SignedIn() {
		return empty, domain.ErrDenied
	}
	paid := a.Entitled(h.Now())
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	result, err := h.Posts.Read(ctx, port.Filter{Query: q, Viewer: a.ID, Premium: paid || staff})
	if err != nil {
		return empty, err
	}
	var ids []string
	seen := map[string]bool{}
	collect := func(id string) {
		if id != "" && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	for i := range result.Items {
		p := &result.Items[i]
		if p.Premium && !staff && !paid {
			*p = port.Article{ID: p.ID, Title: p.Title, Teaser: p.Teaser, Premium: true, Locked: true, Status: p.Status}
			if q.PostID != "" {
				result.Comments = nil
				result.More = false
			}
		}
		collect(p.AuthorID)
	}
	for _, c := range result.Comments {
		if !c.Removed {
			collect(c.AuthorID)
		}
	}
	if len(ids) > 0 {
		names, err := h.Directory.Visible(ctx, ids)
		if err != nil {
			return empty, domain.ErrUnavailable
		}
		for i := range result.Items {
			p := &result.Items[i]
			p.Author = names[p.AuthorID]
		}
		for i := range result.Comments {
			c := &result.Comments[i]
			if !c.Removed {
				c.Author = names[c.AuthorID]
			}
		}
	}
	if paid && !staff && !a.Entitled(h.Now()) {
		return empty, domain.ErrDenied
	}
	return result, nil
}
