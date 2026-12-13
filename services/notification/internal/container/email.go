package container

import (
	notificationmail "go-judge-system/services/notification/internal/adapter/outbound/mail"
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
