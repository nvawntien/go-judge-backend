package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

func TestStatementRegisteredFromStartWithoutEndExpiry(t *testing.T) {
	for _, tc := range []struct {
		name    string
		offset  time.Duration
		allowed bool
	}{
		{"before start", -time.Nanosecond, false}, {"at start", 0, true},
		{"before end", 90*time.Minute - time.Nanosecond, true}, {"exact end", 90 * time.Minute, true},
		{"after end", 365 * 24 * time.Hour, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, store, admission := admissionFixture(t)
			start := store.now
			store.now = start.Add(tc.offset)
			if tc.offset >= 90*time.Minute {
				store.state.contest.AdmissionClosedAt = start.Add(90 * time.Minute)
			}
			binding := domain.StatementBinding{ContestID: admission.ContestID, UserID: admission.UserID, ProblemID: admission.ProblemID}
			access, err := NewStatements(store).AuthorizeStatement(context.Background(), ProblemStatementCaller, binding)
			if !tc.allowed {
				if !errors.Is(err, ErrForbidden) {
					t.Fatalf("early access %+v %v", access, err)
				}
				return
			}
			if err != nil || access.Binding != binding || !access.StartsAt.Equal(start) || !access.ContestEndsAt.Equal(start.Add(90*time.Minute)) || !access.ObservedAt.Equal(store.now) || access.Policy != domain.RegisteredStatementPolicy || access.AccessExpiresAt != nil || access.RegistrationID == "" || access.ScheduleRevision != 1 {
				t.Fatalf("bound statement access %+v %v", access, err)
			}
		})
	}
}

func TestStatementDeniesUnregisteredForeignAndInvalidCaller(t *testing.T) {
	for _, name := range []string{"unregistered", "foreign problem", "invalid caller", "invalid user", "corrupt registration", "unconfirmed schedule", "pending schedule", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			_, store, admission := admissionFixture(t)
			binding := domain.StatementBinding{ContestID: admission.ContestID, UserID: admission.UserID, ProblemID: admission.ProblemID}
			caller := ProblemStatementCaller
			want := ErrForbidden
			ctx := context.Background()
			switch name {
			case "unregistered":
				binding.UserID = "c0000000-0000-4000-8000-000000000099"
			case "foreign problem":
				binding.ProblemID = 99
			case "invalid caller":
				caller = SubmissionAdmissionCaller
				want = ErrInvalid
			case "invalid user":
				binding.UserID = "invalid"
				want = ErrInvalid
			case "corrupt registration":
				store.state.registrations[binding.UserID] = domain.Registration{ID: "invalid", UserID: binding.UserID}
				want = ErrUnavailable
			case "unconfirmed schedule":
				store.state.contest.CurrentRevision = 0
				want = ErrNotFound
			case "pending schedule":
				binding.ProblemID = 99
				store.state.contest.Pending = &domain.Intent{Schedule: domain.Schedule{ProblemIDs: []int64{99, 100, 101, 102}}}
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				want = ErrUnavailable
			}
			if access, err := NewStatements(store).AuthorizeStatement(ctx, caller, binding); !errors.Is(err, want) {
				t.Fatalf("%s access%+v err%v want%v", name, access, err, want)
			}
		})
	}
}
