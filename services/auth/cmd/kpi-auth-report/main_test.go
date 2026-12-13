package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	d "go-judge-system/services/auth/internal/domain/analytics"
)

type fakeSource struct{ err error }

func (f fakeSource) ReadKPICounts(context.Context, d.Interval) (d.Counts, error) {
	return d.Counts{AccountsCreated: 4, FirstQualifyingMockCheckouts: 1}, f.err
}

func TestCommandJSONAndFailures(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failure"}[failure], func(t *testing.T) {
			var out bytes.Buffer
			closed := false
			err := run(t.Context(), []string{"--month", "2026-12", "--config-dir", "test-config"}, &out,
				func() time.Time { return time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC) },
				func(dir string) (source, error) {
					if dir != "test-config" {
						t.Fatal("config override lost")
					}
					reader := fakeSource{}
					if failure {
						reader.err = errors.New("sensitive marker must not escape")
					}
					return source{reader: reader, close: func() { closed = true }}, nil
				})
			if !closed {
				t.Fatal("source not closed")
			}
			if failure {
				if err != d.ErrUnavailable || out.Len() != 0 {
					t.Fatal("failed source produced output or raw diagnostics")
				}
				return
			}
			var report d.Report
			if err != nil || json.Unmarshal(out.Bytes(), &report) != nil || report.AccountsCreated != 4 || report.PremiumConversion.Available {
				t.Fatalf("invalid report: %s %v", out.String(), err)
			}
		})
	}
}

func TestCommandRejectsBeforeConnecting(t *testing.T) {
	for _, args := range [][]string{nil, {"--month", "2026-13"}, {"--month", "2027-01"}, {"--month", "2026-12", "extra"}, {"--unexpected"}, {"--help"}} {
		var out bytes.Buffer
		err := run(t.Context(), args, &out, func() time.Time { return time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC) }, func(string) (source, error) {
			t.Fatal("invalid input opened source")
			return source{}, nil
		})
		if len(args) == 1 && args[0] == "--help" {
			if err != nil || !strings.Contains(out.String(), "--month YYYY-MM") {
				t.Fatal("help failed")
			}
		} else if err == nil || out.Len() != 0 {
			t.Fatal("invalid input produced report")
		}
	}
}
