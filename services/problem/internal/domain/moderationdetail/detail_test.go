package moderationdetail

import (
	"testing"
	"time"
)

func TestHistoricalModerationDetailValidation(t *testing.T) {
	reason := "reason"
	comment := "comment"
	base := Record{ReviewID: "11111111-1111-4111-8111-111111111111", DecisionID: "22222222-2222-4222-8222-222222222222", ContentID: "33333333-3333-4333-8333-333333333333", RevisionID: "44444444-4444-4444-8444-444444444444", AuthorID: "55555555-5555-4555-8555-555555555555", Kind: "problem", Subject: "9223372036854775807", Decision: "rejected", Category: "quality", Reason: &reason, Track: "dsa", DecidedAt: time.Unix(1, 0)}
	if base.Validate() != nil {
		t.Fatal("valid maximum decimal rejected")
	}
	for _, decision := range []string{"approved", "changes_requested", "rejected"} {
		r := base
		r.Decision = decision
		r.Comment = &comment
		if r.Validate() != nil {
			t.Fatal("valid decision rejected")
		}
	}
	cases := map[string]func(*Record){
		"invalid review": func(r *Record) { r.ReviewID = "bad" }, "invalid decision": func(r *Record) { r.DecisionID = "bad" },
		"invalid content": func(r *Record) { r.ContentID = "bad" }, "invalid revision": func(r *Record) { r.RevisionID = "bad" },
		"invalid author": func(r *Record) { r.AuthorID = "bad" }, "zero date": func(r *Record) { r.DecidedAt = time.Time{} },
		"wrong kind": func(r *Record) { r.Kind = "unknown" }, "wrong track": func(r *Record) { r.Track = "system-design" },
		"overflow subject": func(r *Record) { r.Subject = "9223372036854775808" }, "padded subject": func(r *Record) { r.Subject = "01" }, "negative subject": func(r *Record) { r.Subject = "-1" },
		"quiz noncanonical": func(r *Record) { r.Kind = "quiz"; r.Subject = "1" }, "wrong decision": func(r *Record) { r.Decision = "unknown" },
		"missing reason": func(r *Record) { r.Reason = nil }, "missing category": func(r *Record) { r.Category = "" }, "wrong category": func(r *Record) { r.Category = "unknown" },
		"missing comment": func(r *Record) { r.Decision = "changes_requested"; r.Comment = nil },
		"invalid utf8":    func(r *Record) { x := string([]byte{0xff}); r.Reason = &x }, "NUL comment": func(r *Record) { x := "a\x00b"; r.Comment = &x },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			r := base
			mutate(&r)
			if r.Validate() != ErrUnavailable {
				t.Fatal("corrupt historical value accepted")
			}
		})
	}
	r := base
	r.Kind = "quiz"
	r.Subject = r.ContentID
	if r.Validate() != nil {
		t.Fatal("canonical Quiz subject rejected")
	}
}
