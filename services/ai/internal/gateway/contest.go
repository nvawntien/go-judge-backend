package gateway

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"

	"go-judge-system/services/ai/internal/assistant"
)

const (
	contestPageSize    = 100
	maxContestPages    = 20
	maxRunningContests = 20
)

var contestID = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

type contestPage struct {
	Items []struct {
		ID    string `json:"contest_id"`
		State string `json:"state"`
	} `json:"items"`
	Total int64 `json:"total"`
}

// RegisteredInRunningContest reports whether the learner is registered in any
// contest that is running now. A missing contest route means no contest exists.
// Every page of the contest list is read; any failure, an unreadable list or
// more contests than the bounds cover is returned so the caller fails closed.
func (c *Client) RegisteredInRunningContest(ctx context.Context, cred assistant.Credential) (bool, error) {
	running, err := c.runningContests(ctx, cred)
	if err != nil {
		if errors.Is(err, errNotFound) {
			return false, nil
		}
		return false, err
	}
	for _, id := range running {
		var registration struct {
			Registered bool `json:"registered"`
		}
		err := c.get(ctx, cred, "/api/v1/contests/"+url.PathEscape(id)+"/registration", nil, &registration)
		if errors.Is(err, errNotFound) {
			continue
		}
		if err != nil {
			return false, err
		}
		if registration.Registered {
			return true, nil
		}
	}
	return false, nil
}

func (c *Client) runningContests(ctx context.Context, cred assistant.Credential) ([]string, error) {
	var running []string
	seen := map[string]bool{}
	var read int64
	for page := 1; ; page++ {
		if page > maxContestPages {
			return nil, assistant.ErrUnavailable
		}
		query := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(contestPageSize)}}
		var list contestPage
		if err := c.get(ctx, cred, "/api/v1/contests", query, &list); err != nil {
			return nil, err
		}
		for _, contest := range list.Items {
			if contest.State != "running" || seen[contest.ID] {
				continue
			}
			if !contestID.MatchString(contest.ID) || len(running) >= maxRunningContests {
				return nil, assistant.ErrUnavailable
			}
			seen[contest.ID] = true
			running = append(running, contest.ID)
		}
		read += int64(len(list.Items))
		if read >= list.Total {
			return running, nil
		}
		if len(list.Items) == 0 {
			return nil, assistant.ErrUnavailable
		}
	}
}
