// Package integration contains inert checks for future reviewed feature assembly.
// Nothing in this package starts workers, binds routes, or contacts dependencies.
package integration

import (
	"reflect"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
)

// Bindings collects the existing frozen application boundaries for a complete
// assembly candidate. It is not required by the health-only disabled container:
// missing business dependencies must not prevent that container from starting.
// No feature is enabled by constructing or validating this value.
type Bindings struct {
	Inbox       outbound.InboxStore
	Revisions   outbound.RevisionReader
	Effects     outbound.EffectUnitOfWork
	Counts      outbound.ReviewCountsReader
	Directory   outbound.DigestRecipientDirectory
	Recipients  outbound.EmailRecipientResolver
	Authority   outbound.ReminderAuthority
	Deliveries  outbound.DeliveryStore
	InApp       outbound.InAppExecutor
	Mail        outbound.MailTransport
	Barrier     outbound.DeadlineBarrier
	Clock       outbound.Clock
	Revocations outbound.Revocations
}

// Validate checks interface binding completeness only, without invoking any
// dependency. Success proves neither server availability nor authorization,
// schema compatibility, physical fencing, deadline guarantees, or readiness.
// Those remain separate owning integration and lifecycle acceptance gates.
func (b Bindings) Validate() error {
	for _, dependency := range []any{
		b.Inbox, b.Revisions, b.Effects, b.Counts, b.Directory, b.Recipients,
		b.Authority, b.Deliveries, b.InApp, b.Mail, b.Barrier, b.Clock, b.Revocations,
	} {
		if dependency == nil {
			return domain.ErrUnavailable
		}
		// A typed nil bound to an interface is still missing. Nil-capable named
		// values can implement a port too, so do not check only pointer kinds.
		value := reflect.ValueOf(dependency)
		switch value.Kind() {
		case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
			if value.IsNil() {
				return domain.ErrUnavailable
			}
		}
	}
	return nil
}
