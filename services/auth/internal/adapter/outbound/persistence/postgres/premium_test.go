package postgres

import (
	"os"
	"strings"
	"testing"
)

func TestSignupMapping(t *testing.T) {
	t.Setenv("AUTH_SIGNUP_EVENTS", "true")
	t.Setenv("AUTH_PREMIUM_NOTICES", "true")
	t.Setenv("AUTH_FOLLOW_ENABLED", "true")
	r, err := accountRegistry(true)
	if err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../../../../migrations-signup/00008_signup.sql")
	if err != nil || r.Version() != "auth-account-v4" || !strings.Contains(string(migration), "'"+r.Fingerprint()+"'") {
		t.Fatal("signup registry mismatch", r.Fingerprint())
	}
}
func TestAccountMappings(t *testing.T) {
	t.Setenv("AUTH_SIGNUP_EVENTS", "false")
	migration, err := os.ReadFile("../../../../../migrations-notices/00006_premium_terms.sql")
	if err != nil {
		t.Fatal(err)
	}
	upgrade, err := os.ReadFile("../../../../../migrations-notices/00007_verification_source.sql")
	if err != nil {
		t.Fatal(err)
	}
	migration = append(migration, upgrade...)
	for _, on := range []bool{false, true} {
		r, err := accountRegistry(on)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(migration), "'"+r.Version()+"'") || !strings.Contains(string(migration), "'"+r.Fingerprint()+"'") {
			t.Fatal("registry does not match fenced transition", r.Version())
		}
	}
}

func TestPremiumPayloadRejectsBillingFields(t *testing.T) {
	const grant = `{"user_id":"42e88baf-a64d-4147-bf67-0b042f60a3e5","change":"granted","premium_until":"2027-01-01T00:00:00Z"}`
	if validatePremium(changeType, []byte(grant)) != nil {
		t.Fatal("valid grant")
	}
	for _, raw := range []string{strings.Replace(grant, "granted", "unknown", 1), strings.Replace(grant, "}", `,"request_id":"x"}`, 1), strings.Replace(grant, "Z", "+01:00", 1)} {
		if validatePremium(changeType, []byte(raw)) == nil {
			t.Fatal("unexpected data allowed")
		}
	}
}
