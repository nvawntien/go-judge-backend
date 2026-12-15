package schema

import "os"

// Select before connecting. Premium storage requires the authenticated
// practice profile. Invalid configurations must never match a Goose ledger.
func practiceVersion(base, learning, premium int) int {
	practice := os.Getenv("LEARNING_PRACTICE_TLS_DIR") != ""
	switch os.Getenv("PREMIUM_PRACTICE_ENABLED") {
	case "", "false":
		if practice {
			return learning
		}
		return base
	case "true":
		if practice {
			return premium
		}
	}
	return -1
}

func gradedProblemVersion() int {
	version := practiceVersion(ProblemVersion, 10, 12)
	switch os.Getenv("QUIZ_DIFFICULTY_ENABLED") {
	case "", "false":
		return version
	case "true":
		if version == 12 {
			return 13
		}
	}
	return -1
}

func SubmissionRuntimeVersion() int {
	return practiceVersion(SubmissionVersion, 3, 4)
}

func ProblemRuntimeVersion() int {
	v := referenceProblemVersion()
	switch os.Getenv("CPP_TEMPLATE_ENABLED") {
	case "", "false":
		return v
	case "true":
		if v == 14 {
			return 15
		}
	}
	return -1
}

func referenceProblemVersion() int {
	version := gradedProblemVersion()
	switch os.Getenv("CODING_REFERENCE_ENABLED") {
	case "", "false":
		return version
	case "true":
		if version == 13 {
			return 14
		}
	}
	return -1
}
