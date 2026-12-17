package contestreservation

import (
	"context"
	"errors"
	"testing"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

type recordingRepository struct {
	calls              int
	deadline           time.Time
	binding            reservation.Command
	cancelAfterSuccess context.CancelFunc
}

func (r *recordingRepository) Apply(ctx context.Context, c reservation.Command) (reservation.Evidence, error) {
	r.calls++
	r.deadline, _ = ctx.Deadline()
	r.binding = c
	if r.cancelAfterSuccess != nil {
		r.cancelAfterSuccess()
		return c.Evidence(), nil
	}
	return c.Evidence(), ctx.Err()
}
func (r *recordingRepository) Resolve(ctx context.Context, c reservation.Command) (*reservation.Evidence, error) {
	e, err := r.Apply(ctx, c)
	return &e, err
}
func command() reservation.Command {
	start := time.Date(2030, 1, 1, 0, 0, 0, 1, time.UTC)
	return reservation.Command{Kind: reservation.Reserve, OperationID: "10000000-0000-0000-0000-000000000001", ContestID: "10000000-0000-0000-0000-000000000002", ProblemIDs: []int64{1, 2, 3, 4}, StartsAt: start, EndsAt: start.Add(90 * time.Minute)}
}
func TestReservationTrustedAdminRequiredForAllOperations(t *testing.T) {
	for _, claims := range []auth.Claims{{}, {UserID: " ", Role: rbac.RoleAdmin}, {UserID: "actor", Role: rbac.RoleUser}, {UserID: "actor", Role: rbac.RoleModerator}, {UserID: "actor", Role: "unknown"}, {UserID: "actor", Role: rbac.RoleAdmin}} {
		for _, operation := range []string{"reserve", "reschedule", "resolve"} {
			t.Run(string(claims.Role)+operation, func(t *testing.T) {
				repo := &recordingRepository{}
				uc := New(repo)
				c := command()
				var err error
				switch operation {
				case "reserve":
					_, err = uc.Reserve(context.Background(), claims, c)
				case "reschedule":
					c.Kind = reservation.Reschedule
					c.ExpectedRevision = 1
					_, err = uc.Reschedule(context.Background(), claims, c)
				case "resolve":
					_, err = uc.Resolve(context.Background(), claims, c)
				}
				allowed := claims.UserID == "actor" && claims.Role == rbac.RoleAdmin
				if allowed {
					if err != nil || repo.calls != 1 {
						t.Fatalf("%v calls=%d", err, repo.calls)
					}
				} else if err == nil || repo.calls != 0 {
					t.Fatalf("authorization bypass: %v calls=%d", err, repo.calls)
				}
			})
		}
	}
}
func TestReservationValidationDeadlineAndCallerCancellation(t *testing.T) {
	claims := auth.Claims{UserID: "admin", Role: rbac.RoleAdmin}
	repo := &recordingRepository{}
	uc := New(repo)
	c := command()
	invalid := c
	invalid.ProblemIDs = []int64{1, 1, 2, 3}
	if _, err := uc.Reserve(context.Background(), claims, invalid); !errors.Is(err, domain.ErrInvalidInput) || repo.calls != 0 {
		t.Fatalf("%v %d", err, repo.calls)
	}
	before := time.Now()
	if _, err := uc.Reserve(context.Background(), claims, c); err != nil {
		t.Fatal(err)
	}
	if repo.deadline.Before(before) || repo.deadline.After(time.Now().Add(2*time.Second)) {
		t.Fatal("unbounded request")
	}
	c.ProblemIDs[0] = 9
	if repo.binding.ProblemIDs[0] != 1 {
		t.Fatal("binding aliases caller")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	if _, err := uc.Reserve(ctx, claims, command()); err != nil || !repo.deadline.Equal(deadline) {
		t.Fatalf("caller deadline extended: %v", err)
	}
	cancel()
	if _, err := uc.Reserve(ctx, claims, command()); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
}

func TestReservationCancellationAfterRepositorySuccess(t *testing.T) {
	for _, operation := range []string{"reserve", "reschedule", "resolve"} {
		t.Run(operation, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			repo := &recordingRepository{cancelAfterSuccess: cancel}
			uc := New(repo)
			claims := auth.Claims{UserID: "admin", Role: rbac.RoleAdmin}
			c := command()
			var err error
			switch operation {
			case "reserve":
				var got reservation.Evidence
				got, err = uc.Reserve(ctx, claims, c)
				if got.OperationID != "" {
					t.Fatal("returned successful evidence after cancellation")
				}
			case "reschedule":
				c.Kind = reservation.Reschedule
				c.ExpectedRevision = 1
				var got reservation.Evidence
				got, err = uc.Reschedule(ctx, claims, c)
				if got.OperationID != "" {
					t.Fatal("returned successful evidence after cancellation")
				}
			case "resolve":
				var got *reservation.Evidence
				got, err = uc.Resolve(ctx, claims, c)
				if got != nil {
					t.Fatal("returned resolved evidence after cancellation")
				}
			}
			if !errors.Is(err, context.Canceled) || repo.calls != 1 {
				t.Fatalf("err=%v calls=%d", err, repo.calls)
			}
		})
	}
}
