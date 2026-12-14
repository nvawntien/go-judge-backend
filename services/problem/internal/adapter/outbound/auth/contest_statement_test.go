package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const statementAccountID = "11111111-1111-4111-8111-111111111111"

type statementPublicUserFunc func(context.Context, *authv1.ResolvePublicUserRequest) (*authv1.ResolvePublicUserResponse, error)

func (f statementPublicUserFunc) ResolvePublicUser(c context.Context, r *authv1.ResolvePublicUserRequest, _ ...grpc.CallOption) (*authv1.ResolvePublicUserResponse, error) {
	return f(c, r)
}

func TestContestStatementAuthExistingResolvePublicUserEveryRead(t *testing.T) {
	calls := 0
	client := statementPublicUserFunc(func(ctx context.Context, r *authv1.ResolvePublicUserRequest) (*authv1.ResolvePublicUserResponse, error) {
		calls++
		if r.GetUsername() != "verified-reader" {
			t.Fatalf("wrong lookup: %q", r.GetUsername())
		}
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Second || time.Until(deadline) <= 0 {
			t.Fatalf("missing bounded deadline: %v", deadline)
		}
		if calls == 2 {
			return nil, status.Error(codes.NotFound, "PRIVATE_AUTH_SENTINEL")
		}
		return &authv1.ResolvePublicUserResponse{UserId: statementAccountID, Username: "current-name"}, nil
	})
	adapter := NewCurrentStatementAccount(client)
	id, err := adapter.ResolveCurrentAccount(context.Background(), "verified-reader")
	if err != nil || id != statementAccountID {
		t.Fatalf("lookup = %q %v", id, err)
	}
	id, err = adapter.ResolveCurrentAccount(context.Background(), "verified-reader")
	if id != "" || !errors.Is(err, domain.ErrPermissionDenied) || calls != 2 {
		t.Fatalf("cached eligibility: %q %v calls=%d", id, err, calls)
	}
}

func TestContestStatementAuthResponseAndErrorSanitization(t *testing.T) {
	cases := []struct {
		name         string
		user         *authv1.ResolvePublicUserResponse
		rpcErr, want error
	}{
		{"nil_response", nil, nil, reservation.ErrStatementUnavailable},
		{"invalid_id", &authv1.ResolvePublicUserResponse{UserId: "bad", Username: "reader"}, nil, reservation.ErrStatementUnavailable},
		{"empty_username", &authv1.ResolvePublicUserResponse{UserId: statementAccountID}, nil, reservation.ErrStatementUnavailable},
		{"blank_username", &authv1.ResolvePublicUserResponse{UserId: statementAccountID, Username: " "}, nil, reservation.ErrStatementUnavailable},
		{"not_found", nil, status.Error(codes.NotFound, "PRIVATE_AUTH_SENTINEL"), domain.ErrPermissionDenied},
		{"invalid_argument", nil, status.Error(codes.InvalidArgument, "PRIVATE_AUTH_SENTINEL"), domain.ErrPermissionDenied},
		{"suspended", nil, status.Error(codes.PermissionDenied, "PRIVATE_AUTH_SENTINEL"), reservation.ErrStatementUnavailable},
		{"unauthenticated", nil, status.Error(codes.Unauthenticated, "PRIVATE_AUTH_SENTINEL"), reservation.ErrStatementUnavailable},
		{"unavailable", nil, status.Error(codes.Unavailable, "PRIVATE_AUTH_SENTINEL"), reservation.ErrStatementUnavailable},
		{"rpc_deadline", nil, status.Error(codes.DeadlineExceeded, "PRIVATE_AUTH_SENTINEL"), reservation.ErrStatementUnavailable},
		{"rpc_canceled", nil, status.Error(codes.Canceled, "PRIVATE_AUTH_SENTINEL"), reservation.ErrStatementUnavailable},
		{"plain_error", nil, errors.New("PRIVATE_AUTH_SENTINEL"), reservation.ErrStatementUnavailable},
		{"response_with_error", &authv1.ResolvePublicUserResponse{UserId: statementAccountID, Username: "reader"}, status.Error(codes.Internal, "PRIVATE_AUTH_SENTINEL"), reservation.ErrStatementUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := NewCurrentStatementAccount(statementPublicUserFunc(func(context.Context, *authv1.ResolvePublicUserRequest) (*authv1.ResolvePublicUserResponse, error) {
				return tc.user, tc.rpcErr
			}))
			id, err := a.ResolveCurrentAccount(context.Background(), "verified-reader")
			if id != "" || !errors.Is(err, tc.want) {
				t.Fatalf("lookup = %q %v, want %v", id, err, tc.want)
			}
			if strings.Contains(err.Error(), "PRIVATE_AUTH_SENTINEL") {
				t.Fatal("raw Auth details leaked")
			}
		})
	}
}

func TestContestStatementAuthCancellationAndParentDeadline(t *testing.T) {
	for _, mode := range []string{"before", "after_ignoring_client", "expired_deadline", "shorter_parent_deadline"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			want := error(context.Canceled)
			if mode == "before" {
				cancel()
			}
			if mode == "expired_deadline" {
				var stop context.CancelFunc
				ctx, stop = context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer stop()
				want = context.DeadlineExceeded
			}
			if mode == "shorter_parent_deadline" {
				var stop context.CancelFunc
				ctx, stop = context.WithDeadline(ctx, time.Now().Add(time.Second))
				defer stop()
			}
			parentDeadline, parentHasDeadline := ctx.Deadline()
			a := NewCurrentStatementAccount(statementPublicUserFunc(func(child context.Context, _ *authv1.ResolvePublicUserRequest) (*authv1.ResolvePublicUserResponse, error) {
				if parentHasDeadline {
					d, ok := child.Deadline()
					if !ok || !d.Equal(parentDeadline) {
						t.Fatalf("parent deadline changed: %v want %v", d, parentDeadline)
					}
				}
				if mode == "after_ignoring_client" {
					cancel()
				}
				return &authv1.ResolvePublicUserResponse{UserId: statementAccountID, Username: "reader"}, nil
			}))
			id, err := a.ResolveCurrentAccount(ctx, "verified-reader")
			if mode == "shorter_parent_deadline" {
				if err != nil || id != statementAccountID {
					t.Fatalf("valid short parent: %q %v", id, err)
				}
				return
			}
			if id != "" || !errors.Is(err, want) {
				t.Fatalf("cancellation lost: %q %v want %v", id, err, want)
			}
		})
	}
}

func TestContestStatementAuthMissingClientAndUsername(t *testing.T) {
	for _, mode := range []string{"nil_receiver", "nil_client", "blank_username"} {
		t.Run(mode, func(t *testing.T) {
			var a *statementAccounts
			if mode == "nil_client" {
				a = &statementAccounts{}
			}
			if mode == "blank_username" {
				a = &statementAccounts{client: statementPublicUserFunc(func(context.Context, *authv1.ResolvePublicUserRequest) (*authv1.ResolvePublicUserResponse, error) {
					t.Fatal("blank lookup reached Auth")
					return nil, nil
				})}
			}
			username := "reader"
			if mode == "blank_username" {
				username = " "
			}
			id, err := a.ResolveCurrentAccount(context.Background(), username)
			if id != "" || !errors.Is(err, reservation.ErrStatementUnavailable) {
				t.Fatalf("missing dependency = %q %v", id, err)
			}
		})
	}
}
