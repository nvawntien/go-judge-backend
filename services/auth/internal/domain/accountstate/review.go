package accountstate

import "time"

// ReviewAdmissionPurpose and this binding mirror the accepted Problem authority
// request. Identifiers bind an observation; they never authenticate its caller.
const ReviewAdmissionPurpose = "review-admission-v1"

type ReviewRequest struct {
	RequestID, AuthorID, ReviewID, RevisionID string
	Purpose                                   string
}

func (r ReviewRequest) Validate() error {
	for _, value := range []string{r.RequestID, r.AuthorID, r.ReviewID, r.RevisionID} {
		if _, err := CanonicalID(value); err != nil {
			return err
		}
	}
	if r.Purpose != ReviewAdmissionPurpose {
		return ErrInvalidIdentity
	}
	return nil
}

type ReviewObservation struct {
	Request    ReviewRequest
	Eligible   bool
	ObservedAt time.Time
}
