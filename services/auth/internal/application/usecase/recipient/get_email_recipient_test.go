package recipient

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	d "go-judge-system/services/auth/internal/domain/emailrecipient"
	"go-judge-system/services/auth/internal/domain/entity"
	"go-judge-system/services/auth/internal/domain/valueobject"
)

type recipientReaderFunc func(context.Context, uuid.UUID) (d.Account, error)

func (f recipientReaderFunc) LookupEmailRecipient(c context.Context, id uuid.UUID) (d.Account, error) {
	return f(c, id)
}

const recipientID = "abcdef12-1234-4234-8234-123456789abc"

func usecase(t *testing.T, f recipientReaderFunc) *GetEmailRecipient {
	t.Helper()
	u, err := NewGetEmailRecipient(f)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
func eligibleAccount() d.Account {
	return d.Account{Active: true, Unsuspended: true, Mailbox: "Mixed.Case@example.invalid"}
}

func TestEmailRecipientCanonicalNonzeroUUIDBeforeLookup(t *testing.T) {
	calls := 0
	u := usecase(t, func(context.Context, uuid.UUID) (d.Account, error) { calls++; return eligibleAccount(), nil })
	for _, id := range []string{"", uuid.Nil.String(), strings.ToUpper(recipientID), "urn:uuid:" + recipientID, "{" + recipientID + "}", strings.ReplaceAll(recipientID, "-", ""), recipientID + " ", "not-a-uuid"} {
		r, err := u.Execute(context.Background(), id)
		if !errors.Is(err, d.ErrInvalid) || r.Eligible() {
			t.Fatal("noncanonical identity admitted")
		}
	}
	if calls != 0 {
		t.Fatal("invalid identity reached owning repository")
	}
	r, err := u.Execute(context.Background(), recipientID)
	if err != nil || !r.Eligible() || calls != 1 {
		t.Fatalf("canonical identity rejected: %v", err)
	}
}
func TestEmailRecipientPreservesActualAccountActivationAndSuspension(t *testing.T) {
	email, err := valueobject.NewEmail("Fixture@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	user := entity.NewUser("Synthetic Fixture", "fixture", email, valueobject.NewPasswordFromHash("unused-hash"))
	u := usecase(t, func(context.Context, uuid.UUID) (d.Account, error) {
		return d.Account{Active: user.IsActive, Unsuspended: !user.IsSuspended, Mailbox: user.Email}, nil
	})
	check := func(want bool) {
		t.Helper()
		r, err := u.Execute(context.Background(), recipientID)
		if err != nil || r.Eligible() != want {
			t.Fatalf("existing activation/suspension semantics changed: %v", err)
		}
	}
	check(false) // Registration/NewUser is inactive.
	user.Activate()
	check(true) // Email verification AND approved provisioning use this same operation.
	user.Suspend()
	check(false)
	user.Unsuspend()
	check(true)
	user.IsActive = false
	check(false) // No fabricated email_verified field or role dependency.
}
func TestEmailRecipientDoesNotDiscloseIneligibleReasonOrStoredMailbox(t *testing.T) {
	for _, account := range []d.Account{{}, {Active: false, Unsuspended: true, Mailbox: "bad\r\n"}, {Active: true, Unsuspended: false, Mailbox: "private@example.invalid"}, {Active: false, Unsuspended: false}} {
		u := usecase(t, func(context.Context, uuid.UUID) (d.Account, error) { return account, nil })
		got, err := u.Execute(context.Background(), recipientID)
		if err != nil || got != (d.Result{}) {
			t.Fatal("ineligible cases distinguishable")
		}
	}
	u := usecase(t, func(context.Context, uuid.UUID) (d.Account, error) {
		return d.Account{Active: true, Unsuspended: true, Mailbox: "Name <private@example.invalid>"}, nil
	})
	got, err := u.Execute(context.Background(), recipientID)
	if !errors.Is(err, d.ErrUnavailable) || got.Eligible() {
		t.Fatal("malformed storage silently normalized")
	}
}
func TestEmailRecipientRepositoryErrorsAreSanitizedAndDoNotConsumeSlots(t *testing.T) {
	u := usecase(t, func(context.Context, uuid.UUID) (d.Account, error) {
		return eligibleAccount(), errors.New("private SQL marker private@example.invalid")
	})
	for i := 0; i < 10; i++ {
		r, err := u.Execute(context.Background(), recipientID)
		if !errors.Is(err, d.ErrUnavailable) || r.Eligible() || errors.Unwrap(err) != nil || strings.Contains(err.Error(), "private") {
			t.Fatal("private cause/recipient escaped or admission leaked")
		}
	}
}
func TestEmailRecipientDeadlineAndCancellationFailClosed(t *testing.T) {
	calls := 0
	u := usecase(t, func(ctx context.Context, id uuid.UUID) (d.Account, error) {
		calls++
		end, ok := ctx.Deadline()
		if !ok || time.Until(end) > 2*time.Second || id.String() != recipientID {
			t.Fatal("unbounded/mismatched owning lookup")
		}
		return eligibleAccount(), nil
	})
	expired, stop := context.WithDeadline(context.Background(), time.Unix(1, 0))
	defer stop()
	r, err := u.Execute(expired, recipientID)
	if !errors.Is(err, context.DeadlineExceeded) || r.Eligible() || calls != 0 {
		t.Fatal("expired lookup reached storage")
	}
	r, err = u.Execute(context.Background(), recipientID)
	if err != nil || !r.Eligible() {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	u = usecase(t, func(context.Context, uuid.UUID) (d.Account, error) { cancel(); return eligibleAccount(), nil })
	r, err = u.Execute(ctx, recipientID)
	if !errors.Is(err, context.Canceled) || r.Eligible() {
		t.Fatal("cancelled lookup returned eligible data")
	}
}
func TestEmailRecipientAdmissionIsBoundedWithoutQueueAndReleases(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	results := make(chan error, 2)
	var calls atomic.Int32
	u := usecase(t, func(ctx context.Context, _ uuid.UUID) (d.Account, error) {
		calls.Add(1)
		started <- struct{}{}
		select {
		case <-release:
			return eligibleAccount(), nil
		case <-ctx.Done():
			return d.Account{}, ctx.Err()
		}
	})
	for i := 0; i < 2; i++ {
		go func() { _, err := u.Execute(ctx, recipientID); results <- err }()
	}
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("two owning reads not admitted")
		}
	}
	r, err := u.Execute(ctx, recipientID)
	if !errors.Is(err, d.ErrCapacity) || r.Eligible() || calls.Load() != 2 {
		t.Fatal("capacity was queued or exceeded")
	}
	close(release)
	for i := 0; i < 2; i++ {
		select {
		case err := <-results:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("admitted lookup failed to finish")
		}
	}
	// Drain starts so the next read can report its own admission without blocking.
	r, err = u.Execute(ctx, recipientID)
	if err != nil || !r.Eligible() || calls.Load() != 3 {
		t.Fatal("admission slot leaked")
	}
}
func TestEmailRecipientUnavailableConstruction(t *testing.T) {
	if _, err := NewGetEmailRecipient(nil); !errors.Is(err, d.ErrUnavailable) {
		t.Fatal("nil reader accepted")
	}
	var u *GetEmailRecipient
	r, err := u.Execute(context.Background(), recipientID)
	if !errors.Is(err, d.ErrUnavailable) || r.Eligible() {
		t.Fatal("nil capability produced eligible response")
	}
}
