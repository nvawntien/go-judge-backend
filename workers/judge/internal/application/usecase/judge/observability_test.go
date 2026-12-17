package judge

import (
	"context"
	"encoding/json"
	"go-judge-system/pkg/config"
	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/logger"
	"go-judge-system/workers/judge/internal/application/port/outbound"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJudgeUserVerdictsRemainInformational(t *testing.T) {
	for _, verdict := range []string{"ACCEPTED", "WRONG_ANSWER", "COMPILATION_ERROR", "RUNTIME_ERROR", "TIME_LIMIT_EXCEEDED", "MEMORY_LIMIT_EXCEEDED", "OUTPUT_LIMIT_EXCEEDED", "SYSTEM_ERROR"} {
		t.Run(verdict, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "execution.jsonl")
			log := logger.NewLogger(config.LoggerConfig{Filename: path}, "release")
			secret := "SHORT_COMPILER_SANDBOX_SENTINEL"
			uc := NewProcessJudgeJobUseCase(&fakeExecutor{result: &outbound.ExecutionResult{Status: verdict, CompileOutput: &secret, Error: &secret}}, &fakeResultPublisher{}, &fakeMetadataReader{metadata: outbound.ProblemTestCaseMetadata{ProblemID: 2, TestCount: 1, Version: 1, TimeLimitMS: 1000, MemoryLimitKB: 262144}}, &fakeOfficialLoader{testCases: []outbound.ExecutionTestCase{{Index: 1}}}, log)
			attempt := "22345678-1234-4234-8234-123456789abc"
			if err := uc.Execute(context.Background(), &pkgjudge.JobMessage{SubmissionID: 1, AttemptID: attempt, SourceCode: secret}); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), "SHORT_") {
				t.Fatal("sensitive details leaked")
			}
			completed := 0
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				var row map[string]any
				if err := json.Unmarshal([]byte(line), &row); err != nil {
					t.Fatal(err)
				}
				if row["event"] == "judge.execution.completed" {
					completed++
					level := "info"
					if verdict == "SYSTEM_ERROR" {
						level = "error"
					}
					if row["level"] != level || row["verdict"] != verdict || row["correlation_id"] != attempt || row["correlation_source"] != "legacy_attempt" {
						t.Fatal(row)
					}
				}
			}
			if completed != 1 {
				t.Fatal("missing completed execution")
			}
		})
	}
}
