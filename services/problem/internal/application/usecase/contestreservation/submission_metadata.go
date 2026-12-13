package contestreservation

import (
	"context"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
	"time"
)

// SubmissionMetadataUseCase is separate from administrator scheduling and
// default learner/practice reads. Only a trusted admission authority enables it.
type SubmissionMetadataUseCase struct {
	repository outbound.ContestSubmissionMetadataRepository
	authority  outbound.ContestAdmissionAuthority
}

func NewSubmissionMetadata(repository outbound.ContestSubmissionMetadataRepository, authority outbound.ContestAdmissionAuthority) *SubmissionMetadataUseCase {
	return &SubmissionMetadataUseCase{repository: repository, authority: authority}
}
func (u *SubmissionMetadataUseCase) Execute(ctx context.Context, admission reservation.Admission) (reservation.SubmissionMetadata, error) {
	if err := admission.Validate(); err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	admission.AdmittedAt = admission.AdmittedAt.UTC()
	if u.authority == nil {
		return reservation.SubmissionMetadata{}, domain.ErrPermissionDenied
	}
	if err := u.authority.AuthorizeAdmission(ctx, admission); err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	if err := ctx.Err(); err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	result, err := u.repository.GetSubmissionMetadata(ctx, admission)
	if err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	if err := ctx.Err(); err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	return result, nil
}
