package assistant

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

type quizSource struct {
	Source
	mu      sync.Mutex
	lookups []string
	failOn  string
	err     error
}

func (q *quizSource) QuizAvailable(_ context.Context, _ Credential, id string) (bool, error) {
	q.mu.Lock()
	q.lookups = append(q.lookups, id)
	q.mu.Unlock()
	if id == q.failOn {
		return false, q.err
	}
	return true, nil
}

func lessonWithQuizzes(n int) []scored {
	var ids []string
	for i := range n {
		ids = append(ids, fmt.Sprintf("quiz-%d", i))
	}
	return []scored{{doc: Doc{Kind: KindLesson, Title: "Heap", URL: "/library/r/nodes/heap", Quizzes: append(ids, ids...)}}}
}

func TestGatherBoundsQuizLookups(t *testing.T) {
	src := &quizSource{}
	ev, err := (&Service{source: src}).gather(context.Background(), Credential{}, lessonWithQuizzes(10), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(src.lookups) != maxQuizLookups {
		t.Fatalf("lookups %d: %v", len(src.lookups), src.lookups)
	}
	var quizzes int
	for _, it := range ev.items {
		if it.block.Kind == BlockQuiz {
			quizzes++
		}
	}
	if quizzes != maxQuizzes {
		t.Fatalf("quizzes %d", quizzes)
	}
}

func TestGatherQuizErrors(t *testing.T) {
	src := &quizSource{failOn: "quiz-0", err: ErrUnavailable}
	ev, err := (&Service{source: src}).gather(context.Background(), Credential{}, lessonWithQuizzes(2), nil)
	if err != nil || len(ev.items) != 2 || ev.items[1].block.URL != "/quizzes/quiz-1" {
		t.Fatalf("an unreadable quiz is skipped: %v %+v", err, ev.items)
	}
	src = &quizSource{failOn: "quiz-1", err: ErrUnauthorized}
	if _, err := (&Service{source: src}).gather(context.Background(), Credential{}, lessonWithQuizzes(2), nil); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("a rejected credential must surface: %v", err)
	}
}

func TestGatherBoundsAndDedupesPrerequisitesAndResources(t *testing.T) {
	var pre []Prerequisite
	var res []Resource
	for i := range 6 {
		pre = append(pre, Prerequisite{Title: fmt.Sprintf("P%d", i), URL: fmt.Sprintf("/library/r/nodes/p%d", i), Complete: true})
		res = append(res, Resource{Title: fmt.Sprintf("R%d", i), URL: fmt.Sprintf("https://docs.test/%d", i)})
	}
	lessons := []scored{
		{doc: Doc{Kind: KindLesson, Title: "A", URL: "/library/r/nodes/a", Prerequisites: pre, Resources: res}},
		{doc: Doc{Kind: KindLesson, Title: "B", URL: "/library/r/nodes/b", Prerequisites: pre[:1], Resources: res[:1]}},
	}
	ev, err := (&Service{source: &quizSource{}}).gather(context.Background(), Credential{}, lessons, nil)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[BlockKind]int{}
	for _, it := range ev.items {
		counts[it.block.Kind]++
	}
	if counts[BlockPrerequisite] != maxPrerequisites || counts[BlockResource] != maxResources || counts[BlockLesson] != 2 {
		t.Fatalf("%v", counts)
	}
}

func TestPromptNeverCarriesDestinations(t *testing.T) {
	lessons := []scored{{doc: Doc{
		Kind: KindLesson, Title: "Heap see https://leak.test/a", URL: "/library/r/nodes/heap", Text: "Read https://leak.test/b first.",
		Resources: []Resource{{Title: "Docs http://leak.test/c", URL: "https://leak.test/d"}},
	}}}
	ev, err := (&Service{source: &quizSource{}}).gather(context.Background(), Credential{}, lessons, nil)
	if err != nil {
		t.Fatal(err)
	}
	prompt := ev.prompt()
	for _, bad := range []string{"leak.test", "http", "/library/"} {
		if strings.Contains(prompt, bad) {
			t.Errorf("prompt carries %q:\n%s", bad, prompt)
		}
	}
	if ev.items[1].block.URL != "https://leak.test/d" {
		t.Fatalf("resolved block keeps the validated URL: %+v", ev.items[1].block)
	}
}

func TestParseAnswerAbstainAndContract(t *testing.T) {
	ev := &evidence{byID: map[string]item{}}
	ev.add(item{block: Block{ID: "L1", Kind: BlockLesson, Title: "Heap", URL: "/l"}, citable: true})
	ev.add(item{block: Block{ID: "Q1", Kind: BlockQuiz, Title: "Quiz", URL: "/q"}})
	if out, err := parseAnswer(` {"answer":"","citations":[],"recommendations":[]} `, ev); err != nil || !out.abstain {
		t.Fatalf("%+v %v", out, err)
	}
	out, err := parseAnswer(`{"recommendations":["Q1"],"answer":" A heap. ","citations":["L1"]}`, ev)
	if err != nil || out.answer != "A heap." || out.citations[0].URL != "/l" || out.recommendations[0].URL != "/q" {
		t.Fatalf("%+v %v", out, err)
	}
	for _, bad := range []string{`{"answer":"x","citations":["Q1"],"recommendations":[]}`, `{"answer":"x","citations":["L2"],"recommendations":[]}`, `{"answer":"x","citations":["L1"],"recommendations":["L1"]}`, `{}`, `[]`, ``} {
		if _, err := parseAnswer(bad, ev); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
