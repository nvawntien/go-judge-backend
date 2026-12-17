package reviewlifecycle

import (
	"strings"
	"testing"
)

func TestReviewCommandBindingValidation(t *testing.T) {
	c := Command{ID: id1, AuthorID: id2, ActorID: id3, ContentID: id4, RevisionID: id5, Purpose: "submit", PayloadSHA256: strings.Repeat("a", 64)}
	if c.Validate() != nil || (Outcome{ID: id1}).Validate() != nil {
		t.Fatal("valid command rejected")
	}
	for _, field := range []string{"id", "actor", "purpose", "hash-case", "hash-short"} {
		bad := c
		switch field {
		case "id":
			bad.ID = ""
		case "actor":
			bad.ActorID = "not-an-identity"
		case "purpose":
			bad.Purpose = "force-publish"
		case "hash-case":
			bad.PayloadSHA256 = strings.Repeat("A", 64)
		case "hash-short":
			bad.PayloadSHA256 = "aa"
		}
		if bad.Validate() != ErrInvalid {
			t.Fatalf("accepted malformed %s", field)
		}
	}
	if (Outcome{}).Validate() != ErrInvalid {
		t.Fatal("empty outcome accepted")
	}
}
