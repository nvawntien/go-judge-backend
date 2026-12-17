package auth

import (
	"testing"
	"time"
)

func TestParsePremiumUntilStrict(t *testing.T) {
	for _, raw := range []string{"", "0", "-1", "+1", "01", " 123", "123 ", "1.0", "1e9", "NaN", "null", "123,456", "253402300800", "99999999999999999999"} {
		t.Run(raw, func(t *testing.T) {
			if !ParsePremiumUntil(raw).IsZero() {
				t.Fatal("malformed claim acquired entitlement")
			}
		})
	}
	if got := ParsePremiumUntil("1797033600"); !got.Equal(time.Unix(1797033600, 0)) || got.Location() != time.UTC {
		t.Fatal("canonical expiry was not preserved")
	}
}
