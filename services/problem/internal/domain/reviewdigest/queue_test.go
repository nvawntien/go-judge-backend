package reviewdigest

import "testing"

func TestReviewDigestQueueEligibility(t *testing.T) {
	for _, kind := range []ContentKind{Problem, Quiz} {
		for _, state := range []ReviewState{Pending, Claimed} {
			item := ReviewItem{Kind: kind, State: state, CurrentCycle: true, PrecheckPassed: true}
			if !item.Waiting() {
				t.Fatalf("excluded valid %s %s", kind, state)
			}
		}
	}
	// There is deliberately no digest-time author entitlement/activity input:
	// admitted waiting items remain members when those author attributes change.
}

func TestReviewDigestQueueExclusions(t *testing.T) {
	for _, kind := range []ContentKind{Problem, Quiz} {
		for _, state := range []ReviewState{Draft, Precheck, Approved, ChangesRequested, Rejected, "unknown"} {
			if (ReviewItem{Kind: kind, State: state, CurrentCycle: true, PrecheckPassed: true}).Waiting() {
				t.Fatalf("counted excluded %s %s", kind, state)
			}
		}
		for _, item := range []ReviewItem{
			{Kind: kind, State: Pending, Deleted: true, CurrentCycle: true, PrecheckPassed: true},
			{Kind: kind, State: Pending, CurrentCycle: false, PrecheckPassed: true},
			{Kind: kind, State: Pending, CurrentCycle: true, PrecheckPassed: false},
			{Kind: kind, State: Claimed, CurrentCycle: true, PrecheckPassed: true, Decided: true},
		} {
			if item.Waiting() {
				t.Fatalf("counted excluded lifecycle facts: %#v", item)
			}
		}
	}
	if (ReviewItem{Kind: "unknown", State: Pending, CurrentCycle: true, PrecheckPassed: true}).Waiting() {
		t.Fatal("counted unsupported kind")
	}
}
