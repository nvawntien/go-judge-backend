package domain

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"
)

const (
	standingUserA   = "a0000000-0000-4000-8000-000000000001"
	standingUserB   = "a0000000-0000-4000-8000-000000000002"
	standingUserC   = "a0000000-0000-4000-8000-000000000003"
	standingAttempt = "b0000000-0000-4000-8000-000000000001"
)

func standingsFixture() StandingsInput {
	start := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	return StandingsInput{StartsAt: start, EndsAt: start.Add(90 * time.Minute),
		ProblemIDs: []int64{1, 2, 3, 4}, Participants: []string{standingUserC, standingUserB, standingUserA}}
}

func scoreSubmission(input StandingsInput, id int64, user string, problem int64, minute time.Duration, verdict string) StandingSubmission {
	return StandingSubmission{SubmissionID: id, UserID: user, ProblemID: problem,
		AttemptID: standingAttempt, AttemptRevision: 1, AdmittedAt: input.StartsAt.Add(minute * time.Minute), Verdict: verdict}
}

func TestStandingsPenaltyVerdictsAndUnsolvedProblems(t *testing.T) {
	for _, verdict := range []string{"wrong_answer", "time_limit_exceeded", "memory_limit_exceeded", "runtime_error", "output_limit_exceeded", "compilation_error", "system_error", ""} {
		t.Run(verdict, func(t *testing.T) {
			input := standingsFixture()
			input.Submissions = []StandingSubmission{
				scoreSubmission(input, 1, standingUserA, 1, 1, verdict),
				scoreSubmission(input, 2, standingUserA, 1, 10, "accepted"),
				scoreSubmission(input, 3, standingUserA, 2, 1, "wrong_answer"),
				scoreSubmission(input, 4, standingUserA, 1, 11, "wrong_answer"),
				scoreSubmission(input, 5, standingUserA, 1, 12, "accepted"),
			}
			rows, err := CalculateStandings(input)
			if err != nil {
				t.Fatal(err)
			}
			want := int64(15)
			if verdict == "compilation_error" || verdict == "system_error" || verdict == "" {
				want = 10
			}
			if rows[0].UserID != standingUserA || rows[0].Solved != 1 || rows[0].PenaltyMinutes != want || rows[0].Problems[1].PenaltyMinutes != 0 {
				t.Fatalf("standings = %+v, want one solve and penalty %d", rows, want)
			}
		})
	}
}

func TestStandingsTieRanksReplayAndArrivalOrder(t *testing.T) {
	input := standingsFixture()
	input.Submissions = []StandingSubmission{
		scoreSubmission(input, 4, standingUserB, 1, 10, "accepted"),
		scoreSubmission(input, 3, standingUserA, 1, 10, "accepted"),
		scoreSubmission(input, 2, standingUserA, 1, 11, "accepted"),
		scoreSubmission(input, 1, standingUserC, 1, 3, "wrong_answer"),
	}
	before := slices.Clone(input.Submissions)
	rows, err := CalculateStandings(input)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(input.Submissions, before) {
		t.Fatal("mutated caller snapshots")
	}
	if rows[0].UserID != standingUserA || rows[1].UserID != standingUserB || rows[0].Rank != 1 || rows[1].Rank != 1 || rows[2].Rank != 3 {
		t.Fatalf("tie ranks = %+v", rows)
	}
	slices.Reverse(input.Submissions)
	input.Submissions = append(input.Submissions, input.Submissions[0])
	replayed, err := CalculateStandings(input)
	if err != nil || !reflect.DeepEqual(rows, replayed) {
		t.Fatalf("replay = %+v, %v", replayed, err)
	}
}

func TestStandingsSolvedCountBeforePenaltyAndTrustedTime(t *testing.T) {
	input := standingsFixture()
	input.Submissions = []StandingSubmission{
		scoreSubmission(input, 1, standingUserA, 1, 80, "accepted"),
		scoreSubmission(input, 2, standingUserA, 2, 80, "accepted"),
		scoreSubmission(input, 3, standingUserB, 1, 1, "accepted"),
	}
	rows, err := CalculateStandings(input)
	if err != nil || rows[0].UserID != standingUserA || rows[0].PenaltyMinutes != 160 {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	input.Submissions = []StandingSubmission{scoreSubmission(input, 1, standingUserA, 1, 0, "accepted")}
	input.Submissions[0].AdmittedAt = input.StartsAt.Add(59*time.Second + 999999999*time.Nanosecond)
	rows, err = CalculateStandings(input)
	if err != nil || rows[0].PenaltyMinutes != 0 {
		t.Fatalf("fractional minute = %+v, %v", rows, err)
	}
	input.Submissions[0].AdmittedAt = input.EndsAt.Add(-time.Nanosecond)
	rows, err = CalculateStandings(input)
	if err != nil || rows[0].PenaltyMinutes != 89 {
		t.Fatalf("exclusive end = %+v, %v", rows, err)
	}
}

func TestStandingsRejectsInvalidOrConflictingEvidence(t *testing.T) {
	mutations := map[string]func(*StandingsInput){
		"before start":          func(i *StandingsInput) { i.Submissions[0].AdmittedAt = i.StartsAt.Add(-time.Nanosecond) },
		"at end":                func(i *StandingsInput) { i.Submissions[0].AdmittedAt = i.EndsAt },
		"unregistered":          func(i *StandingsInput) { i.Participants = nil },
		"foreign problem":       func(i *StandingsInput) { i.Submissions[0].ProblemID = 5 },
		"unknown verdict":       func(i *StandingsInput) { i.Submissions[0].Verdict = "pending" },
		"invalid attempt":       func(i *StandingsInput) { i.Submissions[0].AttemptID = "bad" },
		"invalid revision":      func(i *StandingsInput) { i.Submissions[0].AttemptRevision = 0 },
		"invalid submission":    func(i *StandingsInput) { i.Submissions[0].SubmissionID = 0 },
		"invalid participant":   func(i *StandingsInput) { i.Participants[0] = "bad" },
		"duplicate participant": func(i *StandingsInput) { i.Participants = append(i.Participants, standingUserA) },
		"duplicate problem":     func(i *StandingsInput) { i.ProblemIDs[1] = i.ProblemIDs[0] },
		"wrong window":          func(i *StandingsInput) { i.EndsAt = i.StartsAt },
		"conflicting result": func(i *StandingsInput) {
			s := i.Submissions[0]
			s.Verdict = "wrong_answer"
			i.Submissions = append(i.Submissions, s)
		},
		"conflicting binding": func(i *StandingsInput) {
			s := i.Submissions[0]
			s.ProblemID = 2
			i.Submissions = append(i.Submissions, s)
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			input := standingsFixture()
			input.Submissions = []StandingSubmission{scoreSubmission(input, 1, standingUserA, 1, 0, "accepted")}
			mutate(&input)
			if _, err := CalculateStandings(input); !errors.Is(err, ErrStandingsEvidence) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}
