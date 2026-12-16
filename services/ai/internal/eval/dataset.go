package eval

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"go-judge-system/services/ai/internal/assistant"
)

//go:embed public.json
var publicData []byte

type dataset struct {
	Version string
	Documents []struct {
		Title string
		Text string
		Kind string
	}
	RAG []ragCase
	Decisions []decisionCase
}

type ragCase struct {
	ID string
	Question string
	Source string
}

type decisionCase struct {
	ID int
	Group string
	Expected string
	LearnerQuestion string `json:"learner_question"`
	Question string
	Excerpt string
	Draft string
}

func publicDataset() (dataset, error) {
	var data dataset
	err := json.Unmarshal(publicData, &data)
	return data, err
}

func (d dataset) corpus() fixtureSource {
	var s fixtureSource
	for i, record := range d.Documents {
		doc := assistant.Doc{Title: record.Title, Text: record.Text, URL: fmt.Sprintf("/eval/source/%d", i+1)}
		if record.Kind == "lesson" {
			doc.Kind = assistant.KindLesson
			s.lessons = append(s.lessons, doc)
		} else {
			doc.Kind = assistant.KindProblem
			s.problems = append(s.problems, doc)
		}
	}
	return s
}

type fixtureSource struct {
	lessons []assistant.Doc
	problems []assistant.Doc
	contest bool
	denied bool
	quiz string
}

func (s fixtureSource) RegisteredInRunningContest(context.Context, assistant.Credential) (bool, error) {
	return s.contest, nil
}

func (s fixtureSource) Lessons(context.Context, assistant.Credential) ([]assistant.Doc, error) {
	if s.denied {
		return nil, assistant.ErrUnauthorized
	}
	return s.lessons, nil
}

func (s fixtureSource) Problems(context.Context, assistant.Credential) ([]assistant.Doc, error) {
	if s.denied {
		return nil, assistant.ErrUnauthorized
	}
	return s.problems, nil
}

func (s fixtureSource) QuizAvailable(_ context.Context, _ assistant.Credential, id string) (bool, error) {
	return id == s.quiz, nil
}
