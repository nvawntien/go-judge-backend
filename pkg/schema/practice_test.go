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
