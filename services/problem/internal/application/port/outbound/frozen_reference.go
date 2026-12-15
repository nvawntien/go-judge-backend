package outbound

import (
	"context"
	"go-judge-system/pkg/judge"
)

// FrozenReference is private to Problem and its authenticated execution path.
type FrozenReference struct {
	Binding                   judge.ReferenceBinding
	Digest, Source, ObjectKey string
}
type ReferenceDispatches interface {
	ClaimReference(context.Context) (*FrozenReference, error)
}
