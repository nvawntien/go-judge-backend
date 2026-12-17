package domain

import (
	"errors"
	"go-judge-system/pkg/contestwindow"
	"slices"
	"time"
)

var ErrStandingsEvidence = errors.New("invalid contest standings evidence")

// StandingsInput contains the current authoritative attempt of each committed,
// admitted submission. Pending attempts have an empty Verdict. The caller must
// reconcile these snapshots with Submission before treating results as final.
type StandingsInput struct {
	StartsAt     time.Time
	EndsAt       time.Time
	ProblemIDs   []int64
	Participants []string
	Submissions  []StandingSubmission
}

type StandingSubmission struct {
	SubmissionID    int64
	ProblemID       int64
	UserID          string
	AttemptID       string
	AttemptRevision int64
	AdmittedAt      time.Time
	Verdict         string
}

type ProblemStanding struct {
	ProblemID      int64
	Solved         bool
	WrongAttempts  int
	Pending        int
	PenaltyMinutes int64
}

type Standing struct {
	Rank           int
	UserID         string
	Solved         int
	PenaltyMinutes int64
	Problems       []ProblemStanding
}

// CalculateStandings is independent of broker arrival order and verdict finish
// time. It does not establish finalization or rating eligibility.
func CalculateStandings(input StandingsInput) ([]Standing, error) {
	if input.StartsAt.IsZero() || !contestwindow.Valid(input.EndsAt.Sub(input.StartsAt)) || len(input.ProblemIDs) != 4 {
		return nil, ErrStandingsEvidence
	}
	problems := make(map[int64]int, len(input.ProblemIDs))
	for i, id := range input.ProblemIDs {
		if _, duplicate := problems[id]; id <= 0 || duplicate {
			return nil, ErrStandingsEvidence
		}
		problems[id] = i
	}
	rows := make([]Standing, 0, len(input.Participants))
	participants := make(map[string]int, len(input.Participants))
	for _, userID := range input.Participants {
		if _, duplicate := participants[userID]; !IsCanonicalUUID(userID) || duplicate {
			return nil, ErrStandingsEvidence
		}
		participants[userID] = len(rows)
		row := Standing{UserID: userID, Problems: make([]ProblemStanding, len(input.ProblemIDs))}
		for i, id := range input.ProblemIDs {
			row.Problems[i].ProblemID = id
		}
		rows = append(rows, row)
	}

	// Work on a copy: caller-owned snapshots are also used for reconciliation.
	submissions := slices.Clone(input.Submissions)
	slices.SortFunc(submissions, func(a, b StandingSubmission) int {
		if c := a.AdmittedAt.Compare(b.AdmittedAt); c != 0 {
			return c
		}
		if a.SubmissionID < b.SubmissionID {
			return -1
		}
		if a.SubmissionID > b.SubmissionID {
			return 1
		}
		return 0
	})
	seen := make(map[int64]StandingSubmission, len(submissions))
	for _, submission := range submissions {
		participant, registered := participants[submission.UserID]
		problem, selected := problems[submission.ProblemID]
		if !registered || !selected || submission.SubmissionID <= 0 ||
			!IsCanonicalUUID(submission.AttemptID) || submission.AttemptRevision <= 0 ||
			submission.AdmittedAt.Before(input.StartsAt) || !submission.AdmittedAt.Before(input.EndsAt) ||
			!standingVerdict(submission.Verdict) {
			return nil, ErrStandingsEvidence
		}
		if previous, duplicate := seen[submission.SubmissionID]; duplicate {
			if !sameStandingSubmission(previous, submission) {
				return nil, ErrStandingsEvidence
			}
			continue
		}
		seen[submission.SubmissionID] = submission
		row := &rows[participant]
		score := &row.Problems[problem]
		if score.Solved {
			continue
		}
		switch submission.Verdict {
		case "":
			score.Pending++
		case "accepted":
			elapsed := int64(submission.AdmittedAt.Sub(input.StartsAt) / time.Minute)
			score.Solved = true
			score.PenaltyMinutes = elapsed + int64(score.WrongAttempts)*5
			row.Solved++
			row.PenaltyMinutes += score.PenaltyMinutes
		case "wrong_answer", "time_limit_exceeded", "memory_limit_exceeded", "runtime_error", "output_limit_exceeded":
			score.WrongAttempts++
		}
	}
	slices.SortFunc(rows, func(a, b Standing) int {
		if a.Solved != b.Solved {
			return b.Solved - a.Solved
		}
		if a.PenaltyMinutes < b.PenaltyMinutes {
			return -1
		}
		if a.PenaltyMinutes > b.PenaltyMinutes {
			return 1
		}
		if a.UserID < b.UserID {
			return -1
		}
		if a.UserID > b.UserID {
			return 1
		}
		return 0
	})
	for i := range rows {
		rows[i].Rank = i + 1
		if i > 0 && rows[i].Solved == rows[i-1].Solved && rows[i].PenaltyMinutes == rows[i-1].PenaltyMinutes {
			rows[i].Rank = rows[i-1].Rank
		}
	}
	return rows, nil
}

func standingVerdict(verdict string) bool {
	switch verdict {
	case "", "accepted", "wrong_answer", "time_limit_exceeded", "memory_limit_exceeded",
		"runtime_error", "output_limit_exceeded", "compilation_error", "system_error":
		return true
	default:
		return false
	}
}

func sameStandingSubmission(a, b StandingSubmission) bool {
	return a.SubmissionID == b.SubmissionID && a.ProblemID == b.ProblemID && a.UserID == b.UserID &&
		a.AttemptID == b.AttemptID && a.AttemptRevision == b.AttemptRevision &&
		a.AdmittedAt.Equal(b.AdmittedAt) && a.Verdict == b.Verdict
}
