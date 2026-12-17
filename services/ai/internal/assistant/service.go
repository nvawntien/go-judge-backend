package assistant

import (
	"context"
	"errors"
	"sync"
)

const (
	answerRefusedSolution = "I can't provide full solutions or code for practice problems. Ask about the underlying concept and I will point you to the matching lessons."
	answerRefusedContest  = "The assistant is unavailable while you are registered in a running contest."
	answerNoMatch         = "I couldn't find a DSA lesson or problem that matches your question. Try rephrasing it or browse the library."
	answerFallback        = "The AI explanation is unavailable right now. These lessons and problems match your question:"
)

type Service struct {
	source        Source
	embedder      Embedder
	model         Model
	minSimilarity float64
}

// New wires the service. A nil model serves keyword search only.
func New(source Source, embedder Embedder, model Model, minSimilarity float64) *Service {
	if minSimilarity <= 0 {
		minSimilarity = DefaultMinSimilarity
	}
	return &Service{source: source, embedder: embedder, model: model, minSimilarity: minSimilarity}
}

func refused(answer string) Result {
	return Result{Status: StatusRefused, Answer: answer, Lessons: []Link{}, Problems: []Link{}, Citations: []Block{}, Recommendations: []Block{}, LockedLessons: []LockedLink{}}
}

func noMatch(locked []LockedLink) Result {
	return Result{Status: StatusNoMatch, Answer: answerNoMatch, Lessons: []Link{}, Problems: []Link{}, Citations: []Block{}, Recommendations: []Block{}, LockedLessons: locked}
}

// Ask answers one already-normalized question. Content is read fresh with the
// learner's own credential so every access gate is applied by its owner.
func (s *Service) Ask(ctx context.Context, cred Credential, question string) (Result, error) {
	running, err := s.source.RegisteredInRunningContest(ctx, cred)
	if err != nil {
		return Result{}, err
	}
	if running {
		return refused(answerRefusedContest), nil
	}
	// NOTE: The contest list is public. The scoped corpus reads authenticate the credential before any provider call.
	lessons, problems, locked, err := s.corpus(ctx, cred)
	if err != nil {
		return Result{}, err
	}
	allowed := false
	if s.model != nil {
		intentAllowed, err := s.model.AllowsQuestion(ctx, redact(question))
		if err == nil && !intentAllowed {
			return refused(answerRefusedSolution), nil
		}
		allowed = err == nil && intentAllowed
	}
	docs := append(lessons, problems...)
	// Locked titles are ranked with the same scorer, title only, but stay out
	// of docs so they can never become evidence, links or prompt input.
	ranked := append(append([]Doc(nil), docs...), lockedDocs(locked)...)
	all, threshold, embedded := s.score(ctx, question, ranked, allowed)
	scores := all[:len(docs)]
	lockedFloor := threshold
	if embedded {
		lockedFloor = max(threshold, LockedMinSimilarity)
	}
	suggested := selectLocked(locked, all[len(docs):], lockedFloor, bestScore(scores))
	topLessons, topProblems := selectTop(docs, scores, threshold)
	if len(topLessons)+len(topProblems) == 0 {
		return noMatch(suggested), nil
	}
	ev, err := s.gather(ctx, cred, topLessons, topProblems)
	if err != nil {
		return Result{}, err
	}
	result := Result{
		Lessons: links(topLessons), Problems: links(topProblems),
		Citations: []Block{}, Recommendations: []Block{}, LockedLessons: suggested,
	}
	if allowed {
		if out, err := s.explain(ctx, question, ev); err == nil {
			if out.abstain {
				return noMatch(suggested), nil
			}
			result.Status, result.Answer = StatusAnswered, out.answer
			result.Citations, result.Recommendations = out.citations, out.recommendations
			return result, nil
		}
	}
	result.Status, result.Answer = StatusFallback, answerFallback
	result.Recommendations = ev.supplements()
	return result, nil
}

func (s *Service) corpus(ctx context.Context, cred Credential) (lessons, problems []Doc, locked []LockedLink, err error) {
	var wg sync.WaitGroup
	var lessonErr, problemErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		if catalog, ok := s.source.(LessonCatalog); ok {
			lessons, locked, lessonErr = catalog.LessonCatalog(ctx, cred)
		} else {
			lessons, lessonErr = s.source.Lessons(ctx, cred)
		}
	}()
	go func() { defer wg.Done(); problems, problemErr = s.source.Problems(ctx, cred) }()
	wg.Wait()
	if err = errors.Join(lessonErr, problemErr); err != nil {
		if errors.Is(err, ErrUnauthorized) {
			return nil, nil, nil, ErrUnauthorized
		}
		return nil, nil, nil, ErrUnavailable
	}
	return lessons, problems, locked, nil
}

// score ranks by embedding similarity and falls back to keyword overlap when
// no provider is configured or it fails. The threshold matches the scorer.
func (s *Service) score(ctx context.Context, question string, docs []Doc, allowed bool) ([]float64, float64, bool) {
	if allowed && s.embedder != nil && len(docs) > 0 {
		if scores, err := s.similarities(ctx, question, docs); err == nil {
			return scores, s.minSimilarity, true
		}
	}
	return keywordScores(question, docs), MinKeywordScore, false
}

func (s *Service) similarities(ctx context.Context, question string, docs []Doc) ([]float64, error) {
	texts := make([]string, len(docs))
	for i, d := range docs {
		texts[i] = embedText(d)
	}
	question = redact(question)
	if scorer, ok := s.embedder.(DocumentScorer); ok {
		return scorer.Similarities(ctx, texts, question)
	}
	vectors, err := s.embedder.EmbedDocuments(ctx, texts)
	if err != nil {
		return nil, err
	}
	query, err := s.embedder.EmbedQuery(ctx, question)
	if err != nil {
		return nil, err
	}
	scores := make([]float64, len(docs))
	for i := range docs {
		scores[i] = cosine(query, vectors[i])
	}
	return scores, nil
}

func links(items []scored) []Link {
	out := make([]Link, len(items))
	for i, it := range items {
		out[i] = Link{Title: it.doc.Title, URL: it.doc.URL}
	}
	return out
}
