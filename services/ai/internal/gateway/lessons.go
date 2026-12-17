package gateway

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"go-judge-system/services/ai/internal/assistant"
)

const (
	trackDSA        = "dsa"
	maxRoadmapPages = 3
	maxRoadmaps     = 20
	maxLessons      = 300
	roadmapWorkers  = 4
)

// Roadmap and node IDs are single URL path segments (Learning domain rule).
var learningID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

var canonicalUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

const nilUUID = "00000000-0000-0000-0000-000000000000"

// isQuizID is the canonical lowercase non-nil UUID the Problem service accepts.
func isQuizID(s string) bool { return s != nilUUID && canonicalUUID.MatchString(s) }

type catalogPage struct {
	Items []struct {
		ID     string `json:"id"`
		Track  string `json:"track"`
		Access string `json:"access"`
	} `json:"items"`
	NextCursor string `json:"next_cursor"`
}

type roadmapView struct {
	ID     string `json:"id"`
	Track  string `json:"track"`
	Access string `json:"access"`
	Nodes  []roadmapNode `json:"nodes"`
}

type roadmapNode struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Prerequisites []string `json:"prerequisites"`
	Complete      bool     `json:"complete"`
	Eligible      bool     `json:"eligible"`
	Locked        bool     `json:"locked"`
	Content       *struct {
		Reading  string `json:"reading"`
		Practice []struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
		} `json:"practice"`
		Resources []struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		} `json:"resources"`
	} `json:"content"`
}

// Lessons returns the unlocked reading of every eligible node in the learner's
// full-access DSA roadmaps.
func (c *Client) Lessons(ctx context.Context, cred assistant.Credential) ([]assistant.Doc, error) {
	docs, _, err := c.LessonCatalog(ctx, cred)
	return docs, err
}

// LessonCatalog returns, from the same roadmap reads, the eligible lessons and
// the locked nodes of full-access DSA roadmaps. A locked node carries only its
// title, link and incomplete direct prerequisites, which Learning already
// shows for it; its reading, practice and resources are never read.
func (c *Client) LessonCatalog(ctx context.Context, cred assistant.Credential) ([]assistant.Doc, []assistant.LockedLink, error) {
	ids, err := c.roadmapIDs(ctx, cred)
	if err != nil {
		return nil, nil, err
	}
	results := make([]roadmapResult, len(ids))
	errs := make([]error, len(ids))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(roadmapWorkers, len(ids)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i], errs[i] = c.roadmapLessons(ctx, cred, ids[i])
			}
		}()
	}
	for i := range ids {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		if errors.Is(err, assistant.ErrUnauthorized) {
			return nil, nil, assistant.ErrUnauthorized
		}
		return nil, nil, assistant.ErrUnavailable
	}
	var docs []assistant.Doc
	var locked []assistant.LockedLink
	for _, r := range results {
		docs = append(docs, r.docs...)
		locked = append(locked, r.locked...)
	}
	return docs[:min(len(docs), maxLessons)], locked[:min(len(locked), maxLessons)], nil
}

type roadmapResult struct {
	docs   []assistant.Doc
	locked []assistant.LockedLink
}

func (c *Client) roadmapIDs(ctx context.Context, cred assistant.Credential) ([]string, error) {
	var ids []string
	after := ""
	for range maxRoadmapPages {
		query := url.Values{"track": {trackDSA}, "limit": {"50"}}
		if after != "" {
			query.Set("after", after)
		}
		var page catalogPage
		if err := c.get(ctx, cred, "/api/v1/me/learning/roadmaps", query, &page); err != nil {
			if errors.Is(err, errNotFound) {
				return nil, assistant.ErrUnavailable
			}
			return nil, err
		}
		for _, r := range page.Items {
			if r.Track == trackDSA && r.Access == "full" && learningID.MatchString(r.ID) && len(ids) < maxRoadmaps {
				ids = append(ids, r.ID)
			}
		}
		if page.NextCursor == "" || len(ids) >= maxRoadmaps {
			break
		}
		after = page.NextCursor
	}
	return ids, nil
}

func (c *Client) roadmapLessons(ctx context.Context, cred assistant.Credential, id string) (roadmapResult, error) {
	var view roadmapView
	if err := c.get(ctx, cred, "/api/v1/me/learning/roadmaps/"+url.PathEscape(id), nil, &view); err != nil {
		if errors.Is(err, errNotFound) {
			return roadmapResult{}, nil
		}
		return roadmapResult{}, err
	}
	// Only Full access counts: a teaser roadmap's nodes are locked by
	// entitlement, not prerequisites, and are never suggested.
	if view.ID != id || view.Track != trackDSA || view.Access != "full" {
		return roadmapResult{}, nil
	}
	nodes := make(map[string]roadmapNode, len(view.Nodes))
	for _, n := range view.Nodes {
		nodes[n.ID] = n
	}
	var docs []assistant.Doc
	var locked []assistant.LockedLink
	for _, n := range view.Nodes {
		if n.Locked && !n.Eligible {
			if link, ok := lockedLink(id, n, nodes); ok {
				locked = append(locked, link)
			}
			continue
		}
		title, reading := strings.TrimSpace(n.Title), ""
		if n.Content != nil {
			reading = strings.TrimSpace(n.Content.Reading)
		}
		if n.Locked || !n.Eligible || n.Content == nil || title == "" || reading == "" || !learningID.MatchString(n.ID) {
			continue
		}
		var practice, quizzes []string
		for _, p := range n.Content.Practice {
			switch {
			case p.Kind == "problem" && problemKey.MatchString(p.ID):
				practice = append(practice, p.ID)
			case p.Kind == "quiz" && isQuizID(p.ID):
				quizzes = append(quizzes, p.ID)
			}
		}
		var resources []assistant.Resource
		for _, r := range n.Content.Resources {
			if link, ok := externalLink(r.URL); ok && strings.TrimSpace(r.Title) != "" {
				resources = append(resources, assistant.Resource{Title: strings.TrimSpace(r.Title), URL: link})
			}
		}
		docs = append(docs, assistant.Doc{
			Kind: assistant.KindLesson, Title: title, Text: reading, Practice: practice,
			URL:      "/library/" + id + "/nodes/" + n.ID,
			Complete: n.Complete, Quizzes: quizzes, Resources: resources,
			Prerequisites: prerequisites(id, n, nodes),
		})
	}
	return roadmapResult{docs: docs, locked: locked}, nil
}

// lockedLink describes a node locked by incomplete prerequisites using only
// its title and the incomplete direct prerequisites from the same view.
func lockedLink(roadmap string, n roadmapNode, nodes map[string]roadmapNode) (assistant.LockedLink, bool) {
	title := strings.TrimSpace(n.Title)
	if title == "" || !learningID.MatchString(n.ID) {
		return assistant.LockedLink{}, false
	}
	missing := []assistant.Link{}
	for _, id := range n.Prerequisites {
		pre, ok := nodes[id]
		preTitle := strings.TrimSpace(pre.Title)
		if !ok || pre.Complete || preTitle == "" || !learningID.MatchString(id) {
			continue
		}
		missing = append(missing, assistant.Link{Title: preTitle, URL: "/library/" + roadmap + "/nodes/" + id})
	}
	return assistant.LockedLink{Title: title, URL: "/library/" + roadmap + "/nodes/" + n.ID, Prerequisites: missing}, true
}

// prerequisites resolves a node's direct prerequisites against the same roadmap
// view, so titles, links and completion are the learner's own Learning facts.
func prerequisites(roadmap string, n roadmapNode, nodes map[string]roadmapNode) []assistant.Prerequisite {
	var out []assistant.Prerequisite
	for _, id := range n.Prerequisites {
		pre, ok := nodes[id]
		title := strings.TrimSpace(pre.Title)
		if !ok || pre.Locked || !pre.Eligible || title == "" || !learningID.MatchString(id) {
			continue
		}
		out = append(out, assistant.Prerequisite{
			Title: title, URL: "/library/" + roadmap + "/nodes/" + id, Complete: pre.Complete,
		})
	}
	return out
}

const maxResourceURL = 2048

// externalLink accepts only absolute http(s) URLs with a host and no embedded
// credentials, mirroring Learning's own authoring rule. The URL is only ever
// returned to the learner; it is never fetched or shown to the model.
func externalLink(raw string) (string, bool) {
	if len(raw) > maxResourceURL || strings.ContainsFunc(raw, func(r rune) bool { return r <= ' ' || r == 0x7f || r == '\\' }) {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	return u.String(), true
}
