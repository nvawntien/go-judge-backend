package assistant

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNormalizeQuestion(t *testing.T) {
	got, err := NormalizeQuestion("  how\tdoes \n binary   search work?  ")
	if err != nil || got != "how does binary search work?" {
		t.Fatalf("got %q, %v", got, err)
	}
	for name, raw := range map[string]string{
		"short":   "hi",
		"long":    strings.Repeat("a", MaxQuestionRunes+1),
		"control": "binary\x00search",
		"format":  "binary‮search",
		"utf8":    "binary \xff search",
		"blank":   "     ",
	} {
		if _, err := NormalizeQuestion(raw); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := NormalizeQuestion(strings.Repeat("ế", MaxQuestionRunes)); err != nil {
		t.Errorf("limit counts runes, not bytes: %v", err)
	}
}

func TestKeywordRankingEnglishAndVietnamese(t *testing.T) {
	docs := []Doc{
		{Kind: KindLesson, Title: "Binary Search", Text: "Halve a sorted array each step."},
		{Kind: KindLesson, Title: "Tìm kiếm nhị phân", Text: "Chia đôi mảng đã sắp xếp."},
		{Kind: KindLesson, Title: "Graph Traversal", Text: "Breadth first search visits neighbours."},
	}
	scores := keywordScores("how does binary search work", docs)
	if scores[0] < MinKeywordScore || scores[2] >= scores[0] {
		t.Fatalf("english scores %v", scores)
	}
	scores = keywordScores("tim kiem nhi phan", docs)
	if scores[1] < MinKeywordScore || scores[0] >= MinKeywordScore {
		t.Fatalf("vietnamese scores %v", scores)
	}
	if scores = keywordScores("quantum gravity", docs); scores[0] != 0 || scores[1] != 0 || scores[2] != 0 {
		t.Fatalf("unrelated scores %v", scores)
	}
}

func TestSelectTopKeepsNearBestPerKind(t *testing.T) {
	docs := []Doc{
		{Kind: KindLesson, Title: "a"}, {Kind: KindLesson, Title: "b"},
		{Kind: KindProblem, Title: "p"}, {Kind: KindLesson, Title: "weak"},
	}
	lessons, problems := selectTop(docs, []float64{0.9, 0.8, 0.7, 0.4}, 0.35)
	if len(lessons) != 2 || len(problems) != 1 {
		t.Fatalf("lessons=%d problems=%d", len(lessons), len(problems))
	}
	if l, p := selectTop(docs, []float64{0.1, 0.2, 0.3, 0.1}, 0.35); l != nil || p != nil {
		t.Fatal("weak evidence selected")
	}
}

func TestSelectTopPrefersLinkedProblemsAndKeepsIndependentRank(t *testing.T) {
	problem := func(key string) Doc { return Doc{Kind: KindProblem, Key: key, URL: "/p/" + key} }
	docs := []Doc{
		{Kind: KindLesson, Title: "lesson", Practice: []string{"7", "8", "7", "404"}},
		problem("1"), problem("2"), problem("7"), problem("8"),
	}
	_, problems := selectTop(docs, []float64{0.9, 0.85, 0.8, 0.1, 0.1}, 0.35)
	var got []string
	for _, p := range problems {
		got = append(got, p.doc.Key)
	}
	if !slices.Equal(got, []string{"7", "8", "1"}) {
		t.Fatalf("linked first, then independent hits in rank order, bounded: %v", got)
	}
}

func TestValidateAnswerRejectsCodeAndLinks(t *testing.T) {
	for _, bad := range []string{"", "see ```code```", "visit https://example.com", strings.Repeat("x", maxAnswerRunes+1)} {
		if _, err := validateAnswer(bad); err == nil {
			t.Errorf("accepted %.20q", bad)
		}
	}
	if got, err := validateAnswer("  Binary search halves the range.  "); err != nil || got != "Binary search halves the range." {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestRedactEmail(t *testing.T) {
	if got := redact("mail me at a.b+c@example.com about heaps"); got != "mail me at [email] about heaps" {
		t.Fatal(got)
	}
}

func TestLimiterWindow(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(2, time.Minute, func() time.Time { return now })
	for range 2 {
		if _, ok := l.Allow("u"); !ok {
			t.Fatal("blocked early")
		}
	}
	wait, ok := l.Allow("u")
	if ok || wait != time.Minute {
		t.Fatalf("ok=%v wait=%v", ok, wait)
	}
	if _, ok := l.Allow("other"); !ok {
		t.Fatal("keys must be independent")
	}
	now = now.Add(time.Minute)
	if _, ok := l.Allow("u"); !ok {
		t.Fatal("window did not reset")
	}
}

func TestSelectLockedAppliesFloorAndMarginToBestEligible(t *testing.T) {
	lock := func(title string) LockedLink { return LockedLink{Title: title, URL: "/l/" + title} }
	locked := []LockedLink{lock("strong"), lock("near"), lock("weak"), lock("strong")}
	titles := func(ls []LockedLink) []string {
		var out []string
		for _, l := range ls {
			out = append(out, l.Title)
			if l.Prerequisites == nil {
				t.Fatalf("prerequisites must be an empty array: %+v", l)
			}
		}
		return out
	}
	if got := titles(selectLocked(locked, []float64{0.8, 0.6, 0.4, 0.8}, LockedMinSimilarity, 0.5)); !slices.Equal(got, []string{"strong", "near"}) {
		t.Fatalf("floor, relative ratio and duplicate URL: %v", got)
	}
	if got := selectLocked(locked, []float64{0.8, 0.6, 0.4, 0.8}, LockedMinSimilarity, 0.95); len(got) != 0 {
		t.Fatalf("a much stronger eligible match must suppress locked suggestions: %+v", got)
	}
	if got := selectLocked(locked, []float64{0.44, 0.3, 0.2, 0.1}, LockedMinSimilarity, 0); len(got) != 0 {
		t.Fatalf("below the locked floor: %+v", got)
	}
}
