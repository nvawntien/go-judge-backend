package assistant

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// MinKeywordScore is the share of question terms a document must cover.
	MinKeywordScore = 0.5
	// DefaultMinSimilarity suits multilingual embedding models.
	DefaultMinSimilarity = 0.35
	// selectionRatio drops candidates far below the best match.
	selectionRatio = 0.7
	maxPerKind     = 3
	embedTextRunes = 1500
	// LockedMinSimilarity is the stricter embedding floor for title-only locked
	// suggestions, and lockedMargin keeps them within reach of the best eligible
	// match. Both were tuned on the public-v2 dev split (evaluation.md).
	LockedMinSimilarity = 0.45
	lockedMargin        = 0.10
)

var stopwords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an the and or of to in on for with is are was be do does how what why when which who
		can i me my you your it this that about explain tell give show please use used using vs
		la va cua cho cac nhung mot duoc khong co thi nao sao gi nhu the nay do hay voi trong khi tu den ve bai toan giai thich`) {
		stopwords[w] = true
	}
}

// terms folds, splits and lightly stems text into comparable tokens.
func terms(s string) []string {
	fields := strings.FieldsFunc(fold(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	out := fields[:0]
	for _, f := range fields {
		if utf8.RuneCountInString(f) < 2 || stopwords[f] {
			continue
		}
		out = append(out, stem(f))
	}
	return out
}

func stem(w string) string {
	for _, suffix := range []string{"ing", "es", "ed", "s"} {
		if len(w) > len(suffix)+3 && strings.HasSuffix(w, suffix) {
			return strings.TrimSuffix(w, suffix)
		}
	}
	return w
}

// keywordScores returns the weighted share of distinct question terms found in
// each document: title hits count fully, body hits partly.
func keywordScores(question string, docs []Doc) []float64 {
	query := map[string]bool{}
	for _, t := range terms(question) {
		query[t] = true
	}
	scores := make([]float64, len(docs))
	if len(query) == 0 {
		return scores
	}
	for i, d := range docs {
		title, body := map[string]bool{}, map[string]bool{}
		for _, t := range terms(d.Title) {
			title[t] = true
		}
		for _, t := range terms(d.Text) {
			body[t] = true
		}
		var sum float64
		for t := range query {
			switch {
			case title[t]:
				sum++
			case body[t]:
				sum += 0.7
			}
		}
		scores[i] = sum / float64(len(query))
	}
	return scores
}

func cosine(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func embedText(d Doc) string {
	text := redact(d.Title + "\n" + d.Text)
	if utf8.RuneCountInString(text) > embedTextRunes {
		text = string([]rune(text)[:embedTextRunes])
	}
	return text
}

type scored struct {
	doc   Doc
	score float64
}

// selectTop keeps the best documents of each kind that clear the threshold
// and sit near the best match, lessons first in the model's evidence. Problems
// a selected lesson links come before independent hits, which keep their rank.
// Links resolve only against the learner's visible problems in docs.
func selectTop(docs []Doc, scores []float64, threshold float64) (lessons, problems []scored) {
	lessons, problems = selectScored(docs, scores, threshold)
	if len(lessons) == 0 {
		return lessons, problems
	}
	visible := map[string]Doc{}
	for _, d := range docs {
		if d.Kind == KindProblem && d.Key != "" {
			visible[d.Key] = d
		}
	}
	var merged []scored
	seen := map[string]bool{}
	add := func(s scored) {
		if len(merged) < maxPerKind && !seen[s.doc.URL] {
			seen[s.doc.URL] = true
			merged = append(merged, s)
		}
	}
	for _, l := range lessons {
		for _, key := range l.doc.Practice {
			if d, ok := visible[key]; ok {
				add(scored{d, l.score})
			}
		}
	}
	for _, p := range problems {
		add(p)
	}
	return lessons, merged
}

func selectScored(docs []Doc, scores []float64, threshold float64) (lessons, problems []scored) {
	var all []scored
	for i, d := range docs {
		if scores[i] >= threshold {
			all = append(all, scored{d, scores[i]})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].score > all[j].score })
	if len(all) == 0 {
		return nil, nil
	}
	floor := all[0].score * selectionRatio
	for _, s := range all {
		if s.score < floor {
			break
		}
		if s.doc.Kind == KindLesson && len(lessons) < maxPerKind {
			lessons = append(lessons, s)
		}
		if s.doc.Kind == KindProblem && len(problems) < maxPerKind {
			problems = append(problems, s)
		}
	}
	return lessons, problems
}

// lockedDocs ranks locked lessons by title alone. The Doc values exist only
// for scoring and are never passed to selection, evidence or a prompt.
func lockedDocs(locked []LockedLink) []Doc {
	docs := make([]Doc, len(locked))
	for i, l := range locked {
		docs[i] = Doc{Kind: KindLesson, Title: l.Title}
	}
	return docs
}

// bestScore is the highest eligible score, or zero when there is none.
func bestScore(scores []float64) float64 {
	best := 0.0
	for _, sc := range scores {
		best = max(best, sc)
	}
	return best
}

// selectLocked keeps up to maxPerKind locked lessons that clear threshold, come
// within lockedMargin of the best eligible score and sit near the best locked
// match.
func selectLocked(locked []LockedLink, scores []float64, threshold, bestEligible float64) []LockedLink {
	type hit struct {
		link  LockedLink
		score float64
	}
	var hits []hit
	for i, l := range locked {
		if scores[i] >= threshold && scores[i] >= bestEligible-lockedMargin {
			hits = append(hits, hit{l, scores[i]})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := []LockedLink{}
	seen := map[string]bool{}
	for _, h := range hits {
		if len(out) == maxPerKind || h.score < hits[0].score*selectionRatio {
			break
		}
		if seen[h.link.URL] {
			continue
		}
		seen[h.link.URL] = true
		if h.link.Prerequisites == nil {
			h.link.Prerequisites = []Link{}
		}
		out = append(out, h.link)
	}
	return out
}
