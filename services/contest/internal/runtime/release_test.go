package runtime

import (
	"testing"
	"time"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

func TestStandardRatingPolicy(t *testing.T) {
	values := map[string]string{"CONTEST_RATING_AUTH_ADDRESS": "auth:9098", "CONTEST_DQ_POLICY": domain.UnsupportedDisqualificationPolicy, "CONTEST_F22_POLICY": application.UnsupportedF22Policy, "CONTEST_POLICY_START": "2026-12-14T00:00:00Z", "CONTEST_POLICY_END": "2027-01-01T00:00:00Z"}
	get := func(k string) string { return values[k] }
	release, enabled, err := ratingRelease(get, false)
	if err != nil || !enabled || !release.Standard {
		t.Fatal("standard policy unavailable", err)
	}
	for k, v := range values {
		values[k] = ""
		if _, ok, e := ratingRelease(get, false); e == nil || ok {
			t.Fatal("missing field accepted", k)
		}
		values[k] = v
	}
	if _, ok, e := ratingRelease(get, true); ok || e == nil {
		t.Fatal("standard release on demo")
	}
	values["CONTEST_F22_POLICY"] = "available"
	if _, ok, e := ratingRelease(get, false); ok || e == nil {
		t.Fatal("introduced F22 treated as deferred")
	}
	metadata := domain.Metadata{CreatedAt: release.Start}
	if release.CoversCreation(metadata) {
		t.Fatal("legacy backfill")
	}
	metadata.RatingReleaseID = release.Binding(metadata.CreatedAt)
	if !release.CoversCreation(metadata) {
		t.Fatal("creation boundary")
	}
	changed := release
	changed.End = changed.End.Add(time.Second)
	if changed.CoversCreation(metadata) {
		t.Fatal("policy drift")
	}
	if release.Binding(release.End) != "" || release.Binding(release.Start.Add(-time.Nanosecond)) != "" {
		t.Fatal("creation outside coverage")
	}
	for _, cutoff := range []time.Time{release.End, release.Start.Add(-time.Nanosecond)} {
		if _, err := release.Capability(t.Context(), domain.RatingEligibilityRequest{Cutoff: cutoff}); err == nil {
			t.Fatal("cutoff outside coverage")
		}
	}
}

func TestStandardReminderSelection(t *testing.T) {
	t.Setenv("CONTEST_DATABASE_URL", "postgres://unused")
	t.Setenv("CONTEST_KAFKA_BROKERS", "broker:9093")
	for _, value := range []string{"true", "invalid"} {
		t.Setenv("CONTEST_REMINDER_FACTS", value)
		if c, err := ConfigFromEnv(); err == nil || c.schedule {
			t.Fatal("accepted without authority and authenticated Kafka")
		}
	}
	t.Setenv("CONTEST_REMINDER_FACTS", "false")
	if c, err := ConfigFromEnv(); err != nil || c.schedule {
		t.Fatal(err)
	}
	t.Setenv("KAFKA_TLS_ENABLED", "true")
	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("missing Kafka credentials")
	}
}

func TestProspectiveTabSwitchPolicy(t *testing.T) {
	values := map[string]string{"CONTEST_RATING_AUTH_ADDRESS": "auth:9098", "CONTEST_DQ_POLICY": domain.UnsupportedDisqualificationPolicy, "CONTEST_F22_POLICY": application.TabSwitchPolicy, "CONTEST_POLICY_START": "2026-12-14T00:00:00Z", "CONTEST_POLICY_END": "2027-01-01T00:00:00Z"}
	policy, enabled, err := ratingRelease(func(k string) string { return values[k] }, false)
	if err != nil || !enabled || !policy.TabSwitches {
		t.Fatalf("policy disabled %v", err)
	}
	legacy := policy
	legacy.TabSwitches = false
	old := domain.Metadata{CreatedAt: policy.Start, RatingReleaseID: legacy.Binding(policy.Start)}
	current := domain.Metadata{CreatedAt: policy.Start, RatingReleaseID: policy.Binding(policy.Start), TabSwitchRule: true}
	if !policy.CoversCreation(old) || !policy.CoversCreation(current) || legacy.CoversCreation(current) {
		t.Fatal("incorrect policy coverage")
	}
	current.TabSwitchRule = false
	if policy.CoversCreation(current) {
		t.Fatal("missing creation rule must not defer flag eligibility")
	}
}
