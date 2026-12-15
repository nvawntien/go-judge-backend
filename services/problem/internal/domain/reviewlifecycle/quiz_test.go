package reviewlifecycle

import (
	"strings"
	"testing"
)

const (
	id1 = "11111111-1111-4111-8111-111111111111"
	id2 = "22222222-2222-4222-8222-222222222222"
	id3 = "33333333-3333-4333-8333-333333333333"
	id4 = "44444444-4444-4444-8444-444444444444"
	id5 = "55555555-5555-4555-8555-555555555555"
)

func TestQuizRevisionImmutable(t *testing.T) {
	options := []string{"  a ", "b", "c", "d"}
	r, err := NewQuizRevision(id1, id2, 2, "dsa", " question \n", options, 3, " explanation ")
	if err != nil {
		t.Fatal(err)
	}
	options[0] = "changed"
	copy := r.Options()
	copy[1] = "changed"
	if r.ID() != id1 || r.ContentID() != id2 || r.Number() != 2 || r.Question() != "question" || r.Options() != [4]string{"a", "b", "c", "d"} || r.CorrectOption() != 3 || r.Explanation() != "explanation" {
		t.Fatal("revision changed or normalization lost")
	}
}

func TestQuizRevisionValidation(t *testing.T) {
	type input struct {
		id, content, track, question, explanation string
		number                                    int64
		options                                   []string
		correct                                   int
	}
	valid := func() input {
		return input{id1, id2, "dsa", "question", "explanation", 1, []string{"a", "b", "c", "d"}, 1}
	}
	cases := map[string]func(*input){
		"NUL question":             func(v *input) { v.question = "a\x00b" },
		"NUL option":               func(v *input) { v.options[0] = "a\x00b" },
		"NUL explanation":          func(v *input) { v.explanation = "a\x00b" },
		"zero uuid":                func(v *input) { v.id = "00000000-0000-0000-0000-000000000000" },
		"noncanonical uuid":        func(v *input) { v.id = "11111111111141118111111111111111" },
		"malformed content":        func(v *input) { v.content = "1" },
		"zero revision":            func(v *input) { v.number = 0 },
		"negative revision":        func(v *input) { v.number = -1 },
		"unknown track":            func(v *input) { v.track = "beyond-leetcode-extra" },
		"reserved track":           func(v *input) { v.track = "system-design" },
		"blank question":           func(v *input) { v.question = " \t\n" },
		"invalid utf8":             func(v *input) { v.question = string([]byte{0xff}) },
		"invalid option utf8":      func(v *input) { v.options[0] = string([]byte{0xff}) },
		"invalid explanation utf8": func(v *input) { v.explanation = string([]byte{0xff}) },
		"missing options":          func(v *input) { v.options = nil },
		"fifth option":             func(v *input) { v.options = append(v.options, "e") },
		"duplicate after trim":     func(v *input) { v.options[3] = " a " },
		"blank option":             func(v *input) { v.options[1] = " \n" },
		"zero correct":             func(v *input) { v.correct = 0 },
		"fifth correct":            func(v *input) { v.correct = 5 },
		"blank explanation":        func(v *input) { v.explanation = " " },
		"large question":           func(v *input) { v.question = strings.Repeat("a", 16*1024+1) },
		"large option":             func(v *input) { v.options[0] = strings.Repeat("a", 4*1024+1) },
		"large explanation":        func(v *input) { v.explanation = strings.Repeat("a", 64*1024+1) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			v := valid()
			change(&v)
			if _, err := NewQuizRevision(v.id, v.content, v.number, v.track, v.question, v.options, v.correct, v.explanation); err != ErrInvalid {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestQuizRevisionByteBoundaries(t *testing.T) {
	// Non-ASCII input proves byte limits, not rune counts. All three maxima pass.
	q := strings.Repeat("é", 8*1024)
	o := []string{strings.Repeat("é", 2*1024), "b", "c", "d"}
	e := strings.Repeat("é", 32*1024)
	if _, err := NewQuizRevision(id1, id2, 1, "dsa", q, o, 4, e); err != nil {
		t.Fatal(err)
	}
	if _, err := NewQuizRevision(id1, id2, 1, "dsa", q+"é", o, 4, e); err != ErrInvalid {
		t.Fatalf("question overflow: %v", err)
	}
}
