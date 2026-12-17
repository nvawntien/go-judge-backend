package trust

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"net/http"
	"strconv"
	"time"
)

// GatewayHeaders requires a verified TLS peer and a centrally configured gateway certificate URI.
// The URI is never a request parameter/header. No plaintext, loopback-IP or proxy-header fallback exists.
// Actual certificates/listener wiring remain platform/integration owned; the disabled server has no API routes.
type GatewayHeaders struct {
	Request     *http.Request
	GatewayURI  string
	Now         func() time.Time
	Revocations auth.Revocations
}

func exactSeconds(raw string) (int64, bool) {
	if raw == "" || (len(raw) > 1 && raw[0] == '0') {
		return 0, false
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, e := strconv.ParseInt(raw, 10, 64)
	return n, e == nil && n <= 9007199254740991
}
func (g GatewayHeaders) Verify(ctx context.Context) (VerifiedIdentity, error) {
	r := g.Request
	if r == nil || r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || g.GatewayURI == "" || g.Now == nil {
		return VerifiedIdentity{}, domain.ErrUnauthenticated
	}
	verified := false
	for _, chain := range r.TLS.VerifiedChains {
		if len(chain) > 0 {
			for _, uri := range chain[0].URIs {
				if uri.String() == g.GatewayURI {
					verified = true
				}
			}
		}
	}
	if !verified {
		return VerifiedIdentity{}, domain.ErrUnauthenticated
	}
	value := func(name string) (string, bool) {
		values := r.Header.Values(name)
		if len(values) != 1 || values[0] == "" {
			return "", false
		}
		return values[0], true
	}
	user, ok := value("X-User-ID")
	if !ok {
		return VerifiedIdentity{}, domain.ErrUnauthenticated
	}
	id, e := uuid.Parse(user)
	if e != nil || id.String() != user {
		return VerifiedIdentity{}, domain.ErrUnauthenticated
	}
	role, ok := value("X-Role")
	if !ok {
		return VerifiedIdentity{}, domain.ErrUnauthenticated
	}
	rawIAT, ok := value("X-Token-Iat")
	if !ok {
		return VerifiedIdentity{}, domain.ErrUnauthenticated
	}
	iat, ok := exactSeconds(rawIAT)
	if !ok {
		return VerifiedIdentity{}, domain.ErrUnauthenticated
	}
	rawEXP, ok := value("X-Token-Exp")
	if !ok {
		return VerifiedIdentity{}, domain.ErrUnauthenticated
	}
	exp, ok := exactSeconds(rawEXP)
	if !ok {
		return VerifiedIdentity{}, domain.ErrUnauthenticated
	}
	a := auth.Actor{UserID: id, Role: auth.Role(role), SessionIAT: iat, SessionEXP: exp, TrustedIngress: true}
	if e = a.Check(ctx, g.Now(), g.Revocations); e != nil {
		return VerifiedIdentity{}, e
	}
	return VerifiedIdentity{a}, nil
}
