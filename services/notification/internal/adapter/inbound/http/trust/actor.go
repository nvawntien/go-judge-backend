// Package trust accepts only an authenticated ingress identity supplied by approved composition.
// It never treats ordinary HTTP X-User headers, source IP or a caller boolean as provenance.
package trust

import (
	"context"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
)

type VerifiedIdentity struct{ Actor auth.Actor }
type IngressVerifier interface {
	Verify(context.Context) (VerifiedIdentity, error)
}

func Actor(ctx context.Context, v IngressVerifier) (auth.Actor, error) {
	if v == nil {
		return auth.Actor{}, domain.ErrUnauthenticated
	}
	id, err := v.Verify(ctx)
	if err != nil {
		return auth.Actor{}, domain.ErrUnauthenticated
	}
	id.Actor.TrustedIngress = true
	return id.Actor, nil
}

// GatewayHeaders is approved for Foundation tests; actual listener/certificate wiring remains disabled.
