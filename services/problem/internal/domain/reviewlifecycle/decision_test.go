package reviewlifecycle

import "testing"

func TestReviewDecisionPrivateTextValidation(t *testing.T) {
	text := "plain private feedback"
	for _, d := range []Decision{{ID: id1, Type: "approved"}, {ID: id1, Type: "changes_requested", Comment: &text}, {ID: id1, Type: "rejected", Category: "quality", Reason: &text}} {
		if d.Validate() != nil {
			t.Fatal("valid decision rejected")
		}
	}
	badUTF8 := string([]byte{255})
	nul := "private\x00text"
	for _, d := range []Decision{{ID: id1, Type: "changes_requested"}, {ID: id1, Type: "rejected", Reason: &text}, {ID: id1, Type: "rejected", Reason: &text, Category: "uncontrolled"}, {ID: id1, Type: "approved", Reason: &badUTF8}, {ID: id1, Type: "approved", Comment: &nul}} {
		if d.Validate() != ErrInvalid {
			t.Fatal("invalid decision accepted")
		}
	}
}
