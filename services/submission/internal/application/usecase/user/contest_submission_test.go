package user

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/submission/internal/application/dto"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
)

type contestRunnerFunc func(context.Context, auth.Claims, op.Request) (*entity.Submission, error)

func (f contestRunnerFunc) Execute(ctx context.Context, c auth.Claims, r op.Request) (*entity.Submission, error) {
	return f(ctx, c, r)
}

type practiceSubmitFunc func(context.Context, auth.Claims, dto.CreateSubmissionRequest) (dto.CreateSubmissionResponse, error)

func (f practiceSubmitFunc) Execute(ctx context.Context, c auth.Claims, r dto.CreateSubmissionRequest) (dto.CreateSubmissionResponse, error) {
	return f(ctx, c, r)
}
func contestSubmitInput() (auth.Claims, dto.CreateSubmissionRequest) {
	contest, operation := "12345678-abcd-4321-8123-123456789abc", "22345678-abcd-4321-8123-123456789abc"
	return auth.Claims{UserID: "32345678-abcd-4321-8123-123456789abc", Username: "verified", Role: rbac.RoleUser}, dto.CreateSubmissionRequest{ProblemID: 9223372036854775807, Language: "GO", SourceCode: " \nπ\r\n ", ContestID: &contest, OperationID: &operation}
}
func requireSubmitCode(t *testing.T, err error, code int) {
	t.Helper()
	var app *response.AppError
	if !errors.As(err, &app) || app.Code != code {
		t.Fatalf("error=%v want code %d", err, code)
	}
}
func noPracticeSubmit(t *testing.T) practiceSubmitFunc {
	return func(context.Context, auth.Claims, dto.CreateSubmissionRequest) (dto.CreateSubmissionResponse, error) {
		t.Fatal("contest fell back to practice")
		return dto.CreateSubmissionResponse{}, nil
	}
}

func TestContestSubmissionDispatchRetryBindingAndCurrentResponse(t *testing.T) {
	claims, req := contestSubmitInput()
	now := time.Date(2026, 12, 12, 1, 2, 3, 123456789, time.UTC)
	var firstHash string
	calls := 0
	runner := contestRunnerFunc(func(ctx context.Context, c auth.Claims, r op.Request) (*entity.Submission, error) {
		calls++
		if !reflect.DeepEqual(c, claims) || r.UserID != claims.UserID || r.ProblemID != req.ProblemID || (calls <= 2 && r.SourceCode != " \nπ\r\n ") || r.Language != entity.LanguageGo || r.ContestID != *req.ContestID || r.OperationID != *req.OperationID {
			t.Fatalf("changed binding: %+v %+v", c, r)
		}
		hash, err := r.Hash()
		if err != nil {
			t.Fatal(err)
		}
		if firstHash == "" {
			firstHash = hash
		} else if hash != firstHash {
			return nil, op.ErrConflict
		}
		status := entity.StatusPending
		if calls > 1 {
			status = entity.StatusAccepted
		}
		return &entity.Submission{ID: 901, UserID: r.UserID, ProblemID: r.ProblemID, ProblemName: "Stored title", Language: r.Language, Status: status, CreatedAt: now, CurrentAttemptID: "original-attempt"}, nil
	})
	uc := NewCreateSubmissionWithContestUseCase(noPracticeSubmit(t), runner)
	first, err := uc.Execute(context.Background(), claims, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := uc.Execute(context.Background(), claims, req)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != 901 || second.ID != 901 || first.Status != "PENDING" || second.Status != "ACCEPTED" || second.ProblemTitle != "Stored title" || second.Language != "GO" || !second.CreatedAt.Equal(now) {
		t.Fatalf("responses: %+v %+v", first, second)
	}
	// Source changes are not normalized away from the operation hash.
	req.SourceCode += " "
	_, err = uc.Execute(context.Background(), claims, req)
	requireSubmitCode(t, err, response.CodeConflict)
}

func TestContestSubmissionErrorsNeverFallBack(t *testing.T) {
	for _, tt := range []struct {
		err  error
		code int
	}{
		{op.ErrInvalid, 40000}, {op.ErrUnauthorized, 40300}, {op.ErrConflict, 40900}, {op.ErrAborted, 40900}, {op.ErrUnavailable, 50300}, {context.Canceled, 50300}, {context.DeadlineExceeded, 50300}, {errors.New("private adapter diagnostics"), 50300},
	} {
		t.Run(tt.err.Error(), func(t *testing.T) {
			claims, req := contestSubmitInput()
			uc := NewCreateSubmissionWithContestUseCase(noPracticeSubmit(t), contestRunnerFunc(func(context.Context, auth.Claims, op.Request) (*entity.Submission, error) {
				return nil, fmt.Errorf("wrapped: %w", tt.err)
			}))
			_, err := uc.Execute(context.Background(), claims, req)
			requireSubmitCode(t, err, tt.code)
			if !errors.Is(err, tt.err) {
				t.Fatal("lost error cause")
			}
		})
	}
}

func TestContestSubmissionRejectsBeforeRunner(t *testing.T) {
	for _, name := range []string{"partial", "empty", "missing actor", "missing role", "noncanonical actor", "forbidden role", "invalid problem", "invalid language", "nonexecutable language", "empty source", "large source", "canceled"} {
		t.Run(name, func(t *testing.T) {
			claims, req := contestSubmitInput()
			code := 40000
			ctx := context.Background()
			switch name {
			case "partial":
				req.OperationID = nil
			case "empty":
				v := ""
				req.ContestID = &v
			case "missing actor":
				claims.UserID = ""
				code = 40100
			case "missing role":
				claims.Role = ""
				code = 40100
			case "noncanonical actor":
				claims.UserID = "forged"
				code = 40300
			case "forbidden role":
				claims.Role = "guest"
				code = 40300
			case "invalid problem":
				req.ProblemID = 0
			case "invalid language":
				req.Language = "go"
			case "nonexecutable language":
				req.Language = "JAVASCRIPT"
			case "empty source":
				req.SourceCode = " \n"
			case "large source":
				req.SourceCode = string(make([]byte, entity.MaxSourceCodeBytes+1))
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				code = 50300
			}
			runner := contestRunnerFunc(func(context.Context, auth.Claims, op.Request) (*entity.Submission, error) {
				t.Fatal("invalid request reached runner")
				return nil, nil
			})
			_, err := NewCreateSubmissionWithContestUseCase(noPracticeSubmit(t), runner).Execute(ctx, claims, req)
			requireSubmitCode(t, err, code)
		})
	}
}

func TestContestSubmissionMissingRunnerAndUnwrappedGuard(t *testing.T) {
	claims, req := contestSubmitInput()
	var typedNil contestRunnerFunc
	for _, runner := range []ContestSubmissionRunner{nil, typedNil, contestRunnerFunc(func(context.Context, auth.Claims, op.Request) (*entity.Submission, error) { return nil, nil })} {
		_, err := NewCreateSubmissionWithContestUseCase(noPracticeSubmit(t), runner).Execute(context.Background(), claims, req)
		requireSubmitCode(t, err, 50300)
	}
	// Every practice dependency is nil: this guard must precede all side effects.
	original := NewCreateSubmissionUseCase(nil, nil, nil, nil, nil, nil, nil)
	_, err := original.Execute(context.Background(), claims, req)
	requireSubmitCode(t, err, 50300)
	req.OperationID = nil
	_, err = original.Execute(context.Background(), claims, req)
	requireSubmitCode(t, err, 40000)
}

func TestContestSubmissionPracticeUnchanged(t *testing.T) {
	claims, req := contestSubmitInput()
	req.ContestID = nil
	req.OperationID = nil
	wantErr := errors.New("practice result")
	want := dto.CreateSubmissionResponse{ID: 42, Status: "PENDING"}
	called := false
	practice := practiceSubmitFunc(func(ctx context.Context, c auth.Claims, r dto.CreateSubmissionRequest) (dto.CreateSubmissionResponse, error) {
		called = true
		if !reflect.DeepEqual(c, claims) || !reflect.DeepEqual(r, req) {
			t.Fatal("practice input changed")
		}
		return want, wantErr
	})
	got, err := NewCreateSubmissionWithContestUseCase(practice, nil).Execute(context.Background(), claims, req)
	if !called || got != want || err != wantErr {
		t.Fatalf("practice result changed: %+v %v", got, err)
	}
}

func TestContestSubmissionRetainsAllRetryHashInputs(t *testing.T) {
	claims, original := contestSubmitInput()
	var firstHash string
	runner := contestRunnerFunc(func(_ context.Context, _ auth.Claims, r op.Request) (*entity.Submission, error) {
		hash, err := r.Hash()
		if err != nil {
			t.Fatal(err)
		}
		if firstHash == "" {
			firstHash = hash
		} else if hash != firstHash {
			return nil, op.ErrConflict
		}
		return &entity.Submission{ID: 901, UserID: r.UserID, ProblemID: r.ProblemID, Language: r.Language, Status: entity.StatusPending}, nil
	})
	uc := NewCreateSubmissionWithContestUseCase(noPracticeSubmit(t), runner)
	if _, err := uc.Execute(context.Background(), claims, original); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"source", "language", "problem", "contest", "actor"} {
		t.Run(field, func(t *testing.T) {
			req, actor := original, claims
			other := "42345678-abcd-4321-8123-123456789abc"
			switch field {
			case "source":
				req.SourceCode += " "
			case "language":
				req.Language = "PYTHON"
			case "problem":
				req.ProblemID--
			case "contest":
				req.ContestID = &other
			case "actor":
				actor.UserID = other
			}
			_, err := uc.Execute(context.Background(), actor, req)
			requireSubmitCode(t, err, response.CodeConflict)
		})
	}
}

func TestContestSubmissionRejectsForeignResultBinding(t *testing.T) {
	for _, field := range []string{"actor", "problem", "zero ID", "negative ID", "language"} {
		t.Run(field, func(t *testing.T) {
			claims, req := contestSubmitInput()
			runner := contestRunnerFunc(func(_ context.Context, _ auth.Claims, r op.Request) (*entity.Submission, error) {
				submission := &entity.Submission{ID: 901, UserID: r.UserID, ProblemID: r.ProblemID, Language: r.Language, Status: entity.StatusPending}
				switch field {
				case "actor":
					submission.UserID = "42345678-abcd-4321-8123-123456789abc"
				case "problem":
					submission.ProblemID--
				case "zero ID":
					submission.ID = 0
				case "negative ID":
					submission.ID = -1
				case "language":
					submission.Language = entity.LanguagePython
				}
				return submission, nil
			})
			got, err := NewCreateSubmissionWithContestUseCase(noPracticeSubmit(t), runner).Execute(context.Background(), claims, req)
			requireSubmitCode(t, err, response.CodeServiceUnavailable)
			if got != (dto.CreateSubmissionResponse{}) {
				t.Fatalf("foreign result exposed: %+v", got)
			}
		})
	}
}

func TestContestSubmissionRejectsCanceledSuccess(t *testing.T) {
	claims, req := contestSubmitInput()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	called := false
	runner := contestRunnerFunc(func(_ context.Context, _ auth.Claims, r op.Request) (*entity.Submission, error) {
		called = true
		cancel() // Simulate a runner returning success despite canceled caller context.
		return &entity.Submission{ID: 901, UserID: r.UserID, ProblemID: r.ProblemID, Language: r.Language, Status: entity.StatusPending}, nil
	})
	got, err := NewCreateSubmissionWithContestUseCase(noPracticeSubmit(t), runner).Execute(ctx, claims, req)
	requireSubmitCode(t, err, response.CodeServiceUnavailable)
	if !called || !errors.Is(err, context.Canceled) || got != (dto.CreateSubmissionResponse{}) {
		t.Fatalf("canceled success: called=%v response=%+v error=%v", called, got, err)
	}
}
