package analytics

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestMonthIntervalUTC(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 30, 0, 0, time.FixedZone("local", 7*3600))
	for _, month := range []string{"", "2026-1", "2026-13", "2026-12", " 2026-11", "0000-01", "2026-11-01", "2026-11' OR true"} {
		if _, err := MonthInterval(month, now); !errors.Is(err, ErrInvalidMonth) {
			t.Fatalf("accepted malformed or future month %q", month)
		}
	}
	got, err := MonthInterval("2026-11", now)
	if err != nil || got.Start.Format(time.RFC3339) != "2026-11-01T00:00:00Z" || !got.EndExclusive.Equal(now) || got.EndExclusive.Location() != time.UTC {
		t.Fatalf("wrong partial UTC month: %+v %v", got, err)
	}
	got, err = MonthInterval("2024-02", now)
	if err != nil || got.EndExclusive.Sub(got.Start) != 29*24*time.Hour || got.EndExclusive.Format(time.RFC3339) != "2024-03-01T00:00:00Z" {
		t.Fatalf("wrong leap month: %+v %v", got, err)
	}
	boundary := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	got, err = MonthInterval("2026-12", boundary)
	if err != nil || !got.Start.Equal(got.EndExclusive) {
		t.Fatal("current month at midnight must allow an empty observed interval")
	}
}

func TestReportUnavailableIsNotZero(t *testing.T) {
	report, err := NewReport(Interval{}, Counts{AccountsCreated: 5, FirstQualifyingMockCheckouts: 2})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	if value["coverage"] != "observed_retained_records" || value["accounts_created"] != float64(5) {
		t.Fatal("observed source counts lost")
	}
	for _, key := range []string{"premium_conversion", "d7_retention", "verified_registrations"} {
		row := value[key].(map[string]any)
		if len(row) != 2 || row["available"] != false || row["reason"] == "" {
			t.Fatalf("missing source acquired a numeric value: %s", key)
		}
	}
	if _, err := NewReport(Interval{}, Counts{AccountsCreated: -1}); !errors.Is(err, ErrUnavailable) {
		t.Fatal("negative count accepted")
	}
}
