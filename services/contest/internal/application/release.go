package application

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	d "go-judge-system/services/contest/internal/domain"
)

// UnsupportedRelease binds the disciplinary deferral and the selected flag policy.
// An unavailable implemented capability must never select this provider.
type UnsupportedRelease struct {
	Standard    bool
	TabSwitches bool
	Start       time.Time
	End         time.Time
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
	v, e := f.Release.evidence(ctx, q, UnsupportedF22Policy)
	return d.RatingFlagEvidence{Capability: v, FlaggedUserIDs: []string{}}, e
}

const UnsupportedF22Policy = "unsupported-f22-release-v1"

// Binding is immutable for the exact approved policy pair and UTC interval.
// Local-only historic rounds never receive a standard binding.
func (r UnsupportedRelease) Binding(created time.Time) string {
	if !r.Standard || r.Start.IsZero() || created.Before(r.Start) || !created.Before(r.End) {
		return ""
	}
	flags := UnsupportedF22Policy
	if r.TabSwitches {
		flags = TabSwitchPolicy
	}
	raw := d.UnsupportedDisqualificationPolicy + "|" + flags + "|" + r.Start.UTC().Format(time.RFC3339Nano) + "|" + r.End.UTC().Format(time.RFC3339Nano)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
}

func (r UnsupportedRelease) CoversCreation(metadata d.Metadata) bool {
	if metadata.TabSwitchRule && (!r.TabSwitches || !r.Standard) {
		return false
	}
	r.TabSwitches = metadata.TabSwitchRule
	if !r.Standard {
		return metadata.RatingReleaseID == ""
	}
	return metadata.RatingReleaseID != "" && metadata.RatingReleaseID == r.Binding(metadata.CreatedAt)
}
