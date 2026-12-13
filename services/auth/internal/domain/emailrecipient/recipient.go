// Package emailrecipient owns private, transient Auth recipient lookup values.
// It does not change account activation, public email normalization or mail policy.
package emailrecipient

import (
	"errors"
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrInvalid     = errors.New("invalid recipient request")
	ErrCapacity    = errors.New("recipient capacity exhausted")
	ErrUnavailable = errors.New("recipient unavailable")
)

// Account is a minimal owning projection. Unsuspended means the database
// explicitly observed is_suspended IS FALSE; a NULL flag never grants eligibility.
// Mailbox is private memory, never a metric, cache, log field or persisted copy.
type Account struct {
	Active      bool   `json:"-"`
	Unsuspended bool   `json:"-"`
	Mailbox     string `json:"-"`
}

func (Account) String() string     { return "[private recipient account]" }
func (a Account) GoString() string { return a.String() }

// Result's zero value is the single indistinguishable ineligible result.
// Only the future approved private adapter may expose Address to its caller.
// Generic formatting/JSON cannot accidentally serialize the address.
type Result struct{ address string }

func (r Result) Eligible() bool   { return r.address != "" }
func (r Result) Address() string  { return r.address }
func (Result) String() string     { return "[private recipient result]" }
func (r Result) GoString() string { return r.String() }

func ResolveAccount(a Account) (Result, error) {
	if !a.Active || !a.Unsuspended {
		return Result{}, nil
	}
	// ParseAddress alone accepts display names, comments and angle wrapping.
	// Equality rejects those transformations; never trim, lowercase or normalize
	// malformed owning data into a different eligible mailbox.
	raw := a.Mailbox
	if raw == "" || len(raw) > 254 || !utf8.ValidString(raw) || strings.TrimSpace(raw) != raw || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return Result{}, ErrUnavailable
	}
	parsed, err := mail.ParseAddress(raw)
	if err != nil || parsed.Name != "" || parsed.Address != raw {
		return Result{}, ErrUnavailable
	}
	at := strings.LastIndexByte(raw, '@')
	if at <= 0 || at > 64 || at == len(raw)-1 {
		return Result{}, ErrUnavailable
	}
	return Result{address: raw}, nil
}
