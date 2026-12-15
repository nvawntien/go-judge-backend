package schema

import "testing"

func TestPracticeRuntimeVersions(t *testing.T) {
	t.Setenv("PREMIUM_PRACTICE_ENABLED", "")
	for _, tc := range []struct {
		dir                 string
		problem, submission int
	}{
		{"", 9, 2}, {"/run/astra/competition", 10, 3}, {"", 9, 2},
	} {
		t.Setenv("LEARNING_PRACTICE_TLS_DIR", tc.dir)
		if ProblemRuntimeVersion() != tc.problem || SubmissionRuntimeVersion() != tc.submission {
			t.Fatal("runtime profile did not select the exact owner versions")
		}
	}
}

func TestPremiumPracticeRequiresAuthenticatedPractice(t *testing.T) {
	for _, tc := range []struct {
		dir, enabled        string
		problem, submission int
	}{
		{"", "true", -1, -1},
		{"/run/practice", "true", 12, 4},
		{"/run/practice", "false", 10, 3},
		{"/run/practice", "TRUE", -1, -1},
		{"", "false", 9, 2},
	} {
		t.Setenv("LEARNING_PRACTICE_TLS_DIR", tc.dir)
		t.Setenv("PREMIUM_PRACTICE_ENABLED", tc.enabled)
		if ProblemRuntimeVersion() != tc.problem || SubmissionRuntimeVersion() != tc.submission {
			t.Fatalf("unexpected owner versions for %+v", tc)
		}
	}
}

func TestGradingRequiresPremiumPractice(t *testing.T) {
	t.Setenv("PREMIUM_PRACTICE_ENABLED", "true")
	t.Setenv("LEARNING_PRACTICE_TLS_DIR", "/run/practice")
	t.Setenv("QUIZ_DIFFICULTY_ENABLED", "true")
	if ProblemRuntimeVersion() != 13 || SubmissionRuntimeVersion() != 4 {
		t.Fatal("grading version")
	}
	t.Setenv("PREMIUM_PRACTICE_ENABLED", "false")
	if ProblemRuntimeVersion() != -1 {
		t.Fatal("unclassified profile accepted")
	}
	t.Setenv("QUIZ_DIFFICULTY_ENABLED", "TRUE")
	if ProblemRuntimeVersion() != -1 {
		t.Fatal("unknown setting accepted")
	}
}

func TestCodingReferenceRequiresGradedPractice(t *testing.T) {
	t.Setenv("LEARNING_PRACTICE_TLS_DIR", "/run/practice")
	t.Setenv("PREMIUM_PRACTICE_ENABLED", "true")
	t.Setenv("QUIZ_DIFFICULTY_ENABLED", "true")
	for value, want := range map[string]int{"": 13, "false": 13, "true": 14, "1": -1} {
		t.Setenv("CODING_REFERENCE_ENABLED", value)
		if ProblemRuntimeVersion() != want {
			t.Fatal(value)
		}
	}
	t.Setenv("CODING_REFERENCE_ENABLED", "true")
	t.Setenv("QUIZ_DIFFICULTY_ENABLED", "false")
	if ProblemRuntimeVersion() != -1 {
		t.Fatal("reference without graded practice")
	}
}
