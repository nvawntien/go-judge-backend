package schema

import "testing"

func TestPracticeRuntimeVersions(t *testing.T) {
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
