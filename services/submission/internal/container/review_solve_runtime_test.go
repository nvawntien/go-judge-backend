package container

import (
	"context"
	"errors"
	"testing"
)

func TestReviewSolveRuntimeDisabledDoesNotReadCredentials(t *testing.T) {
	for _, value := range []string{"", "false", "yes"} {
		t.Run(value, func(t *testing.T) {
			a := &App{}
			err := a.ConfigureReviewSolves(context.Background(), func(name string) string {
				if name != "SUBMISSION_PRIVATE_ENABLE_REVIEW_SOLVES" {
					t.Fatalf("unexpected private configuration lookup %s", name)
				}
				return value
			})
			if value == "yes" {
				if !errors.Is(err, errReviewSolveRuntime) {
					t.Fatalf("invalid feature setting returned %v", err)
				}
			} else if err != nil || a.reviewSolves != nil {
				t.Fatal("disabled private runtime must leave the listener unconfigured")
			}
		})
	}
}
