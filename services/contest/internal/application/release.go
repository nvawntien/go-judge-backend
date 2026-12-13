package application

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	d "go-judge-system/services/contest/internal/domain"
	"time"
)

// UnsupportedRelease is selected explicitly by the local release profile.
// An unavailable implemented capability must never select this provider.
type UnsupportedRelease struct {
	Start time.Time
	End   time.Time
}

func (r UnsupportedRelease) Capability(_ context.Context, q d.RatingEligibilityRequest) (string, error) {
	if r.Start.IsZero() || q.Cutoff.Before(r.Start) || !q.Cutoff.Before(r.End) {
		return "", ErrUnavailable
	}
	return d.DisqualificationNotImplemented, nil
}
func (r UnsupportedRelease) evidence(ctx context.Context, q d.RatingEligibilityRequest, policy string) (d.RatingCapabilityEvidence, error) {
	capability, e := r.Capability(ctx, q)
	if e != nil {
		return d.RatingCapabilityEvidence{}, e
	}
	v := d.RatingCapabilityEvidence{Scope: q, Complete: true, Capability: capability, Policy: policy, CoverageStartedAt: r.Start, CoverageEndedAt: &r.End}
	raw, e := json.Marshal(v)
	if e != nil {
		return d.RatingCapabilityEvidence{}, e
	}
	v.ID = uuid.NewSHA1(uuid.NameSpaceOID, raw).String()
	return v, nil
}
func (r UnsupportedRelease) Snapshot(ctx context.Context, q d.RatingEligibilityRequest) (d.RatingCapabilityEvidence, error) {
	return r.evidence(ctx, q, d.UnsupportedDisqualificationPolicy)
}

type UnsupportedFlags struct{ Release UnsupportedRelease }

func (f UnsupportedFlags) Snapshot(ctx context.Context, q d.RatingEligibilityRequest) (d.RatingFlagEvidence, error) {
	v, e := f.Release.evidence(ctx, q, "unsupported-f22-release-v1")
	return d.RatingFlagEvidence{Capability: v, FlaggedUserIDs: []string{}}, e
}
