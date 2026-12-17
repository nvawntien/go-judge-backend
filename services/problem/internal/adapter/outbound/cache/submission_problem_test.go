package cache

import (
	"testing"

	"go-judge-system/services/problem/internal/application/port/outbound"
)

func TestDecodeSubmissionProblemMetadata(t *testing.T) {
	valid := []byte(`{"track":"dsa","id":42,"title":"Two Sum","slug":"two-sum","time_limit":1000,"memory_limit":256,"author_id":"author","is_hidden":true}`)

	got, err := decodeSubmissionProblemMetadata(42, valid)
	if err != nil {
		t.Fatalf("decode error = %v", err)
	}
	want := outbound.SubmissionProblemMetadata{Track: "dsa",
		ID: 42, Title: "Two Sum", Slug: "two-sum", TimeLimit: 1000, MemoryLimit: 256, AuthorID: "author", IsHidden: true,
	}
	if got != want {
		t.Fatalf("metadata = %+v, want %+v", got, want)
	}
}

func TestDecodeSubmissionProblemMetadataRejectsCorruptOrPartialEntries(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{name: "malformed JSON", data: []byte(`{`)},
		{name: "wrong key ID", data: []byte(`{"track":"dsa","id":43,"title":"Two Sum","slug":"two-sum","time_limit":1000,"memory_limit":256,"author_id":"author","is_hidden":false}`)},
		{name: "missing hidden state", data: []byte(`{"track":"dsa","id":42,"title":"Two Sum","slug":"two-sum","time_limit":1000,"memory_limit":256,"author_id":"author"}`)},
		{name: "missing author", data: []byte(`{"track":"dsa","id":42,"title":"Two Sum","slug":"two-sum","time_limit":1000,"memory_limit":256,"is_hidden":false}`)},
		{name: "empty title", data: []byte(`{"track":"dsa","id":42,"title":"","slug":"two-sum","time_limit":1000,"memory_limit":256,"author_id":"author","is_hidden":false}`)},
		{name: "zero memory limit", data: []byte(`{"track":"dsa","id":42,"title":"Two Sum","slug":"two-sum","time_limit":1000,"memory_limit":0,"author_id":"author","is_hidden":false}`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := decodeSubmissionProblemMetadata(42, tt.data); err == nil {
				t.Fatal("decode error = nil, want corrupt cache entry rejection")
			}
		})
	}
}

func TestCacheV2TrackIsMandatory(t *testing.T) {
	if submissionProblemKey(42) != "problem:submission:v2:42" {
		t.Fatal("old namespace reused")
	}
	for _, raw := range []string{``, `,"track":null`, `,"track":""`, `,"track":"system-design"`, `,"track":7`, `,"Track":"dsa"`, `,"track":"beyond-leetcode","track":"dsa"`, `,"track":"dsa","Track":null`} {
		data := []byte(`{"id":42,"title":"Fixture","slug":"fixture","time_limit":1,"memory_limit":128,"author_id":"fixture","is_hidden":false` + raw + `}`)
		if _, err := decodeSubmissionProblemMetadata(42, data); err == nil {
			t.Fatalf("accepted invalid classification %s", raw)
		}
	}
}
