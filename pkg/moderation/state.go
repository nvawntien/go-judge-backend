package moderation

type State string

const (
	Precheck       State = "precheck"
	PrecheckFailed State = "precheck_failed"
	Pending        State = "pending"
	Claimed        State = "claimed"
	Decided        State = "decided"
	Superseded     State = "superseded"
)

func Transition(from, to State) error {
	allowed := (from == Precheck && (to == Pending || to == PrecheckFailed || to == Superseded)) ||
		(from == Pending && (to == Claimed || to == Superseded)) ||
		(from == Claimed && (to == Pending || to == Decided || to == Superseded))
	if !allowed {
		return ErrConflict
	}
	return nil
}
