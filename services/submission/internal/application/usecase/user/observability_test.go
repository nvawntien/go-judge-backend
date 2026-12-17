package user

import (
	"context"
	"encoding/json"
	"errors"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/services/submission/internal/application/dto"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateEventAndPayloadCorrelationFollowCommit(t *testing.T) {
	const id = "12345678-1234-4234-8234-123456789abc"
	const attempt = "22345678-1234-4234-8234-123456789abc"
	for _, rollback := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "create.jsonl")
		log := logger.NewLogger(config.LoggerConfig{Filename: path}, "release")
		publisher := &fakeJudgePublisher{}
		if rollback {
			publisher.publishErr = errors.New("SHORT_DEPENDENCY_SENTINEL")
		}
		uc := NewCreateSubmissionUseCase(&fakeSubmissionRepository{}, &fakeTransactionManager{}, publisher, fakeAttemptIDGenerator{next: attempt}, validProblemReader(2), &fakeSubmissionCooldown{}, log)
		_, err := uc.Execute(requestctx.WithCorrelation(context.Background(), id, "gateway"), auth.Claims{UserID: "fixture", Role: rbac.RoleUser}, dto.CreateSubmissionRequest{ProblemID: 2, Language: "GO", SourceCode: "SHORT_SOURCE_SENTINEL"})
		if rollback && err == nil || !rollback && err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		if rollback {
			if len(data) != 0 {
				t.Fatal("false create success")
			}
			continue
		}
		if publisher.published.CorrelationID != id {
			t.Fatal("correlation absent before serialization")
		}
		var row map[string]any
		if err := json.Unmarshal(data, &row); err != nil {
			t.Fatal(err)
		}
		if row["event"] != "submission.created" || row["correlation_id"] != id || row["attempt_id"] != attempt {
			t.Fatal(row)
		}
		if strings.Contains(string(data), "SHORT_") {
			t.Fatal("sensitive data logged")
		}
	}
}
