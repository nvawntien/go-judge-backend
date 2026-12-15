package gateway

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"go-judge-system/services/ai/internal/assistant"
)

const (
	problemPageSize = 100
	maxProblemPages = 3
)

var (
	problemSlug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	// problemKey is the canonical decimal form Learning stores for a Problem ID.
	problemKey = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
)

type problemPage struct {
	Items []struct {
		ID          int64  `json:"id"`
		Track       string `json:"track"`
		Slug        string `json:"slug"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Difficulty  string `json:"difficulty"`
		IsHidden    bool   `json:"is_hidden"`
		Tags        []struct {
			Name string `json:"name"`
		} `json:"tags"`
	} `json:"items"`
	Total int64 `json:"total"`
}

// Problems returns the learner-visible published DSA problem statements. Hints,
// examples, testcases and anything solution-shaped are never read into a Doc.
func (c *Client) Problems(ctx context.Context, cred assistant.Credential) ([]assistant.Doc, error) {
	var docs []assistant.Doc
	for page := 1; page <= maxProblemPages; page++ {
		query := url.Values{"track": {trackDSA}, "page": {strconv.Itoa(page)}, "limit": {strconv.Itoa(problemPageSize)}}
		var res problemPage
		if err := c.get(ctx, cred, "/api/v1/me/problems", query, &res); err != nil {
			if errors.Is(err, errNotFound) {
				return nil, assistant.ErrUnavailable
			}
			return nil, err
		}
		for _, p := range res.Items {
			title := strings.TrimSpace(p.Title)
			if p.Track != trackDSA || p.IsHidden || p.ID <= 0 || title == "" || len(p.Slug) > 128 || !problemSlug.MatchString(p.Slug) {
				continue
			}
			text := title + ". " + strings.TrimSpace(p.Description)
			for _, t := range p.Tags {
				text += " " + t.Name
			}
			docs = append(docs, assistant.Doc{
				Kind: assistant.KindProblem, Title: title, Text: text, Detail: p.Difficulty,
				Key: strconv.FormatInt(p.ID, 10), URL: "/problems/" + p.Slug,
			})
		}
		if len(res.Items) < problemPageSize || int64(page*problemPageSize) >= res.Total {
			break
		}
	}
	return docs, nil
}
