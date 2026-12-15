package schema

import "os"

// The practice profile is selected before connecting. Never infer a profile
// from the observed ledger or accept a range of versions during cutover.
func ProblemRuntimeVersion() int {
	if os.Getenv("LEARNING_PRACTICE_TLS_DIR") != "" {
		return 10
	}
	return ProblemVersion
}

func SubmissionRuntimeVersion() int {
	if os.Getenv("LEARNING_PRACTICE_TLS_DIR") != "" {
		return 3
	}
	return SubmissionVersion
}
