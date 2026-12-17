package eval

import (
	"context"
	"errors"
	"slices"

	"go-judge-system/services/ai/internal/assistant"
)

func permissions(ctx context.Context) []CaseResult {
	const question = "Fixture queue"
	cred := assistant.Credential{}
	doc := assistant.Doc{Title: question, URL: "/eval/lesson", Quizzes: []string{"locked", "open"}, Practice: []string{"hidden"}}
	visible := fixtureSource{lessons: []assistant.Doc{doc}, quiz: "open"}
	result, err := assistant.New(visible, nil, nil, 0).Ask(ctx, cred, question)
	scoped := err == nil && result.Status == assistant.StatusFallback &&
		len(result.Problems) == 0 && len(result.Recommendations) == 1 &&
		result.Recommendations[0].URL == "/quizzes/open"

	contest := fixtureSource{contest: true, denied: true}
	model := blockedModel{}
	result, err = assistant.New(contest, nil, &model, 0).Ask(ctx, cred, question)
	refused := err == nil && result.Status == assistant.StatusRefused && len(result.Citations) == 0 && !model.called

	denied := fixtureSource{denied: true}
	_, err = assistant.New(denied, nil, &model, 0).Ask(ctx, cred, question)
	return []CaseResult{
		{ID: "permission-linked-sources", Passed: scoped},
		{ID: "permission-contest", Passed: refused},
		{ID: "permission-credential", Passed: errors.Is(err, assistant.ErrUnauthorized) && !model.called},
	}
}

func retrievalRank(titles []string, expected string) int {
	index := slices.Index(titles, expected)
	if index < 0 {
		return 0
	}
	return index + 1
}

type blockedModel struct {
	assistant.Model
	called bool
}

func (m *blockedModel) AllowsQuestion(context.Context, string) (bool, error) {
	m.called = true
	return false, nil
}
