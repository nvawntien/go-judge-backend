package emailrecipient_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	d "go-judge-system/services/auth/internal/domain/emailrecipient"
)

func TestRecipientStrictMailboxPreservesOwningValue(t *testing.T) {
	for _, address := range []string{"user@example.invalid", "Mixed.Case+tag@Example.INVALID", "o'hara@example.invalid", "x@localhost"} {
		t.Run(address, func(t *testing.T) {
			r, err := d.ResolveAccount(d.Account{Active: true, Unsuspended: true, Mailbox: address})
			if err != nil || !r.Eligible() || r.Address() != address {
				t.Fatalf("validated mailbox changed: %v", err)
			}
		})
	}
}
func TestRecipientMalformedStoredMailboxFailsWithoutNormalization(t *testing.T) {
	for i, address := range []string{"", " display@example.invalid", "display@example.invalid ", "Name <private@example.invalid>", "<private@example.invalid>", "\"\" <private@example.invalid>", "a@example.invalid,b@example.invalid", "private(comment)@example.invalid", "private@example.invalid\r\nBcc: other@example.invalid", "bad\x00@example.invalid", "bad@@example.invalid", "private@example.invalid\xff", strings.Repeat("x", 65) + "@example.invalid", strings.Repeat("x", 255)} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			r, err := d.ResolveAccount(d.Account{Active: true, Unsuspended: true, Mailbox: address})
			if !errors.Is(err, d.ErrUnavailable) || r.Eligible() || r.Address() != "" {
				t.Fatal("malformed data became a recipient")
			}
			if strings.Contains(err.Error(), address) && address != "" {
				t.Fatal("private parse cause escaped")
			}
		})
	}
}
func TestRecipientAllIneligibleVariantsAreIdentical(t *testing.T) {
	for _, account := range []d.Account{{}, {Active: false, Unsuspended: true, Mailbox: "invalid"}, {Active: true, Unsuspended: false, Mailbox: "private@example.invalid"}, {Active: false, Unsuspended: false, Mailbox: "\r\nmalformed"}} {
		r, err := d.ResolveAccount(account)
		if err != nil || r != (d.Result{}) {
			t.Fatal("ineligible account became distinguishable")
		}
	}
}
func TestRecipientGenericFormattingAndJSONDoNotExposeMailbox(t *testing.T) {
	account := d.Account{Active: true, Unsuspended: true, Mailbox: "private-marker@example.invalid"}
	r, err := d.ResolveAccount(account)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []any{account, &account, r, &r} {
		b, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		text := fmt.Sprintf("%v %+v %#v %s", value, value, value, b)
		if strings.Contains(text, "private-marker") || strings.Contains(text, "@example.invalid") {
			t.Fatal("implicit formatting exposed private mailbox")
		}
	}
}
