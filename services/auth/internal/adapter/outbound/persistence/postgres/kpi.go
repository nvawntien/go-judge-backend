package postgres

import (
	"context"
	"go-judge-system/pkg/schema"
	"time"

	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain/analytics"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type KPISourceReader struct{ db *gorm.DB }

var _ outbound.KPISourceReader = (*KPISourceReader)(nil)

func NewKPISourceReader(db *gorm.DB) (*KPISourceReader, error) {
	if db == nil || db.Config == nil {
		return nil, analytics.ErrUnavailable
	}
	return &KPISourceReader{db: db.Session(&gorm.Session{NewDB: true, Logger: logger.Discard})}, nil
}

// First choose the user's earliest qualifying checkout across all retained
// history, then apply the report interval. Audit replay is already prevented by
// Membership's request key; grouping also prevents subsequent purchases counting.
const kpiSourceQuery = `WITH first_checkouts AS (
 SELECT user_id, min(created_at) AS converted_at
 FROM public.membership_audit
 WHERE action = 'checkout' AND premium_until > created_at
 AND (previous_premium_until IS NULL OR previous_premium_until <= created_at)
 GROUP BY user_id
)
SELECT
 (SELECT count(*) FROM public.users WHERE created_at >= ? AND created_at < ?) AS accounts_created,
 (SELECT count(*) FROM first_checkouts WHERE converted_at >= ? AND converted_at < ?) AS first_qualifying_mock_checkouts`

func (r *KPISourceReader) ReadKPICounts(ctx context.Context, interval analytics.Interval) (analytics.Counts, error) {
	if err := ctx.Err(); err != nil {
		return analytics.Counts{}, err
	}
	if r == nil || r.db == nil || interval.EndExclusive.IsZero() || interval.Start.After(interval.EndExclusive) {
		return analytics.Counts{}, analytics.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var counts analytics.Counts
	result := r.db.WithContext(ctx).Raw(kpiSourceQuery, interval.Start, interval.EndExclusive, interval.Start, interval.EndExclusive).Scan(&counts)
	if ctx.Err() != nil {
		return analytics.Counts{}, ctx.Err()
	}
	if result.Error != nil || result.RowsAffected != 1 || counts.AccountsCreated < 0 || counts.FirstQualifyingMockCheckouts < 0 {
		return analytics.Counts{}, analytics.ErrUnavailable
	}
	if schema.AuthRuntimeVersion() >= 7 {
		observed := &analytics.ObservedVerifications{Weeks: []analytics.VerificationWeek{}}
		// Bucket first recorded verifications by Monday UTC. A redelivery or
		// reverification in a later week cannot create a second registration.
		err := r.db.WithContext(ctx).Raw(`WITH first_seen AS (
   SELECT f.aggregate_key, min(f.fact_time::timestamptz) AS verified_at
   FROM public.outbox_facts f JOIN public.outbox_publications p ON p.fact_id=f.id
   WHERE f.producer='auth' AND f.kind='user' AND p.full_type=? GROUP BY f.aggregate_key
  )
  SELECT to_char(date_trunc('week',verified_at AT TIME ZONE 'UTC'),'YYYY-MM-DD') AS week_start,
   count(*) AS accounts FROM first_seen WHERE verified_at>=? AND verified_at<? GROUP BY 1 ORDER BY 1`,
			verifiedType, interval.Start, interval.EndExclusive).Scan(&observed.Weeks).Error
		if err != nil {
			return analytics.Counts{}, analytics.ErrUnavailable
		}
		counts.Observed = observed
	}
	return counts, nil
}
