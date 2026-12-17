// Package requestctx carries transport-derived metadata through standard Go
// contexts without coupling application code to a specific HTTP framework.
package requestctx

import (
	"context"
	"github.com/google/uuid"
)

type clientIPKey struct{}

func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey{}, ip)
}

func ClientIP(ctx context.Context) (string, bool) {
	ip, ok := ctx.Value(clientIPKey{}).(string)
	return ip, ok && ip != ""
}

// Correlation is populated by trusted transport integration or internal callers.
// Accepting diagnostics does not install authenticated claims.
type correlationKey struct{}
type correlation struct{ id, source string }

func WithCorrelation(ctx context.Context, id, source string) context.Context {
	parsed, err := uuid.Parse(id)
	if err != nil || len(id) != 36 || parsed.String() != id {
		return ctx
	}
	switch source {
	case "gateway", "internal_generated", "propagated", "legacy_attempt":
	default:
		return ctx
	}
	return context.WithValue(ctx, correlationKey{}, correlation{id, source})
}
func Correlation(ctx context.Context) (string, string) {
	value, _ := ctx.Value(correlationKey{}).(correlation)
	return value.id, value.source
}

// FromTransport accepts exactly one canonical UUID, independently of any
// authenticated identity. Invalid or ambiguous input starts one new operation.
func FromTransport(ctx context.Context, values []string, source string) context.Context {
	if len(values) == 1 && ValidCorrelation(values[0]) {
		return WithCorrelation(ctx, values[0], source)
	}
	return WithCorrelation(ctx, uuid.NewString(), "internal_generated")
}

func ValidCorrelation(id string) bool {
	if len(id) != 36 {
		return false
	}
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}

func EnsureCorrelation(ctx context.Context) context.Context {
	if id, _ := Correlation(ctx); id != "" {
		return ctx
	}
	return WithCorrelation(ctx, uuid.NewString(), "internal_generated")
}

// WithoutCorrelation clears inherited diagnostics at a durable boundary while
// preserving cancellation, deadlines and other process context values.
func WithoutCorrelation(ctx context.Context) context.Context {
	return context.WithValue(ctx, correlationKey{}, correlation{})
}
