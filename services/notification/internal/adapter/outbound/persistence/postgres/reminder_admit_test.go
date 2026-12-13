package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/domain"
)

func TestAdmissionClockExclusiveBounds(t *testing.T) {
	now := time.Unix(100, 0)
	h := AdmissionClock{CheckedAt: now, ValidUntil: now.Add(30 * time.Second), Skew: time.Microsecond + 1}
	if skew, err := h.bounds(now, now.Add(2*time.Microsecond+1)); err != nil || skew != 2*time.Microsecond {
		t.Fatal(skew, err)
	}
	if _, err := h.bounds(now, now.Add(2*time.Microsecond)); err != domain.ErrDeadline {
		t.Fatal(err)
	}
	for _, bad := range []AdmissionClock{{}, {now, now.Add(time.Minute), time.Second}, {now, now.Add(time.Second), 0}, {now, now.Add(2 * time.Microsecond), h.Skew}, {now.Add(time.Second), now.Add(2 * time.Second), h.Skew}, {now, now.Add(30 * time.Second), 30*time.Second - 1}} {
		if _, err := bad.bounds(now, now.Add(time.Minute)); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestSerializedInAppRejectsChangedAuthorityBeforeSQL(t *testing.T) {
	fact, d := reminderRecoveryFixture(t)
	primary, writer := new(pgxpool.Pool), new(pgxpool.Pool)
	owner := d.Binding.Fence.OwnerID
	h := AdmissionClock{}
	if _, err := NewSerializedInApp(primary, writer, fact, d, owner, h); err != domain.ErrStaleFence {
		t.Fatal(err)
	}
	d.Binding.Fence.Generation = 1
	if _, err := NewSerializedInApp(primary, writer, fact, d, uuid.New(), h); err != domain.ErrStaleFence {
		t.Fatal(err)
	}
	if _, err := NewSerializedInApp(primary, primary, fact, d, owner, h); err != domain.ErrUnapproved {
		t.Fatal(err)
	}
	s, err := NewSerializedInApp(primary, writer, fact, d, owner, h)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	g := *d.Grant
	d.Grant.NotAfter = d.Grant.NotAfter.Add(time.Nanosecond)
	if _, err = s.CommitAuthorized(ctx, d.Binding, *d.Grant, g.NotAfter); err != domain.ErrConflict {
		t.Fatal(err)
	}
	b := d.Binding
	b.Fence.AttemptID = uuid.New()
	if _, err = s.CommitAuthorized(ctx, b, g, g.NotAfter); err != domain.ErrConflict {
		t.Fatal(err)
	}
	if _, err = s.CommitAuthorized(ctx, d.Binding, g, g.NotAfter); err != domain.ErrUnapproved {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = s.CommitAuthorized(ctx, d.Binding, g, g.NotAfter); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestAdmissionFailureSanitized(t *testing.T) {
	for code, want := range map[string]error{"42501": domain.ErrForbidden, "23505": domain.ErrConflict, "23514": domain.ErrConflict, "57014": context.Canceled, "08006": domain.ErrUnavailable} {
		if got := admissionFailure(context.Background(), &pgconn.PgError{Code: code, Message: "private"}); got != want {
			t.Fatal(code, got)
		}
	}
	if got := admissionFailure(context.Background(), &pgconn.PgError{Code: "23514", Message: "expired Notification admission"}); got != domain.ErrDeadline {
		t.Fatal(got)
	}
}
