// Package rankings combines a single score-owner snapshot with current public identities.
package rankings

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

const MaxCandidates = 10000
const Size = 20

type Metric string

const (
	ELO    Metric = "elo"
	XP     Metric = "xp"
	Solved Metric = "solved"
)

var ErrUnavailable = errors.New("ranking unavailable")

type Score struct {
	ID    string
	Value int64
}
type Source interface {
	Scores(context.Context, Metric) ([]Score, error)
}
type Directory interface {
	Visible(context.Context, []string) (map[string]string, error)
}
type Entry struct {
	Rank     int    `json:"rank"`
	Username string `json:"username"`
	Score    int64  `json:"score"`
}
type Page struct {
	Items []Entry `json:"items"`
	Page  int     `json:"page"`
	Total int     `json:"total"`
	Mine  *Entry  `json:"mine,omitempty"`
}
type Board struct {
	Source    Source
	Directory Directory
}

func ValidID(id string) bool {
	u, err := uuid.Parse(id)
	return err == nil && u != uuid.Nil && u.String() == id
}
func (b Board) Read(ctx context.Context, m Metric, page int, actor string) (Page, error) {
	if page < 1 || page > MaxCandidates/Size || b.Source == nil || b.Directory == nil || (actor != "" && !ValidID(actor)) {
		return Page{}, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	scores, err := b.Source.Scores(ctx, m)
	if err != nil || len(scores) > MaxCandidates {
		return Page{}, ErrUnavailable
	}
	result := Page{Page: page, Items: []Entry{}}
	if len(scores) == 0 {
		return result, nil
	}
	ids := make([]string, 0, len(scores))
	wanted := make(map[string]bool, len(scores))
	for _, s := range scores {
		if !ValidID(s.ID) || wanted[s.ID] || s.Value > 9007199254740991 || s.Value < -9007199254740991 {
			return Page{}, ErrUnavailable
		}
		wanted[s.ID] = true
		ids = append(ids, s.ID)
	}
	handles, err := b.Directory.Visible(ctx, ids)
	if err != nil {
		return Page{}, ErrUnavailable
	}
	for id, h := range handles {
		if !wanted[id] || h == "" || len(h) > 255 || strings.TrimSpace(h) != h {
			return Page{}, ErrUnavailable
		}
	}
	sort.Slice(scores, func(i, j int) bool {
		a, c := scores[i], scores[j]
		if a.Value != c.Value {
			return a.Value > c.Value
		}
		if handles[a.ID] != handles[c.ID] {
			return handles[a.ID] < handles[c.ID]
		}
		return a.ID < c.ID
	})
	var last int64
	rank := 0
	for _, s := range scores {
		h, ok := handles[s.ID]
		if !ok {
			continue
		}
		result.Total++
		if result.Total == 1 || s.Value != last {
			rank = result.Total
			last = s.Value
		}
		row := Entry{rank, h, s.Value}
		if s.ID == actor {
			result.Mine = &row
		}
		if result.Total > (page-1)*Size && result.Total <= page*Size {
			result.Items = append(result.Items, row)
		}
	}
	return result, nil
}
