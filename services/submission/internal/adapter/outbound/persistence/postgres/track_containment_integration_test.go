package postgres

import (
	"context"
	"errors"
	"go.uber.org/zap"
	"testing"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/submission/internal/application/dto"
	"go-judge-system/services/submission/internal/application/usecase/user"
	"go-judge-system/services/submission/internal/domain"
	"gorm.io/gorm"
)

type fixtureTrackReader struct{ track contenttrack.Track }

func (r fixtureTrackReader) GetProblem(context.Context, int64, dto.ProblemActor) (dto.ProblemMetadata, error) {
	return dto.ProblemMetadata{ID: 42, Title: "Synthetic premium fixture", Slug: "premium-fixture", Track: r.track}, nil
}
func (r fixtureTrackReader) GetTestCaseMetadata(context.Context, int64) (dto.ProblemTestCaseMetadata, error) {
	panic("denied admission requested package")
}

// Called only after VerifyFixture on the existing enrolled empty owning database.
func testDeniedTrackLeavesNoSecondaryData(t *testing.T, db *gorm.DB) {
	ctx := context.Background()
	repo := NewSubmissionRepository(db)
	for _, role := range []rbac.Role{rbac.RoleUser, rbac.RoleModerator, rbac.RoleAdmin} {
		for _, track := range []contenttrack.Track{contenttrack.BeyondLeetcode, "", "system-design"} {
			claims := auth.Claims{UserID: "synthetic-owner", Role: role}
			uc := user.NewCreateSubmissionUseCase(repo, NewTransactionManager(db), nil, nil, fixtureTrackReader{track}, nil, zap.NewNop(), NewSubmissionAttemptRepository(db))
			_, err := uc.Execute(ctx, claims, dto.CreateSubmissionRequest{ProblemID: 42, Language: "GO", SourceCode: "synthetic"})
			want := domain.ErrProblemNotFound
			if track != contenttrack.BeyondLeetcode {
				want = domain.ErrProblemServiceUnavailable
			}
			if !errors.Is(err, want) {
				t.Fatalf("role=%s track=%q: %v", role, track, err)
			}
			run := user.NewRunCodeUseCase(fixtureTrackReader{track}, nil, dto.RunCodeLimits{})
			_, err = run.Execute(ctx, claims, dto.RunCodeRequest{ProblemID: 42, Language: "GO", SourceCode: "synthetic", TestCases: []dto.RunTestCaseInput{{ID: "custom", Kind: "custom"}}})
			if !errors.Is(err, want) {
				t.Fatalf("run: %v", err)
			}
		}
	}
	for _, table := range []string{"submissions", "submission_attempts", "outbox_messages", "submission_results"} {
		var count int64
		if err := db.Table(table).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("denial populated %s", table)
		}
	}
	claims := auth.Claims{UserID: "synthetic-owner", Role: rbac.RoleUser}
	history, err := user.NewListMySubmissionsUseCase(repo).Execute(ctx, claims, dto.ListMySubmissionsRequest{})
	if err != nil || len(history.Items) != 0 {
		t.Fatalf("history: %v", err)
	}
	_, err = user.NewGetSubmissionUseCase(NewCurrentSubmissionDetailRepository(db)).Execute(ctx, claims, dto.GetSubmissionRequest{SubmissionID: 42})
	if !errors.Is(err, domain.ErrSubmissionNotFound) {
		t.Fatalf("detail: %v", err)
	}
	_, err = user.NewIssueSubmissionStreamTicketUseCase(NewSubmissionStreamSnapshotRepository(db), nil).Execute(ctx, claims, dto.IssueSubmissionStreamTicketRequest{SubmissionID: 42})
	if !errors.Is(err, domain.ErrSubmissionNotFound) {
		t.Fatalf("ticket: %v", err)
	}
	stats, err := user.NewGetMyProfileStatsUseCase(NewProfileStatsRepository(db)).Execute(ctx, claims)
	if err != nil || stats.TotalSubmissions != 0 {
		t.Fatalf("stats: %v", err)
	}
}
