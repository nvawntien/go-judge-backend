package outbound

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/domain/emailrecipient"
)

// EmailRecipientReader is an Auth-owning, one-query, read-only projection.
// Missing accounts return the zero Account without a distinguishable error.
// Implementations honor context and return sanitized errors without SQL causes.
// It is independent from the public UserRepository and writes no delivery state.
type EmailRecipientReader interface {
	LookupEmailRecipient(context.Context, uuid.UUID) (emailrecipient.Account, error)
}
