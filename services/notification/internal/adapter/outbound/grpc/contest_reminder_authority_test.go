package grpc

import (
	"context"
	"crypto/tls"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	contestv1 "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type reminderClient struct {
	authorize func(context.Context, *contestv1.AuthorizeReminderAttemptRequest) (*contestv1.ReminderAttemptState, error)
	resolve   func(context.Context, *contestv1.ResolveReminderAttemptRequest) (*contestv1.ReminderAttemptState, error)
	record    func(context.Context, *contestv1.RecordReminderAttemptOutcomeRequest) (*contestv1.RecordReminderAttemptOutcomeResponse, error)
}

func (f reminderClient) AuthorizeReminderAttempt(ctx context.Context, request *contestv1.AuthorizeReminderAttemptRequest, _ ...googlegrpc.CallOption) (*contestv1.ReminderAttemptState, error) {
	return f.authorize(ctx, request)
}
func (f reminderClient) ResolveReminderAttempt(ctx context.Context, request *contestv1.ResolveReminderAttemptRequest, _ ...googlegrpc.CallOption) (*contestv1.ReminderAttemptState, error) {
	return f.resolve(ctx, request)
}
func (f reminderClient) RecordReminderAttemptOutcome(ctx context.Context, request *contestv1.RecordReminderAttemptOutcomeRequest, _ ...googlegrpc.CallOption) (*contestv1.RecordReminderAttemptOutcomeResponse, error) {
	return f.record(ctx, request)
}

func testReminderBinding() entity.ReminderBinding {
	return entity.ReminderBinding{
		ContestID: uuid.New(), ReminderID: uuid.New(), RecipientID: uuid.New(), PredecessorID: uuid.New(),
		Fence:   entity.Fence{DeliveryID: uuid.New(), AttemptID: uuid.New(), OwnerID: uuid.New(), Generation: 1<<54 + 7},
		Channel: entity.Email, Kind: entity.ThirtyMinute, ScheduleRevision: 1<<54 + 3,
		StartsAt: time.Date(2026, 12, 12, 10, 30, 0, 123456789, time.UTC),
	}
}

func grantedReminderState(b *contestv1.ReminderBinding, grantID uuid.UUID) *contestv1.ReminderAttemptState {
	return &contestv1.ReminderAttemptState{Decision: &contestv1.ReminderDecision{
		Binding: b, Decision: contestv1.ReminderDecisionClass_REMINDER_DECISION_GRANTED,
		Category: contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_ELIGIBLE, DecisionRevision: 3,
		ObservedAt: timestamppb.New(b.StartsAt.AsTime().Add(-10 * time.Second)),
		Grant: &contestv1.ReminderGrant{AuthorizationId: grantID.String(), StartsAt: b.StartsAt, NotAfter: b.StartsAt,
			AuthorizedAt: timestamppb.New(b.StartsAt.AsTime().Add(-10 * time.Second))},
	}}
}

func TestContestReminderAuthorizationBindsExactAttempt(t *testing.T) {
	b := testReminderBinding()
	id := uuid.New()
	for _, test := range []struct {
		name   string
		change func(*contestv1.ReminderAttemptState)
		want   error
	}{
		{"complete grant", func(*contestv1.ReminderAttemptState) {}, nil},
		{"changed start nanos", func(s *contestv1.ReminderAttemptState) { s.Decision.Binding.StartsAt.Nanos++ }, domain.ErrConflict},
		{"changed fence", func(s *contestv1.ReminderAttemptState) { s.Decision.Binding.WorkerFence.Generation-- }, domain.ErrConflict},
		{"early grant cutoff", func(s *contestv1.ReminderAttemptState) {
			s.Decision.Grant.NotAfter = timestamppb.New(b.StartsAt.Add(-time.Nanosecond))
		}, domain.ErrConflict},
		{"invalid timestamp", func(s *contestv1.ReminderAttemptState) { s.Decision.ObservedAt.Nanos = -1 }, domain.ErrConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &ContestReminderAuthority{client: reminderClient{authorize: func(ctx context.Context, req *contestv1.AuthorizeReminderAttemptRequest) (*contestv1.ReminderAttemptState, error) {
				if d, ok := ctx.Deadline(); !ok || time.Until(d) > 2*time.Second {
					t.Fatal("missing native call bound")
				}
				wire := req.Binding
				if wire.ContestId != b.ContestID.String() || wire.UserId != b.RecipientID.String() ||
					wire.GetPredecessorAttemptId() != b.PredecessorID.String() || wire.ScheduleRevision != b.ScheduleRevision ||
					wire.WorkerFence.Generation != b.Fence.Generation || !wire.StartsAt.AsTime().Equal(b.StartsAt) {
					t.Fatal("request could not be correlated to the exact admitted attempt")
				}
				reply := grantedReminderState(proto.CloneOf(wire), id)
				test.change(reply)
				return reply, nil
			}}}
			got, err := client.Authorize(t.Context(), b)
			if !errors.Is(err, test.want) {
				t.Fatalf("Authorize returned %v, want %v", err, test.want)
			}
			if err == nil && (got.Decision.Binding != b || got.Decision.Grant.ID != id || !got.Decision.Grant.NotAfter.Equal(b.StartsAt)) {
				t.Fatal("native reply changed immutable authority")
			}
		})
	}
}

func TestContestReminderResolvePreservesDeferredAndSealIntent(t *testing.T) {
	b := testReminderBinding()
	for _, seal := range []bool{false, true} {
		a := &ContestReminderAuthority{client: reminderClient{resolve: func(_ context.Context, req *contestv1.ResolveReminderAttemptRequest) (*contestv1.ReminderAttemptState, error) {
			want := contestv1.ResolveIntent_RESOLVE_INTENT_OBSERVE
			if seal {
				want = contestv1.ResolveIntent_RESOLVE_INTENT_SEAL_NO_GRANT
			}
			if req.Intent != want {
				t.Fatal("wrong native resolve intent")
			}
			d := &contestv1.ReminderDecision{Binding: req.Binding, DecisionRevision: 2,
				Decision:   contestv1.ReminderDecisionClass_REMINDER_DECISION_DEFERRED_NO_GRANT,
				Category:   contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_RETRY_BLOCKED,
				ObservedAt: timestamppb.New(b.StartsAt.Add(-time.Second)), RetryAfter: timestamppb.New(b.StartsAt.Add(-time.Nanosecond))}
			if seal {
				d.Decision = contestv1.ReminderDecisionClass_REMINDER_DECISION_CLOSED_NO_GRANT
				d.Category = contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_SEALED
				d.RetryAfter = nil
			}
			return &contestv1.ReminderAttemptState{Decision: d}, nil
		}}}
		got, err := a.Resolve(t.Context(), b, seal)
		if err != nil {
			t.Fatal(err)
		}
		if seal && (got.Decision.Decision != entity.DecisionClosed || got.Decision.Grant != nil) {
			t.Fatal("seal did not preserve terminal evidence")
		}
		if !seal && (got.Decision.Category != entity.RetryBlocked || got.Decision.RetryAfter == nil ||
			!got.Decision.RetryAfter.Equal(b.StartsAt.Add(-time.Nanosecond))) {
			t.Fatal("observe changed the advisory nanosecond retry hint")
		}
	}
}

func TestContestReminderReportRequiresMatchingDurableEvidence(t *testing.T) {
	b := testReminderBinding()
	e := entity.OutcomeEvidence{ID: uuid.New(), Binding: b, GrantID: uuid.New(), Outcome: entity.Indeterminate,
		RecordedAt: b.StartsAt.Add(time.Nanosecond)}
	for _, conflicting := range []bool{false, true} {
		client := &ContestReminderAuthority{client: reminderClient{record: func(_ context.Context, req *contestv1.RecordReminderAttemptOutcomeRequest) (*contestv1.RecordReminderAttemptOutcomeResponse, error) {
			if req.EvidenceId != e.ID.String() || req.AuthorizationId != e.GrantID.String() ||
				req.Outcome != contestv1.ReminderOutcome_REMINDER_OUTCOME_INDETERMINATE || !req.RecordedAt.AsTime().Equal(e.RecordedAt) {
				t.Fatal("outcome report changed local durable evidence")
			}
			state := grantedReminderState(req.Binding, e.GrantID)
			state.Outcome = &contestv1.ReminderOutcomeEvidence{Binding: req.Binding, AuthorizationId: req.AuthorizationId,
				Outcome: req.Outcome, EvidenceId: req.EvidenceId, NotificationRecordedAt: req.RecordedAt,
				CommittedAt: timestamppb.New(e.RecordedAt.Add(time.Second)), OutcomeRevision: 9}
			if conflicting {
				state.Outcome.EvidenceId = uuid.NewString()
			}
			return &contestv1.RecordReminderAttemptOutcomeResponse{State: state}, nil
		}}}
		got, err := client.RecordOutcome(t.Context(), e)
		if conflicting {
			if !errors.Is(err, domain.ErrConflict) {
				t.Fatalf("conflicting evidence returned %v", err)
			}
		} else if err != nil || got.Outcome.OutcomeRevision != 9 || !got.Outcome.RecordedAt.Equal(e.RecordedAt) {
			t.Fatalf("report did not preserve the independent authority revision: %v", err)
		}
	}
}

func TestContestReminderDoesNotUseRepliesAfterCancellation(t *testing.T) {
	b := testReminderBinding()
	ctx, cancel := context.WithCancel(t.Context())
	a := &ContestReminderAuthority{client: reminderClient{authorize: func(_ context.Context, req *contestv1.AuthorizeReminderAttemptRequest) (*contestv1.ReminderAttemptState, error) {
		cancel()
		return grantedReminderState(req.Binding, uuid.New()), nil
	}}}
	if _, err := a.Authorize(ctx, b); !errors.Is(err, context.Canceled) {
		t.Fatalf("accepted reply after cancellation: %v", err)
	}
	a.client = reminderClient{authorize: func(context.Context, *contestv1.AuthorizeReminderAttemptRequest) (*contestv1.ReminderAttemptState, error) {
		return nil, status.Error(codes.PermissionDenied, "private upstream detail")
	}}
	if _, err := a.Authorize(t.Context(), b); err != domain.ErrForbidden {
		t.Fatalf("private upstream status escaped the adapter: %v", err)
	}
}

func TestContestReminderRejectsUnapprovedTransport(t *testing.T) {
	for _, cfg := range []*tls.Config{nil, {InsecureSkipVerify: true}, {ServerName: "contest.internal"}} {
		if _, err := NewContestReminderAuthority("contest.internal:443", cfg); err != domain.ErrUnapproved {
			t.Fatalf("unapproved private transport accepted: %v", err)
		}
	}
}
