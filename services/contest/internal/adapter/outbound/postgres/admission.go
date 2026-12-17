package postgres

import (
	"errors"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

var _ application.AdmissionTx = (*transaction)(nil)

func (t *transaction) Admission(operationID string) (*domain.Admission, error) {
	return readBody[domain.Admission](t,
		`SELECT body FROM contest_admissions WHERE contest_id=$1 AND operation_id=$2`, t.contestID, operationID)
}

func (t *transaction) InsertAdmission(admission domain.Admission) error {
	if admission.Binding.ContestID != t.contestID {
		return application.ErrConflict
	}
	err := t.writeBody(admission, `INSERT INTO contest_admissions
		(contest_id,operation_id,submission_id,user_id,problem_id,schedule_revision,body)
		VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb)`, t.contestID, admission.Binding.OperationID,
		admission.Binding.SubmissionID, admission.Binding.UserID, admission.Binding.ProblemID, admission.ScheduleRevision)
	var constraint interface{ SQLState() string }
	if errors.As(err, &constraint) && constraint.SQLState() == "23505" {
		return application.ErrConflict
	}
	return err
}
