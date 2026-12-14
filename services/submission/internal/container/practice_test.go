package container

import (
	"context"
	"net/http"
	"testing"

	"go-judge-system/services/submission/internal/application/dto"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/domain"
)

// These ports deny every operation; composition tests do not substitute for
// authenticated owning metadata, actual SQL capture or deployed acceptance.
type unavailablePracticeProblem struct{ calls int }

func (p *unavailablePracticeProblem) GetProblem(context.Context, int64, dto.ProblemActor) (dto.ProblemMetadata, error) {
	p.calls++
	return dto.ProblemMetadata{}, domain.ErrProblemServiceUnavailable
}
func (*unavailablePracticeProblem) GetTestCaseMetadata(context.Context, int64) (dto.ProblemTestCaseMetadata, error) {
	panic("unavailable metadata must stop before testcases")
}

type unusedPracticeCooldown struct{}

func (*unusedPracticeCooldown) Acquire(context.Context, string, int64) (outbound.SubmissionCooldownResult, error) {
	panic("unavailable metadata must stop before cooldown")
}

func practiceBootDependencies(contest ContestParticipationDependencies) PracticeCreditDependencies {
	return PracticeCreditDependencies{Problems: &unavailablePracticeProblem{}, Cooldown: &unusedPracticeCooldown{}, EventHub: contest.EventHub}
}

func TestPracticeCreditBootDoesNotRequireContestRuntime(t *testing.T) {
	app, contest, state, _ := contestBootFixture(t)
	deps := practiceBootDependencies(contest)
	oldRelay, oldConsumer := app.OutboxRelay, app.ResultConsumer
	graph, err := app.ConfigurePracticeCredit(deps)
	if err != nil {
		t.Fatal(err)
	}
	if graph.Submit == nil || graph.ApplyJudgeResult == nil || graph.History == nil || graph.JudgedRegistry == nil || graph.JudgedStore == nil {
		t.Fatal("incomplete Practice graph")
	}
	if app.OutboxRelay != oldRelay || app.ResultConsumer == oldConsumer || state.queries.Load() != 0 || state.begins.Load() != 0 {
		t.Fatal("boot changed normal job relay or performed database IO")
	}
	if _, err := app.ConfigureContestParticipation(contest); err == nil {
		t.Fatal("Contest graph replaced Practice graph")
	}
	url := serveContestBoot(t, app.Router)
	if status := submitContestBoot(t, url, contestBootPayload); status != http.StatusServiceUnavailable {
		t.Fatalf("Contest request reached ordinary Practice path: %d", status)
	}
	if deps.Problems.(*unavailablePracticeProblem).calls != 0 || state.queries.Load() != 0 {
		t.Fatal("Contest request used Practice dependencies")
	}
	if status := submitContestBoot(t, url, `{"problem_id":42,"language":"GO","source_code":"practice"}`); status != http.StatusServiceUnavailable {
		t.Fatalf("unavailable owning metadata did not fail closed: %d", status)
	}
	if deps.Problems.(*unavailablePracticeProblem).calls != 1 || state.queries.Load() != 0 {
		t.Fatal("ordinary request did not use owning metadata before persistence")
	}
}

func TestPracticeCreditBootRejectsUnsafeOrLateReplacement(t *testing.T) {
	for _, name := range []string{"missing primary", "typed nil metadata", "missing cooldown", "missing hub", "missing relay", "missing producer", "missing consumer", "after route setup", "already started", "Contest configured"} {
		t.Run(name, func(t *testing.T) {
			app, contest, state, _ := contestBootFixture(t)
			deps := practiceBootDependencies(contest)
			switch name {
			case "missing primary":
				app.Database = nil
			case "typed nil metadata":
				var absent *unavailablePracticeProblem
				deps.Problems = absent
			case "missing cooldown":
				deps.Cooldown = nil
			case "missing hub":
				deps.EventHub = nil
			case "missing relay":
				app.OutboxRelay = nil
			case "missing producer":
				app.KafkaProducer = nil
			case "missing consumer":
				app.KafkaConsumer = nil
			case "after route setup":
				app.Router.SetupRoutes()
			case "already started":
				app.started = true
			case "Contest configured":
				if _, err := app.ConfigureContestParticipation(contest); err != nil {
					t.Fatal(err)
				}
			}
			oldRelay, oldConsumer := app.OutboxRelay, app.ResultConsumer
			if _, err := app.ConfigurePracticeCredit(deps); err == nil {
				t.Fatal("unsafe or late configuration succeeded")
			}
			if app.OutboxRelay != oldRelay || app.ResultConsumer != oldConsumer || state.queries.Load() != 0 || state.begins.Load() != 0 {
				t.Fatal("failed registration changed components or queried storage")
			}
		})
	}
	var app *App
	if _, err := app.ConfigurePracticeCredit(PracticeCreditDependencies{}); err == nil {
		t.Fatal("nil app accepted")
	}
}

func TestCombinedGraphKeepsSingleContestConsumerAndPracticeHistory(t *testing.T) {
	app, deps, _, _ := contestBootFixture(t)
	practice := practiceBootDependencies(deps)
	deps.Evidence = &PracticeEvidence{Problems: practice.Problems, Cooldown: practice.Cooldown}
	old := app.ResultConsumer
	graph, err := app.ConfigureContestParticipation(deps)
	if err != nil {
		t.Fatal(err)
	}
	if graph.History == nil || graph.Operations == nil || graph.JudgedStore == nil || graph.Finalization == nil || app.ResultConsumer == nil || app.ResultConsumer == old {
		t.Fatal("combined graph incomplete")
	}
	selected := app.ResultConsumer
	if _, err := app.ConfigurePracticeCredit(practice); err == nil || app.ResultConsumer != selected {
		t.Fatal("second consumer replaced combined graph")
	}
}
