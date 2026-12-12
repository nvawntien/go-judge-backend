package container

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	notificationmail "go-judge-system/services/notification/internal/adapter/outbound/mail"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/application/port/outbound"
	emailcase "go-judge-system/services/notification/internal/application/usecase/email"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// NewEmailController composes the existing durable controller with the bounded
// sender and supplied owning ports. It registers no scheduler/listener and cannot
// enable the Foundation server's disabled feature flags. Callers must supply the
// approved current-recipient client and promoted owning store before activation.
func NewEmailController(cfg notificationmail.Config, store outbound.DeliveryStore, recipients outbound.EmailRecipientResolver, clock entity.Clock) (*emailcase.Controller, error) {
	if store == nil || recipients == nil || clock == nil {
		return nil, domain.ErrUnapproved
	}
	transport, err := notificationmail.NewSMTP(cfg)
	if err != nil {
		return nil, err
	}
	return &emailcase.Controller{Store: store, Recipients: recipients, Transport: transport, Clock: clock, Timeout: cfg.Timeout}, nil
}

// EmailWorker advances one fenced attempt at a time. The owning runtime
// supplies supervision, exact intake and the authenticated private clients.
type EmailWorker struct {
	Store      *postgres.EmailDeliveryCandidate
	controller *emailcase.Controller
	authority  emailcase.AttemptAuthority
	clock      entity.Clock
}

func NewEmailWorker(cfg notificationmail.Config, primary *pgxpool.Pool, owner uuid.UUID, recipients outbound.EmailRecipientResolver, authority emailcase.AttemptAuthority, clock entity.Clock) (*EmailWorker, error) {
	if authority == nil {
		return nil, domain.ErrUnapproved
	}
	store, err := postgres.NewEmailDeliveryStore(primary, owner)
	if err != nil {
		return nil, err
	}
	controller, err := NewEmailController(cfg, store, recipients, clock)
	if err != nil {
		return nil, err
	}
	return &EmailWorker{Store: store, controller: controller, authority: authority, clock: clock}, nil
}

// ClaimAndProcess returns the allocated fence even when the claim's commit
// reply is lost. Recovery must inspect that same fence before doing more work.
func (w *EmailWorker) ClaimAndProcess(ctx context.Context, delivery uuid.UUID) (entity.Fence, entity.AttemptState, error) {
	fence, err := w.Store.Claim(ctx, delivery, w.clock.Now())
	if err != nil {
		return fence, entity.AttemptState{}, err
	}
	state, err := w.Process(ctx, fence)
	return fence, state, err
}

func (w *EmailWorker) Process(ctx context.Context, fence entity.Fence) (entity.AttemptState, error) {
	binding, err := w.Store.ClaimedEmailBinding(ctx, fence)
	if err != nil {
		return entity.AttemptState{}, err
	}
	if state, found, err := w.Store.AcknowledgedEmailOutcome(ctx, binding); err != nil || found {
		return state, err
	}
	state, err := w.controller.ProcessAttempt(ctx, w.authority, binding)
	if err != nil || state.Outcome == nil {
		return state, err
	}
	if err := w.Store.AcknowledgeEmailReport(ctx, *state.Outcome); err != nil {
		return entity.AttemptState{}, err
	}
	return state, nil
}

func (w *EmailWorker) ScheduleRetry(ctx context.Context, decision entity.ReminderDecision, next time.Time) error {
	return w.controller.ScheduleRetry(ctx, decision, next)
}

// Run is the owning supervisor's blocking Email entry point. After verifying
// schema and authorities, start it with the runtime context. Cancel that
// context and wait for Run to return within the existing shutdown budget
// before closing the SMTP or private authority dependencies.
func (w *EmailWorker) Run(ctx context.Context, report func(error)) error {
	if w == nil || w.Store == nil || w.controller == nil || w.authority == nil {
		return domain.ErrUnapproved
	}
	return emailcase.RunWorker(ctx, w.Store, w, w.clock, report)
}
