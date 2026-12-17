package reviewdigest

type ContentKind string

const (
	Problem ContentKind = "problem"
	Quiz    ContentKind = "quiz"
)

type ReviewState string

const (
	Draft            ReviewState = "draft"
	Precheck         ReviewState = "precheck"
	Pending          ReviewState = "pending"
	Claimed          ReviewState = "claimed"
	Approved         ReviewState = "approved"
	ChangesRequested ReviewState = "changes_requested"
	Rejected         ReviewState = "rejected"
)

// ReviewItem describes the owning lifecycle facts required by a future queue
// reader. It is not a projection of Problem.IsHidden and supplies no authority
// for a missing Quiz lifecycle. Admission eligibility is checked when entering
// the queue; later changes to author entitlement or activity do not remove a
// valid waiting review (P0-R01).
type ReviewItem struct {
	Kind           ContentKind
	State          ReviewState
	Deleted        bool
	CurrentCycle   bool
	PrecheckPassed bool
	Decided        bool
}

func (item ReviewItem) Waiting() bool {
	return (item.Kind == Problem || item.Kind == Quiz) &&
		!item.Deleted && item.CurrentCycle && item.PrecheckPassed && !item.Decided &&
		(item.State == Pending || item.State == Claimed)
}
