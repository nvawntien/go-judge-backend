package accountstate

import (
	"testing"

	"github.com/google/uuid"
)

func TestCanonicalID(t *testing.T) {
	good := "abcdefab-1234-4234-8234-123456789012"
	if id, err := CanonicalID(good); err != nil || id.String() != good {
		t.Fatal("canonical UUID rejected")
	}
	for _, bad := range []string{"", uuid.Nil.String(), "ABCDEFAB-1234-4234-8234-123456789012", " " + good, "urn:uuid:" + good, "{" + good + "}", "abcdefab123442348234123456789012", "browser-username"} {
		if _, err := CanonicalID(bad); err != ErrInvalidIdentity {
			t.Fatal("noncanonical identity accepted")
		}
	}
}
