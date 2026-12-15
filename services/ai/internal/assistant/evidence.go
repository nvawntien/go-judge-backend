package assistant

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
)

const (
	maxPrerequisites = 4
	maxQuizzes       = 3
	maxQuizLookups   = 6
	maxResources     = 3
	maxTitleRunes    = 120
)

// item is one numbered source. prompt is exactly what the model sees: titles,
// safe metadata and, for lessons and problems, an excerpt. URLs stay in block.
type item struct {
	block   Block
	prompt  string
	excerpt string
	citable bool
}

// evidence is the request-scoped set of sources the model may name. It is built
// from the learner's own authorized records and discarded after the response.
type evidence struct {
	items []item
	byID  map[string]item
}

func (e *evidence) add(it item) {
	e.items = append(e.items, it)
	e.byID[it.block.ID] = it
}

func (e *evidence) blocks() []Block {
	out := make([]Block, len(e.items))
	for i, it := range e.items {
		out[i] = it.block
	}
	return out
}

func (e *evidence) prompt() string {
	var b strings.Builder
	for _, it := range e.items {
		b.WriteString(it.prompt)
	}
	return b.String()
}

// supplements lists the sources that are not citable (prerequisites, quizzes
// and references) in evidence order, for answers that carry no model output.
func (e *evidence) supplements() []Block {
	out := []Block{}
	for _, it := range e.items {
		if !it.citable {
			out = append(out, it.block)
		}
	}
	return out
}

// resolve maps model-chosen IDs to their blocks. Every ID must exist, must not
// be in seen, which records the IDs already used in this answer, and, when
// citable is set, must name a source that carries readable content.
func (e *evidence) resolve(ids []string, citable bool, seen map[string]bool) ([]Block, error) {
	out := make([]Block, 0, len(ids))
	for _, id := range ids {
		it, ok := e.byID[id]
		if !ok || seen[id] || (citable && !it.citable) {
			return nil, errUnusable
		}
		seen[id] = true
		out = append(out, it.block)
	}
	return out, nil
}

// gather applies the read-only lookups to the selected lessons and problems:
// lesson progress and prerequisites and external references come from the
// Learning response already read, and quizzes are verified against the Problem
// service with the learner's credential. Each lookup is bounded. Only a
// rejected credential is an error; an unreadable quiz is simply left out.
func (s *Service) gather(ctx context.Context, cred Credential, lessons, problems []scored) (*evidence, error) {
	ev := &evidence{byID: map[string]item{}}
	for i, l := range lessons {
		id := fmt.Sprintf("L%d", i+1)
		text := excerpt(l.doc.Text)
		done := l.doc.Complete
		ev.add(item{
			block:   Block{ID: id, Kind: BlockLesson, Title: title(l.doc.Title), URL: l.doc.URL},
			prompt:  fmt.Sprintf("[%s] %s (%s)\n%s\n\n", id, oneLine(l.doc.Title), progressWord(done), text),
			excerpt: text,
			citable: true,
		})
	}
	for i, p := range problems {
		id := fmt.Sprintf("P%d", i+1)
		text := excerpt(p.doc.Text)
		ev.add(item{
			block:   Block{ID: id, Kind: BlockProblem, Title: title(p.doc.Title), URL: p.doc.URL},
			prompt:  fmt.Sprintf("[%s] %s (%s)\n%s\n\n", id, oneLine(p.doc.Title), oneLine(p.doc.Detail), text),
			excerpt: text,
			citable: true,
		})
	}
	addPrerequisites(ev, lessons)
	if err := s.addQuizzes(ctx, cred, ev, lessons); err != nil {
		return nil, err
	}
	addResources(ev, lessons)
	return ev, nil
}

func addPrerequisites(ev *evidence, lessons []scored) {
	seen := map[string]bool{}
	n := 0
	for i, l := range lessons {
		for _, p := range l.doc.Prerequisites {
			if n == maxPrerequisites {
				return
			}
			if seen[p.URL] {
				continue
			}
			seen[p.URL] = true
			n++
			id, done := fmt.Sprintf("R%d", n), p.Complete
			ev.add(item{
				block:  Block{ID: id, Kind: BlockPrerequisite, Title: title(p.Title), URL: p.URL, Completed: &done},
				prompt: fmt.Sprintf("[%s] %s (prerequisite of [L%d], %s)\n\n", id, oneLine(p.Title), i+1, progressWord(done)),
			})
		}
	}
}

func addResources(ev *evidence, lessons []scored) {
	seen := map[string]bool{}
	n := 0
	for i, l := range lessons {
		for _, r := range l.doc.Resources {
			if n == maxResources {
				return
			}
			if seen[r.URL] {
				continue
			}
			seen[r.URL] = true
			n++
			id := fmt.Sprintf("E%d", n)
			ev.add(item{
				block:  Block{ID: id, Kind: BlockResource, Title: title(r.Title), URL: r.URL},
				prompt: fmt.Sprintf("[%s] %s (external reference from [L%d])\n\n", id, oneLine(r.Title), i+1),
			})
		}
	}
}

type quizCandidate struct {
	id     string
	lesson int
	ok     bool
	err    error
}

// addQuizzes checks at most maxQuizLookups quizzes the selected lessons link,
// concurrently, and keeps the first maxQuizzes the learner can open.
func (s *Service) addQuizzes(ctx context.Context, cred Credential, ev *evidence, lessons []scored) error {
	var candidates []*quizCandidate
	seen := map[string]bool{}
	for i, l := range lessons {
		for _, id := range l.doc.Quizzes {
			if len(candidates) < maxQuizLookups && !seen[id] {
				seen[id] = true
				candidates = append(candidates, &quizCandidate{id: id, lesson: i})
			}
		}
	}
	var wg sync.WaitGroup
	for _, c := range candidates {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.ok, c.err = s.source.QuizAvailable(ctx, cred, c.id)
		}()
	}
	wg.Wait()
	n := 0
	for _, c := range candidates {
		if errors.Is(c.err, ErrUnauthorized) {
			return ErrUnauthorized
		}
		if c.err != nil || !c.ok || n == maxQuizzes {
			continue
		}
		n++
		id, parent := fmt.Sprintf("Q%d", n), lessons[c.lesson].doc
		ev.add(item{
			block:  Block{ID: id, Kind: BlockQuiz, Title: title("Quiz: " + parent.Title), URL: "/quizzes/" + c.id},
			prompt: fmt.Sprintf("[%s] Practice quiz linked from [L%d]; its questions are not shown\n\n", id, c.lesson+1),
		})
	}
	return nil
}

func progressWord(done bool) string {
	if done {
		return "completed"
	}
	return "not completed"
}

// oneLine keeps a title on one prompt line and free of email addresses.
func oneLine(s string) string { return redact(strings.Join(strings.Fields(s), " ")) }

// title bounds a display title; the UI renders it as plain text.
func title(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxTitleRunes {
		return string(r[:maxTitleRunes])
	}
	return s
}
