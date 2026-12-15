package user

import (
	"context"
	"errors"
	"go.uber.org/zap"
	"testing"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/submission/internal/application/dto"
	"go-judge-system/services/submission/internal/domain"
	"go-judge-system/services/submission/internal/domain/entity"
)

func TestPremiumAdmissionHasNoExecutionOrDurableEffects(t *testing.T) {
	for _, role := range []rbac.Role{rbac.RoleUser, rbac.RoleModerator, rbac.RoleAdmin} {
		for _, track := range []contenttrack.Track{contenttrack.BeyondLeetcode, "", "system-design"} {
			reader := validProblemReader(42)
			reader.problem.Track = track
			claims := auth.Claims{UserID: "synthetic-owner", Role: role}
			repo := &fakeSubmissionRepository{}
			tx := &fakeTransactionManager{}
			publisher := &fakeJudgePublisher{}
			// Nil attempts prove admission never reaches attempt persistence either.
			submit := NewCreateSubmissionUseCase(repo, tx, publisher, fakeAttemptIDGenerator{}, reader, &fakeSubmissionCooldown{}, zap.NewNop())
			_, err := submit.Execute(context.Background(), claims, dto.CreateSubmissionRequest{ProblemID: 42, Language: "GO", SourceCode: "synthetic source"})
			want := domain.ErrProblemNotFound
			if track != contenttrack.BeyondLeetcode {
				want = domain.ErrProblemServiceUnavailable
			}
			if !errors.Is(err, want) {
				t.Fatalf("submit role=%s track=%q: %v", role, track, err)
			}
			if repo.createCalls != 0 || tx.called || tx.committedSubmission != nil || tx.committedOutbox {
				t.Fatal("denial entered durable transaction")
			}
			runner := &stubJudgeRunner{}
			run := NewRunCodeUseCase(reader, runner, dto.RunCodeLimits{})
			_, err = run.Execute(context.Background(), claims, validRunRequest([]dto.RunTestCaseInput{{ID: "custom", Kind: "custom", Stdin: "1"}}))
			if !errors.Is(err, want) || runner.calls != 0 {
				t.Fatalf("run role=%s track=%q: error=%v calls=%d", role, track, err, runner.calls)
			}
		}
	}
}

func TestPremiumPracticeRequiresCurrentSessionAndOwnerCheck(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		role    rbac.Role
		expiry  time.Time
		allowed bool
	}{
		{rbac.RoleUser, now.Add(time.Hour), true}, {rbac.RoleUser, now, false}, {rbac.RoleUser, time.Time{}, false},
		{rbac.RoleAdmin, time.Time{}, true}, {rbac.RoleModerator, time.Time{}, true},
	} {
		reader := validProblemReader(42)
		reader.problem.Track = contenttrack.BeyondLeetcode
		reader.problem.PremiumAccessChecked = true
		claims := auth.Claims{UserID: "learner", Role: tc.role, PremiumUntil: tc.expiry}
		if allowsPractice(reader.problem, claims, now) != tc.allowed {
			t.Fatal("exact boundary mismatch")
		}
		tx := &fakeTransactionManager{}
		submit := NewCreateSubmissionUseCase(&fakeSubmissionRepository{}, tx, &fakeJudgePublisher{}, fakeAttemptIDGenerator{}, reader, &fakeSubmissionCooldown{}, zap.NewNop())
		_, err := submit.Execute(context.Background(), claims, dto.CreateSubmissionRequest{ProblemID: 42, Language: "GO", SourceCode: "synthetic source"})
		if tc.allowed && (err != nil || !tx.committedOutbox || tx.committedSubmission == nil) || !tc.allowed && (!errors.Is(err, domain.ErrProblemNotFound) || tx.called) {
			t.Fatalf("submit %+v: %v", tc, err)
		}
		runner := &stubJudgeRunner{}
		run := NewRunCodeUseCase(reader, runner, dto.RunCodeLimits{})
		_, err = run.Execute(context.Background(), claims, validRunRequest([]dto.RunTestCaseInput{{ID: "custom", Kind: "custom", Stdin: "1"}}))
		if tc.allowed && (err != nil || runner.calls != 1) || !tc.allowed && (!errors.Is(err, domain.ErrProblemNotFound) || runner.calls != 0) {
			t.Fatalf("run %+v: %v", tc, err)
		}
		if !reader.actor.PremiumUntil.Equal(tc.expiry) {
			t.Fatal("lost signed expiry")
		}
	}
}

func TestExpiredPracticeHistoryAndTicket(t *testing.T) {
	track := contenttrack.BeyondLeetcode
	actor := auth.Claims{UserID: "learner", Role: rbac.RoleUser, PremiumUntil: time.Now().Add(-time.Second)}
	detail := NewGetSubmissionUseCase(newFakeGetSubmissionRepository(&entity.Submission{ID: 42, UserID: actor.UserID, PracticeTrack: &track, SourceCode: "private"}))
	_, err := detail.Execute(context.Background(), actor, dto.GetSubmissionRequest{SubmissionID: 42})
	if !errors.Is(err, domain.ErrSubmissionNotFound) {
		t.Fatal("expired source returned")
	}
	issuer := &fakeIssueTicketService{}
	tickets := NewIssueSubmissionStreamTicketUseCase(&fakeIssueTicketSnapshotRepository{snapshot: &entity.SubmissionStreamSnapshot{SubmissionID: 42, UserID: actor.UserID, PracticeTrack: &track}}, issuer)
	_, err = tickets.Execute(context.Background(), actor, dto.IssueSubmissionStreamTicketRequest{SubmissionID: 42})
	if !errors.Is(err, domain.ErrSubmissionNotFound) || issuer.issueCalls != 0 {
		t.Fatal("expired ticket issued")
	}
	actor.PremiumUntil = time.Now().Add(time.Minute)
	_, err = tickets.Execute(context.Background(), actor, dto.IssueSubmissionStreamTicketRequest{SubmissionID: 42})
	if err != nil || issuer.issueCalls != 1 || issuer.deadline != actor.PremiumUntil.Unix() {
		t.Fatal("missing entitlement deadline")
	}
}
