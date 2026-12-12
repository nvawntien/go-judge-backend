package domain

// ReconcileStandingAttempt replaces one admitted submission's contribution with
// its applicable attempt snapshot. The owning projection transaction must persist
// the result atomically with its fact receipt. This function does not establish
// authoritative completeness or authorize post-finalization corrections.
func ReconcileStandingAttempt(current *StandingSubmission, incoming StandingSubmission) (StandingSubmission, bool, error) {
	if !validStandingSubmission(incoming) {
		return StandingSubmission{}, false, ErrStandingsEvidence
	}
	if current == nil {
		return incoming, true, nil
	}
	if !validStandingSubmission(*current) ||
		current.SubmissionID != incoming.SubmissionID || current.UserID != incoming.UserID ||
		current.ProblemID != incoming.ProblemID || !current.AdmittedAt.Equal(incoming.AdmittedAt) {
		return StandingSubmission{}, false, ErrStandingsEvidence
	}
	if incoming.AttemptRevision < current.AttemptRevision {
		return *current, false, nil
	}
	if incoming.AttemptRevision == current.AttemptRevision {
		if incoming.AttemptID != current.AttemptID {
			return StandingSubmission{}, false, ErrStandingsEvidence
		}
		if incoming.Verdict == current.Verdict || incoming.Verdict == "" {
			// A delayed pending snapshot cannot erase the terminal result of
			// that same attempt. A newer pending attempt has a higher revision.
			return *current, false, nil
		}
		if current.Verdict != "" {
			return StandingSubmission{}, false, ErrStandingsEvidence
		}
		return incoming, true, nil
	}
	if incoming.AttemptID == current.AttemptID {
		// Submission allocates each attempt's revision once. Changing a
		// revision must not turn the same immutable attempt into a rejudge.
		return StandingSubmission{}, false, ErrStandingsEvidence
	}
	return incoming, true, nil
}

func validStandingSubmission(submission StandingSubmission) bool {
	return submission.SubmissionID > 0 && submission.ProblemID > 0 &&
		IsCanonicalUUID(submission.UserID) && IsCanonicalUUID(submission.AttemptID) &&
		submission.AttemptRevision > 0 && !submission.AdmittedAt.IsZero() && standingVerdict(submission.Verdict)
}
