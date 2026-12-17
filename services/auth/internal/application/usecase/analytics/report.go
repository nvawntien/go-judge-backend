package analytics

import (
	"context"
	"time"

	"go-judge-system/services/auth/internal/application/port/outbound"
	d "go-judge-system/services/auth/internal/domain/analytics"
)

type SourceReport struct {
	reader outbound.KPISourceReader
	now    func() time.Time
}

func NewSourceReport(reader outbound.KPISourceReader, now func() time.Time) *SourceReport {
	if now == nil {
		now = time.Now
	}
	return &SourceReport{reader: reader, now: now}
}

func (s *SourceReport) Execute(ctx context.Context, month string) (d.Report, error) {
	if err := ctx.Err(); err != nil {
		return d.Report{}, err
	}
	interval, err := d.MonthInterval(month, s.now())
	if err != nil {
		return d.Report{}, err
	}
	if s.reader == nil {
		return d.Report{}, d.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	counts, err := s.reader.ReadKPICounts(ctx, interval)
	if ctx.Err() != nil {
		return d.Report{}, ctx.Err()
	}
	if err != nil {
		return d.Report{}, d.ErrUnavailable
	}
	return d.NewReport(interval, counts)
}
