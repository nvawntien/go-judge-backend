package application

import (
	"context"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/analytics/internal/application/port/inbound"
	"go-judge-system/services/analytics/internal/application/port/outbound"
	"go-judge-system/services/analytics/internal/domain"
	"time"
)

type service struct {
	db  outbound.Repository
	now func() time.Time
}

func New(db outbound.Repository) inbound.Analytics { return service{db, time.Now} }
func (s service) Observe(ctx context.Context, a domain.Activity) error {
	op, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return s.db.Apply(op, a)
}
func (s service) Report(ctx context.Context, role rbac.Role, month string) (domain.Report, error) {
	if role != rbac.RoleAdmin {
		return domain.Report{}, domain.ErrAccess
	}
	bounds, err := domain.Month(month, s.now())
	if err != nil {
		return domain.Report{}, err
	}
	op, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return s.db.Read(op, bounds)
}
