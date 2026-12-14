package contestreservation

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/dto"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
	"go-judge-system/services/problem/internal/domain/entity"
)

const statementUser = "11111111-1111-4111-8111-111111111111"
const statementContest = "22222222-2222-4222-8222-222222222222"
const statementForeign = "33333333-3333-4333-8333-333333333333"

type statementAccountFunc func(context.Context, string) (string, error)

func (f statementAccountFunc) ResolveCurrentAccount(c context.Context, n string) (string, error) {
	return f(c, n)
}

type statementAuthorityFunc func(context.Context, reservation.StatementRequest) (reservation.StatementAccess, error)

func (f statementAuthorityFunc) AuthorizeStatement(c context.Context, r reservation.StatementRequest) (reservation.StatementAccess, error) {
	return f(c, r)
}

type statementRepoFunc func(context.Context, reservation.StatementAccess) (*entity.Problem, error)

func (f statementRepoFunc) GetContestStatement(c context.Context, a reservation.StatementAccess) (*entity.Problem, error) {
	return f(c, a)
}

type statementFixture struct {
	claims                            auth.Claims
	params                            StatementParams
	access                            reservation.StatementAccess
	problem                           *entity.Problem
	accountID                         string
	accountErr, authorityErr, repoErr error
	calls                             []string
	cancelAt                          string
	cancel                            context.CancelFunc
}

func newStatementFixture() *statementFixture {
	start := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	return &statementFixture{
		claims:    auth.Claims{UserID: statementUser, Username: "verified-reader", Role: rbac.RoleUser},
		params:    StatementParams{ContestID: statementContest, ProblemID: 9007199254740993},
		access:    reservation.StatementAccess{StatementRequest: reservation.StatementRequest{UserID: statementUser, ContestID: statementContest, ProblemID: 9007199254740993}, ScheduleRevision: 7, RegistrationID: statementForeign, Policy: reservation.StatementPolicy, StartsAt: start, EndsAt: start.Add(time.Hour), EvaluatedAt: start},
		accountID: statementUser,
		problem:   &entity.Problem{ID: 9007199254740993, Track: contenttrack.DSA, Title: "Contest statement", TitleSlug: "contest-statement", Description: "Public description", InputFormat: "Two integers", OutputFormat: "Their sum", Difficulty: entity.Easy, Examples: []entity.ProblemExample{{Input: "2 3", Output: "5", Explanation: "Public sample"}}, Constraints: []string{"n <= 10"}, Hints: []string{"Add"}, TimeLimit: 1, MemoryLimit: 128, AuthorID: "PRIVATE_AUTHOR_SENTINEL", IsHidden: true, CreatedAt: start},
	}
}
func (f *statementFixture) called(stage string) {
	f.calls = append(f.calls, stage)
	if f.cancelAt == stage {
		f.cancel()
	}
}
func (f *statementFixture) usecase(t *testing.T) *StatementUseCase {
	t.Helper()
	return NewStatement(statementRepoFunc(func(_ context.Context, a reservation.StatementAccess) (*entity.Problem, error) {
		f.called("repository")
		if a != f.access {
			t.Fatal("repository did not receive exact current authority binding")
		}
		return f.problem, f.repoErr
	}), statementAuthorityFunc(func(_ context.Context, r reservation.StatementRequest) (reservation.StatementAccess, error) {
		f.called("authority")
		if r != (reservation.StatementRequest{UserID: f.claims.UserID, ContestID: f.params.ContestID, ProblemID: f.params.ProblemID}) {
			t.Fatal("authority identity differs from claims and parameters")
		}
		return f.access, f.authorityErr
	}), statementAccountFunc(func(_ context.Context, n string) (string, error) {
		f.called("account")
		if n != f.claims.Username {
			t.Fatal("lookup did not use verified username")
		}
		return f.accountID, f.accountErr
	}))
}
func assertStatementDenied(t *testing.T, got dto.ProblemDetailResponse, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
	if !reflect.DeepEqual(got, dto.ProblemDetailResponse{}) {
		t.Fatalf("denial returned statement: %+v", got)
	}
	if strings.Contains(err.Error(), "OFFICIAL_PRIVATE_SENTINEL") {
		t.Fatal("private dependency error leaked")
	}
}

func TestStatementRegisteredFromStartSafeProjection(t *testing.T) {
	for _, phase := range []string{"inclusive_start", "during", "exact_end", "after_end"} {
		t.Run(phase, func(t *testing.T) {
			f := newStatementFixture()
			switch phase {
			case "during":
				f.access.EvaluatedAt = f.access.StartsAt.Add(time.Minute)
			case "exact_end":
				f.access.EvaluatedAt = f.access.EndsAt
			case "after_end":
				f.access.EvaluatedAt = f.access.EndsAt.AddDate(20, 0, 0)
			}
			got, err := f.usecase(t).Execute(context.Background(), f.claims, f.params)
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != f.params.ProblemID || got.Track != contenttrack.DSA || got.Description != f.problem.Description || got.InputFormat != f.problem.InputFormat || got.OutputFormat != f.problem.OutputFormat || got.TimeLimit != 1 || got.MemoryLimit != 128 || !reflect.DeepEqual(got.Constraints, f.problem.Constraints) || !reflect.DeepEqual(got.Hints, f.problem.Hints) {
				t.Fatalf("incomplete safe statement: %+v", got)
			}
			raw, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var body map[string]json.RawMessage
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"author_id", "is_hidden", "testcase", "testcases", "official_inputs", "official_outputs", "storage_key", "deleted_at"} {
				if _, ok := body[key]; ok {
					t.Fatalf("private field %s: %s", key, raw)
				}
			}
			if strings.Contains(string(raw), "PRIVATE_") {
				t.Fatalf("private sentinel: %s", raw)
			}
			var examples []map[string]string
			if err := json.Unmarshal(body["examples"], &examples); err != nil {
				t.Fatal(err)
			}
			if len(examples) != 1 || examples[0]["input"] != "2 3" || examples[0]["expected_output"] != "5" || examples[0]["explanation"] != "Public sample" {
				t.Fatalf("public examples lost: %s", raw)
			}
			if _, ok := examples[0]["output"]; ok {
				t.Fatal("legacy example output key exposed")
			}
			if !reflect.DeepEqual(f.calls, []string{"account", "authority", "repository"}) {
				t.Fatal(f.calls)
			}
		})
	}
}

func TestStatementAuthorityAndRepositoryFailClosed(t *testing.T) {
	privateErr := errors.New("OFFICIAL_PRIVATE_SENTINEL")
	cases := []struct {
		name   string
		change func(*statementFixture)
		want   error
		calls  []string
	}{
		{"before_start", func(f *statementFixture) { f.access.EvaluatedAt = f.access.StartsAt.Add(-time.Nanosecond) }, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"missing_registration", func(f *statementFixture) { f.access.RegistrationID = "" }, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"foreign_user", func(f *statementFixture) { f.access.UserID = statementForeign }, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"foreign_contest", func(f *statementFixture) { f.access.ContestID = statementForeign }, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"foreign_problem", func(f *statementFixture) { f.access.ProblemID++ }, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"wrong_policy", func(f *statementFixture) { f.access.Policy = "public" }, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"unexpected_future_expiry", func(f *statementFixture) {
			expiry := f.access.EndsAt.Add(time.Hour)
			f.access.AccessExpiresAt = &expiry
		}, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"unexpected_past_expiry", func(f *statementFixture) {
			expiry := f.access.StartsAt.Add(-time.Hour)
			f.access.AccessExpiresAt = &expiry
		}, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"unexpected_zero_expiry", func(f *statementFixture) { f.access.AccessExpiresAt = &time.Time{} }, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"zero_revision", func(f *statementFixture) { f.access.ScheduleRevision = 0 }, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"negative_revision", func(f *statementFixture) { f.access.ScheduleRevision = -1 }, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"invalid_window", func(f *statementFixture) { f.access.EndsAt = f.access.StartsAt }, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"zero_evaluation", func(f *statementFixture) { f.access.EvaluatedAt = time.Time{} }, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"authority_denied", func(f *statementFixture) { f.authorityErr = domain.ErrPermissionDenied }, domain.ErrPermissionDenied, []string{"account", "authority"}},
		{"authority_outage", func(f *statementFixture) { f.authorityErr = privateErr }, reservation.ErrStatementUnavailable, []string{"account", "authority"}},
		{"stale_reservation_revision", func(f *statementFixture) { f.repoErr = reservation.ErrConflict }, reservation.ErrConflict, []string{"account", "authority", "repository"}},
		{"repository_outage", func(f *statementFixture) { f.repoErr = privateErr }, reservation.ErrStatementUnavailable, []string{"account", "authority", "repository"}},
		{"repository_missing", func(f *statementFixture) { f.repoErr = domain.ErrProblemNotFound }, domain.ErrProblemNotFound, []string{"account", "authority", "repository"}},
		{"nil_problem", func(f *statementFixture) { f.problem = nil }, domain.ErrProblemNotFound, []string{"account", "authority", "repository"}},
		{"deleted", func(f *statementFixture) { f.problem.DeletedAt = &f.access.StartsAt }, domain.ErrProblemNotFound, []string{"account", "authority", "repository"}},
		{"non_dsa", func(f *statementFixture) { f.problem.Track = contenttrack.BeyondLeetcode }, domain.ErrProblemNotFound, []string{"account", "authority", "repository"}},
		{"wrong_repository_problem", func(f *statementFixture) { f.problem.ID++ }, domain.ErrProblemNotFound, []string{"account", "authority", "repository"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newStatementFixture()
			tc.change(f)
			got, err := f.usecase(t).Execute(context.Background(), f.claims, f.params)
			assertStatementDenied(t, got, err, tc.want)
			if !reflect.DeepEqual(f.calls, tc.calls) {
				t.Fatalf("calls %v want %v", f.calls, tc.calls)
			}
		})
	}
}

func TestStatementCurrentAuthEveryReadNoCachedGrant(t *testing.T) {
	for _, mode := range []string{"suspended", "outage", "renamed_foreign_id", "malformed_id"} {
		t.Run(mode, func(t *testing.T) {
			f := newStatementFixture()
			u := f.usecase(t)
			if _, err := u.Execute(context.Background(), f.claims, f.params); err != nil {
				t.Fatal(err)
			}
			f.calls = nil
			want := domain.ErrPermissionDenied
			switch mode {
			case "suspended":
				f.accountErr = domain.ErrPermissionDenied
			case "outage":
				f.accountErr = errors.New("OFFICIAL_PRIVATE_SENTINEL")
				want = reservation.ErrStatementUnavailable
			case "renamed_foreign_id":
				f.accountID = statementForeign
			case "malformed_id":
				f.accountID = "invalid"
			}
			got, err := u.Execute(context.Background(), f.claims, f.params)
			assertStatementDenied(t, got, err, want)
			if !reflect.DeepEqual(f.calls, []string{"account"}) {
				t.Fatalf("cached eligibility or called authority: %v", f.calls)
			}
		})
	}
}

func TestStatementCancellationEvenWhenPortsIgnoreContext(t *testing.T) {
	for _, stage := range []string{"before", "account", "authority", "repository"} {
		t.Run(stage, func(t *testing.T) {
			f := newStatementFixture()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			f.cancel = cancel
			f.cancelAt = stage
			if stage == "before" {
				cancel()
			}
			got, err := f.usecase(t).Execute(ctx, f.claims, f.params)
			assertStatementDenied(t, got, err, context.Canceled)
			want := map[string]int{"before": 0, "account": 1, "authority": 2, "repository": 3}[stage]
			if len(f.calls) != want {
				t.Fatalf("calls after cancellation: %v", f.calls)
			}
		})
	}
}

func TestStatementRequiresClaimsAndCompleteDependencies(t *testing.T) {
	for _, mode := range []string{"no_claims", "bad_user", "blank_username", "invalid_contest", "invalid_problem", "nil_usecase", "nil_repository", "nil_authority", "nil_accounts"} {
		t.Run(mode, func(t *testing.T) {
			f := newStatementFixture()
			u := f.usecase(t)
			switch mode {
			case "no_claims":
				f.claims = auth.Claims{}
			case "bad_user":
				f.claims.UserID = "bad"
			case "blank_username":
				f.claims.Username = " "
			case "invalid_contest":
				f.params.ContestID = "bad"
			case "invalid_problem":
				f.params.ProblemID = 0
			case "nil_usecase":
				u = nil
			case "nil_repository":
				u.repository = nil
			case "nil_authority":
				u.authority = nil
			case "nil_accounts":
				u.accounts = nil
			}
			got, err := u.Execute(context.Background(), f.claims, f.params)
			if err == nil || !reflect.DeepEqual(got, dto.ProblemDetailResponse{}) || len(f.calls) != 0 {
				t.Fatalf("invalid request/dependencies not rejected: %+v %v %v", got, err, f.calls)
			}
		})
	}
}

func TestStatementRefreshesAuthorityAndReservationBindingEveryRead(t *testing.T) {
	f := newStatementFixture()
	u := f.usecase(t)
	if _, err := u.Execute(context.Background(), f.claims, f.params); err != nil {
		t.Fatal(err)
	}
	// A new current schedule binding must reach storage verbatim; the old grant
	// must never be cached or treated as an independent access credential.
	f.calls = nil
	f.access.ScheduleRevision++
	f.access.RegistrationID = "44444444-4444-4444-8444-444444444444"
	if _, err := u.Execute(context.Background(), f.claims, f.params); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.calls, []string{"account", "authority", "repository"}) {
		t.Fatalf("current binding not refreshed: %v", f.calls)
	}
	// Even a structurally valid positive revision is not a grant when the owning
	// repository rejects it against the current reservation.
	f.calls = nil
	f.repoErr = reservation.ErrConflict
	got, err := u.Execute(context.Background(), f.claims, f.params)
	assertStatementDenied(t, got, err, reservation.ErrConflict)
	if !reflect.DeepEqual(f.calls, []string{"account", "authority", "repository"}) {
		t.Fatal(f.calls)
	}
	// A prior successful read must not bypass a subsequent authority denial.
	f.calls = nil
	f.repoErr = nil
	f.authorityErr = domain.ErrPermissionDenied
	got, err = u.Execute(context.Background(), f.claims, f.params)
	assertStatementDenied(t, got, err, domain.ErrPermissionDenied)
	if !reflect.DeepEqual(f.calls, []string{"account", "authority"}) {
		t.Fatalf("cached authority grant: %v", f.calls)
	}
}

func TestStatementExpiredContextFailsBeforeAnyPort(t *testing.T) {
	f := newStatementFixture()
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	got, err := f.usecase(t).Execute(ctx, f.claims, f.params)
	assertStatementDenied(t, got, err, context.DeadlineExceeded)
	if len(f.calls) != 0 {
		t.Fatalf("expired request reached ports: %v", f.calls)
	}
}
