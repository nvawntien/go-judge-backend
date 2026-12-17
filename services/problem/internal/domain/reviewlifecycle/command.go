package reviewlifecycle

import (
	"encoding/hex"
	"errors"
)

// Command binds retries to the entire logical input. PayloadSHA256 is computed
// over the owning command's canonical input, including private decision text;
// the ledger stores only its digest, never the private text itself.
type Command struct {
	ID, AuthorID, ActorID, ContentID, RevisionID string
	Purpose, PayloadSHA256                       string
}

func (c Command) Validate() error {
	if !canonicalUUID(c.ID) || !canonicalUUID(c.AuthorID) || !canonicalUUID(c.ActorID) || !canonicalUUID(c.ContentID) || !canonicalUUID(c.RevisionID) {
		return ErrInvalid
	}
	switch c.Purpose {
	case "submit", "complete-precheck", "claim", "decide", "delete", "supersede":
	default:
		return ErrInvalid
	}
	b, err := hex.DecodeString(c.PayloadSHA256)
	if err != nil || len(b) != 32 || hex.EncodeToString(b) != c.PayloadSHA256 {
		return ErrInvalid
	}
	return nil
}

// Outcome is a durable command result, not a successful eligibility or precheck
// assertion. An uncertain commit must resolve this same identity on the primary.
type Outcome struct{ ID string }

func (o Outcome) Validate() error {
	if !canonicalUUID(o.ID) {
		return ErrInvalid
	}
	return nil
}

var ErrCommitUncertain = errors.New("review commit outcome requires primary recovery")
