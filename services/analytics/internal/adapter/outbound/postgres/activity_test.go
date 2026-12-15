package postgres

import (
	"database/sql"
	"errors"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"go-judge-system/services/analytics/internal/domain"
	"os"
	"testing"
	"time"
)

func TestActivityPostgres(t *testing.T) {
	dsn := os.Getenv("ASTRA_ANALYTICS_FIXTURE")
	if dsn == "" {
		t.Skip("run scripts/test-analytics.sh")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var allowed bool
	if err = db.QueryRow("select current_database()='analytics_fixture' and current_user='analytics_test'").Scan(&allowed); err != nil || !allowed {
		t.Fatal("unexpected fixture")
	}
	r := New(db)
	ctx := t.Context()
	at := time.Date(2026, 12, 6, 23, 59, 59, 0, time.UTC)
	a := domain.Activity{Source: "astracode/submission-service", EventID: uuid.NewString(), Kind: "practice", Key: "45", Account: uuid.NewString(), At: at, Track: "dsa"}
	results := make(chan error, 8)
	for range 8 {
		go func(v domain.Activity) { results <- r.Apply(ctx, v) }(a)
	}
	for range 8 {
		if e := <-results; e != nil {
			t.Fatal(e)
		}
	}
	other := a
	other.Account = uuid.NewString()
	if !errors.Is(r.Apply(ctx, other), domain.ErrConflict) {
		t.Fatal("receipt collision")
	}
	other.EventID = uuid.NewString()
	if !errors.Is(r.Apply(ctx, other), domain.ErrConflict) {
		t.Fatal("logical collision")
	}
	write := func(v domain.Activity) {
		if e := r.Apply(ctx, v); e != nil {
			t.Fatal(e)
		}
	}
	other.Kind = "competition"
	if !errors.Is(r.Apply(ctx, other), domain.ErrConflict) {
		t.Fatal("submission lane changed")
	}
	other.Key = "46"
	other.At = at.Add(time.Second)
	other.Kind = "competition"
	write(other)
	a.EventID = uuid.NewString()
	write(a)
	a.At = other.At
	a.Key = "contest/" + a.Account
	a.Kind = "registration"
	a.Track = ""
	a.EventID = uuid.NewString()
	write(a)
	a.Kind = "quiz"
	a.Key = uuid.NewString()
	a.Track = "beyond-leetcode"
	a.EventID = uuid.NewString()
	write(a)
	report, err := r.Read(ctx, domain.Interval{Start: at, End: at.Add(2 * time.Second)})
	if err != nil {
		t.Fatal(err)
	}
	if report.Monthly != 2 || len(report.Days) != 2 || len(report.Weeks) != 2 || report.Days[0].DSA != 1 || report.Days[1].Beyond != 1 || report.Days[1].DSA != 0 || report.Days[1].Active != 2 || report.Weeks[1].From != "2026-12-07" || report.Weeks[1].Registrants != 1 {
		t.Fatalf("bad aggregates %+v", report)
	}
	empty, err := r.Read(ctx, domain.Interval{Start: at.Add(-time.Hour), End: at})
	if err != nil || empty.Monthly != 0 || len(empty.Days) != 0 || empty.Weeks == nil {
		t.Fatal("exclusive upper boundary")
	}
	// Two closed signup cohorts at a month boundary. Day seven is a UTC
	// calendar day. The first Learning week starts at the actual signup instant.
	joined := time.Date(2023, 1, 31, 18, 0, 0, 0, time.UTC)
	window := domain.Interval{Start: joined.Add(-18 * time.Hour), End: joined.Add(6 * time.Hour)}
	add := func(account, kind string, delta time.Duration) {
		id := uuid.NewString()
		key := id
		if kind == "signup" {
			key = account
		}
		write(domain.Activity{Source: "fixture", EventID: id, Kind: kind, Key: key, Account: account, At: joined.Add(delta)})
	}
	u, v, z := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, id := range []string{u, v} {
		add(id, "signup", 0)
		add(id, "registration", time.Minute)
		add(id, "grant", time.Hour)
		add(id, "grant", 2*time.Hour)
	}
	add(z, "grant", time.Hour)
	add(v, "grant", -24*time.Hour)
	add(u, "node", 167*time.Hour)
	add(u, "node", 150*time.Hour)
	add(v, "node", 174*time.Hour)
	add(v, "node", -time.Second)
	got, e := r.Read(ctx, window)
	if e != nil || got.Monthly != 2 || got.Cohorts.Converted != 1 || got.Cohorts.Returned != 1 || got.Cohorts.D7Eligible != 2 || got.Cohorts.Progressed != 1 || got.Cohorts.WeekEligible != 2 {
		t.Fatalf("unexpected observed cohort %+v %v", got, e)
	}
	// Maturation is independent of when the page is read within a UTC day.
	now := time.Now().UTC()
	joined = now.Add(-time.Minute)
	add(uuid.NewString(), "signup", 0)
	recent, e := r.Read(ctx, domain.Interval{Start: joined.Add(-time.Second), End: now})
	if e != nil || recent.Cohorts.D7Eligible != 0 || recent.Cohorts.WeekEligible != 0 {
		t.Fatal("counted immature signup")
	}
}
