package reviewlifecycle

// Kind and State match the proposed owning lifecycle, independently of public
// visibility. No enum value by itself proves authority or queue membership.
type Kind string
type State string

const (
	Problem        Kind  = "problem"
	Quiz           Kind  = "quiz"
	Precheck       State = "precheck"
	PrecheckFailed State = "precheck_failed"
	Pending        State = "pending"
	Claimed        State = "claimed"
	Decided        State = "decided"
	Superseded     State = "superseded"
)

// FrozenBinding pins a review to exact immutable inputs. It is not trusted
// precheck evidence; the owning transaction must bind accepted authority first.
type FrozenBinding struct {
	ReviewID                    string
	ContentID                   string
	RevisionID                  string
	Kind                        Kind
	DatasetID                   string
	ReferenceSolutionRevisionID string
	ValidatorRevision           string
}

func (b FrozenBinding) Validate() error {
	if !canonicalUUID(b.ReviewID) || !canonicalUUID(b.ContentID) || !canonicalUUID(b.RevisionID) {
		return ErrInvalid
	}
	switch b.Kind {
	case Problem:
		if !canonicalUUID(b.DatasetID) || !canonicalUUID(b.ReferenceSolutionRevisionID) || b.ValidatorRevision != "" {
			return ErrInvalid
		}
	case Quiz:
		if b.DatasetID != "" || b.ReferenceSolutionRevisionID != "" || b.ValidatorRevision != QuizValidatorRevision {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

// Reservation is a transaction-local policy input. Real callers must serialize
// all kinds on the owning author row and read complete retained reservations.
// This helper deliberately has no database implementation or admission endpoint.
type Reservation struct {
	AuthorID string
	Binding  FrozenBinding
	State    State
}

// Reserve checks the cross-kind limit and retry binding before returning a copy.
// Precheck uncertainty has no separate release transition and remains live.
func Reserve(authorID string, binding FrozenBinding, existing []Reservation) ([]Reservation, error) {
	if !canonicalUUID(authorID) || binding.Validate() != nil {
		return nil, ErrInvalid
	}
	live := 0
	replay := false
	seen := make(map[string]bool, len(existing))
	liveContent := make(map[string]bool, len(existing))
	for _, reservation := range existing {
		if reservation.AuthorID != authorID || reservation.Binding.Validate() != nil || !validState(reservation.State) || seen[reservation.Binding.ReviewID] {
			return nil, ErrInvalid
		}
		seen[reservation.Binding.ReviewID] = true
		if liveState(reservation.State) {
			if liveContent[reservation.Binding.ContentID] {
				return nil, ErrInvalid
			}
			liveContent[reservation.Binding.ContentID] = true
			live++
			if reservation.Binding.ContentID == binding.ContentID && reservation.Binding.ReviewID != binding.ReviewID {
				return nil, ErrConflict
			}
		}
		if reservation.Binding.ReviewID == binding.ReviewID {
			if reservation.Binding != binding {
				return nil, ErrConflict
			}
			replay = true
		}
	}
	if live > 3 {
		return nil, ErrInvalid
	}
	result := append([]Reservation(nil), existing...)
	if replay {
		return result, nil
	}
	if live == 3 {
		return nil, ErrLimit
	}
	return append(result, Reservation{AuthorID: authorID, Binding: binding, State: Precheck}), nil
}

// Transition checks only state topology; successful Pending/claim/decision writes
// additionally require accepted external evidence, actor authorization and the
// complete owning transaction. In particular a timeout is never precheck_failed.
func Transition(from, to State) error {
	allowed := (from == Precheck && (to == Pending || to == PrecheckFailed || to == Superseded)) ||
		(from == Pending && (to == Claimed || to == Superseded)) ||
		(from == Claimed && (to == Pending || to == Decided || to == Superseded))
	if !allowed {
		return ErrConflict
	}
	return nil
}

func liveState(state State) bool { return state == Precheck || state == Pending || state == Claimed }
func validState(state State) bool {
	return liveState(state) || state == PrecheckFailed || state == Decided || state == Superseded
}
