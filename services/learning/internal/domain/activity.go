package domain

import (
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
)

var ErrActivity = errors.New("invalid activity evidence")

const Participation PracticeKind = "participation"

// Activity describes one verified success or contest participation.
// Its source and classification must come from the owning service.
type Activity struct {
	Owner              string
	EventID, UserID    uuid.UUID
	Digest             [32]byte
	Kind               PracticeKind
	ItemID, Difficulty string
	At                 time.Time
}

func (a Activity) Points() (int, error) {
	if a.EventID == uuid.Nil || a.UserID == uuid.Nil || a.Digest == [32]byte{} || a.At.IsZero() {
		return 0, ErrActivity
	}
	switch a.Kind {
	case Participation:
		if a.Owner != "contest" || a.Difficulty != "" || !canonicalActivityID(a.ItemID) {
			return 0, ErrActivity
		}
		return 0, nil
	case Quiz:
		if a.Owner != "problem" || !canonicalActivityID(a.ItemID) {
			return 0, ErrActivity
		}
		switch a.Difficulty {
		case "easy":
			return 2, nil
		case "medium":
			return 5, nil
		case "hard":
			return 10, nil
		}
	case Problem:
		id, err := strconv.ParseInt(a.ItemID, 10, 64)
		if a.Owner != "submission" || err != nil || id <= 0 || strconv.FormatInt(id, 10) != a.ItemID {
			return 0, ErrActivity
		}
		switch a.Difficulty {
		case "easy":
			return 10, nil
		case "medium":
			return 20, nil
		case "hard":
			return 40, nil
		}
	}
	return 0, ErrActivity
}

func canonicalActivityID(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id != uuid.Nil && id.String() == s
}

type Achievements struct {
	XP, Level        int64
	Current, Longest int
}

// Summarize requires one ordered UTC date per active day.
func Summarize(xp int64, days []time.Time, now time.Time) (Achievements, error) {
	if xp < 0 || now.IsZero() {
		return Achievements{}, ErrActivity
	}
	result := Achievements{XP: xp, Level: 1 + xp/100}
	today := now.UTC().Truncate(24 * time.Hour)
	var last time.Time
	for _, d := range days {
		day := d.UTC().Truncate(24 * time.Hour)
		if !day.After(last) || day.After(today) {
			return Achievements{}, ErrActivity
		}
		if day.Sub(last) == 24*time.Hour {
			result.Current++
		} else {
			result.Current = 1
		}
		result.Longest = max(result.Longest, result.Current)
		last = day
	}
	if today.Sub(last) > 24*time.Hour {
		result.Current = 0
	}
	return result, nil
}
