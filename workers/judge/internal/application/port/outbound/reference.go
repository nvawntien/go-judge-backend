package outbound

import (
	"context"
	"go-judge-system/pkg/judge"
)

// ReferenceClaim is private execution material, never log or publish it.
type ReferenceClaim struct {
	Binding                            judge.ReferenceBinding
	BindingSHA256, Source, DownloadURL string
}

// ReferenceAuthority is the authenticated Problem primary. A claimed attempt
// can never be claimed again, even if the original response was lost.
type ReferenceAuthority interface {
	Claim(context.Context) (*ReferenceClaim, error)
	Seal(context.Context, judge.ReferenceOutcome) error
	Confirm(context.Context, judge.ReferenceOutcome) (bool, error)
}
