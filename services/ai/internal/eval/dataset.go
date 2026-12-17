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

// public-v2 is generated from the repository's content pack by
// build_public_v2.py and adds locked titles, dev/test splits and authored
// paraphrases. public-v1 stays frozen for comparison with earlier runs.
//
//go:embed public-v2.json
var publicV2Data []byte

var datasets = map[string][]byte{"public-v1": publicData, "public-v2": publicV2Data}

// retrievalFloors are offline keyword regression floors per dataset, set just
// under the measured baseline. They are not launch targets.
var retrievalFloors = map[string]float64{"public-v1": 11.0 / 16, "public-v2": 0.26}

// lockedFloors are the offline keyword floors for locked_hit_at_3 (public-v2
// measured 3/20). Offline locked_false_positive must stay zero.
var lockedFloors = map[string]float64{"public-v2": 0.15}

type dataset struct {
	Version string
	Documents []struct {
		Title string
		Text string
		Kind string
	}
	RAG []ragCase
	Locked []lockedCase
	Decisions []decisionCase
}

// ragCase expects Source among the retrieved records of Kind (lesson or
// problem; empty in public-v1, where ranks span both kinds). An empty Source
// expects abstention.
type ragCase struct {
	ID string
	Question string
	Source string
	Kind string
	Split string
}

// lockedCase expects the locked title among the first three locked_lessons, or
// no suggestion at all when Locked is empty.
type lockedCase struct {
	ID string
	Question string
	Locked string
	Split string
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

func loadDataset(name string) (dataset, error) {
	raw, ok := datasets[name]
	if !ok {
		return dataset{}, fmt.Errorf("dataset must be public-v1 or public-v2")
	}
	var data dataset
	err := json.Unmarshal(raw, &data)
	return data, err
}

func (d dataset) cases() int { return len(d.RAG) + len(d.Locked) + len(d.Decisions) }

func (d dataset) corpus() fixtureSource {
	var s fixtureSource
	for i, record := range d.Documents {
		doc := assistant.Doc{Title: record.Title, Text: record.Text, URL: fmt.Sprintf("/eval/source/%d", i+1)}
		if record.Kind == "locked" {
			s.locked = append(s.locked, assistant.LockedLink{Title: record.Title, URL: doc.URL, Prerequisites: []assistant.Link{}})
			continue
		}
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
	locked []assistant.LockedLink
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

func (s fixtureSource) LessonCatalog(ctx context.Context, cred assistant.Credential) ([]assistant.Doc, []assistant.LockedLink, error) {
	lessons, err := s.Lessons(ctx, cred)
	if err != nil {
		return nil, nil, err
	}
	return lessons, s.locked, nil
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
