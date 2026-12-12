package community

import "go-judge-system/services/problem/internal/domain/reviewlifecycle"

// QuizPrecheckEvidence is structural evidence only. The owning writer must
// persist it against the same admitted current review before Pending. It grants
// no admission, claim, approval or publication and carries no private payload.
type QuizPrecheckEvidence struct {
	AttemptID         string
	Binding           reviewlifecycle.FrozenBinding
	ValidatorRevision string
}

func QuizStructuralPrecheck(attemptID string, binding reviewlifecycle.FrozenBinding, revision reviewlifecycle.QuizRevision) (QuizPrecheckEvidence, error) {
	if !validID(attemptID) || binding.Validate() != nil || binding.Kind != reviewlifecycle.Quiz || revision.Validate() != nil {
		return QuizPrecheckEvidence{}, reviewlifecycle.ErrInvalid
	}
	if revision.ID() != binding.RevisionID || revision.ContentID() != binding.ContentID {
		return QuizPrecheckEvidence{}, reviewlifecycle.ErrConflict
	}
	return QuizPrecheckEvidence{AttemptID: attemptID, Binding: binding, ValidatorRevision: reviewlifecycle.QuizValidatorRevision}, nil
}
