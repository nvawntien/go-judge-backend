//go:build contest_sql

package postgres

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

func TestLifecyclePostgreSQLStatementAccessAfterClosureAndFinalization(t *testing.T) {
	ctx, db, store, _, admission, end := runningLifecycle(t)
	statements := application.NewStatements(store)
	binding := domain.StatementBinding{ContestID: admission.Binding.ContestID, UserID: admission.Binding.UserID, ProblemID: admission.Binding.ProblemID}
	access, err := statements.AuthorizeStatement(ctx, application.ProblemStatementCaller, binding)
	if err != nil || access.Binding != binding || access.RegistrationID != admission.RegistrationID {
		t.Fatalf("running access %+v %v", access, err)
	}
	afterEnd(t, ctx, db, end)
	if _, err := application.NewResults(store, newUUID, nil).Finalize(ctx, binding.ContestID); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("unavailable snapshot should remain pending %v", err)
	}
	pending, err := statements.AuthorizeStatement(ctx, application.ProblemStatementCaller, binding)
	if err != nil || pending.ObservedAt.Before(end) || pending.AccessExpiresAt != nil {
		t.Fatalf("pending finality blocked post-end access %+v %v", pending, err)
	}
	results := application.NewResults(store, newUUID, reconciliationReply{status: "ABORTED", fence: uuid.NewString()})
	if _, err := results.Finalize(ctx, binding.ContestID); err != nil {
		t.Fatal(err)
	}
	final, err := statements.AuthorizeStatement(ctx, application.ProblemStatementCaller, binding)
	if err != nil || final.RegistrationID != access.RegistrationID || final.ScheduleRevision != access.ScheduleRevision || final.Policy != domain.RegisteredStatementPolicy {
		t.Fatalf("finality/rating dependency on read %+v %v", final, err)
	}
	other := binding
	other.UserID = uuid.NewString()
	if _, err := statements.AuthorizeStatement(ctx, application.ProblemStatementCaller, other); !errors.Is(err, application.ErrForbidden) {
		t.Fatalf("unregistered post-end access %v", err)
	}
	other = binding
	other.ProblemID = 99
	if _, err := statements.AuthorizeStatement(ctx, application.ProblemStatementCaller, other); !errors.Is(err, application.ErrForbidden) {
		t.Fatalf("foreign problem post-end access %v", err)
	}
	admissions := application.NewAdmissions(store)
	recovered, err := admissions.Admit(ctx, application.SubmissionAdmissionCaller, admission.Binding)
	if err != nil || recovered != admission {
		t.Fatalf("original operation not recoverable %+v %v", recovered, err)
	}
	newSubmission := admission.Binding
	newSubmission.OperationID = uuid.NewString()
	newSubmission.SubmissionID++
	if _, err := admissions.Admit(ctx, application.SubmissionAdmissionCaller, newSubmission); !errors.Is(err, application.ErrConflict) {
		t.Fatalf("read authority allowed a new late submission: %v", err)
	}
}
