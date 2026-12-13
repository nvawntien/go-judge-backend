package domain

import (
	"errors"
	"testing"
	"time"
)

func TestStandingAttemptRejudgeRemovesPreviousSolveAndPenalty(t *testing.T) {
	input := standingsFixture()
	accepted := scoreSubmission(input, 1, standingUserA, 1, 10, "accepted")
	current, changed, err := ReconcileStandingAttempt(nil, accepted)
	if err != nil || !changed {
		t.Fatalf("initial = %+v, %t, %v", current, changed, err)
	}
	rejudge := accepted
	rejudge.AttemptID = "b0000000-0000-4000-8000-000000000002"
	rejudge.AttemptRevision = 2
	rejudge.Verdict = ""
	current, changed, err = ReconcileStandingAttempt(&current, rejudge)
	if err != nil || !changed {
		t.Fatalf("rejudge = %+v, %t, %v", current, changed, err)
	}
	input.Submissions = []StandingSubmission{current}
	rows, err := CalculateStandings(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.UserID == standingUserA && (row.Solved != 0 || row.PenaltyMinutes != 0 || row.Problems[0].Pending != 1) {
			t.Fatalf("pending rejudge retained solve: %+v", row)
		}
	}
	rejudge.Verdict = "wrong_answer"
	current, changed, err = ReconcileStandingAttempt(&current, rejudge)
	if err != nil || !changed {
		t.Fatalf("terminal = %+v, %t, %v", current, changed, err)
	}
	input.Submissions = []StandingSubmission{current, scoreSubmission(input, 2, standingUserA, 1, 20, "accepted")}
	rows, err = CalculateStandings(input)
	if err != nil || rows[0].UserID != standingUserA || rows[0].Solved != 1 || rows[0].PenaltyMinutes != 25 {
		t.Fatalf("recomputed contribution = %+v, %v", rows, err)
	}
}

func TestStandingAttemptArrivalPermutationsConverge(t *testing.T) {
	input := standingsFixture()
	old := scoreSubmission(input, 1, standingUserA, 1, 10, "accepted")
	pending := old
	pending.AttemptRevision = 2
	pending.AttemptID = "b0000000-0000-4000-8000-000000000002"
	pending.Verdict = ""
	terminal := pending
	terminal.Verdict = "wrong_answer"
	snapshots := []StandingSubmission{old, pending, terminal}
	orders := [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	for _, order := range orders {
		var current *StandingSubmission
		for _, index := range order {
			got, _, err := ReconcileStandingAttempt(current, snapshots[index])
			if err != nil {
				t.Fatalf("order %v: %v", order, err)
			}
			current = &got
		}
		if *current != terminal {
			t.Fatalf("order %v converged to %+v", order, current)
		}
		if got, changed, err := ReconcileStandingAttempt(current, terminal); err != nil || changed || got != terminal {
			t.Fatalf("duplicate = %+v, %t, %v", got, changed, err)
		}
	}
}

func TestStandingAttemptRejectsConflictingRevisionOrAdmission(t *testing.T) {
	input := standingsFixture()
	current := scoreSubmission(input, 1, standingUserA, 1, 10, "accepted")
	mutations := map[string]func(*StandingSubmission){
		"same revision other verdict":   func(s *StandingSubmission) { s.Verdict = "wrong_answer" },
		"same revision other attempt":   func(s *StandingSubmission) { s.AttemptID = "b0000000-0000-4000-8000-000000000002" },
		"same attempt changed revision": func(s *StandingSubmission) { s.AttemptRevision++ },
		"changed submission":            func(s *StandingSubmission) { s.SubmissionID++ },
		"changed participant":           func(s *StandingSubmission) { s.UserID = standingUserB },
		"changed problem":               func(s *StandingSubmission) { s.ProblemID++ },
		"changed admission time":        func(s *StandingSubmission) { s.AdmittedAt = s.AdmittedAt.Add(time.Nanosecond) },
		"unknown verdict":               func(s *StandingSubmission) { s.Verdict = "unknown" },
		"missing revision":              func(s *StandingSubmission) { s.AttemptRevision = 0 },
		"missing attempt":               func(s *StandingSubmission) { s.AttemptID = "" },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			incoming := current
			mutate(&incoming)
			if _, changed, err := ReconcileStandingAttempt(&current, incoming); !errors.Is(err, ErrStandingsEvidence) || changed {
				t.Fatalf("conflict changed=%t, err=%v", changed, err)
			}
		})
	}
	corrupt := current
	corrupt.AttemptRevision = 0
	if _, _, err := ReconcileStandingAttempt(&corrupt, current); !errors.Is(err, ErrStandingsEvidence) {
		t.Fatal(err)
	}
}
