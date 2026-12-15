package postgres

import (
	"context"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/domain"
	"gorm.io/gorm"
	"time"
)

type dashboardReader struct{ db *gorm.DB }

func NewDashboardReader(db *gorm.DB) outbound.DashboardReader { return dashboardReader{db} }
func (r dashboardReader) ReadSubmissions(ctx context.Context, start, end time.Time) (domain.SubmissionMetrics, error) {
	var m domain.SubmissionMetrics
	err := r.db.WithContext(ctx).Raw(`SELECT COUNT(*) AS total,
 COUNT(*) FILTER(WHERE status='ACCEPTED') AS accepted,
 COUNT(*) FILTER(WHERE practice_track='dsa') AS dsa,
 COUNT(*) FILTER(WHERE practice_track='beyond-leetcode') AS beyond,
 COUNT(*) FILTER(WHERE practice_track IS NULL) AS unclassified
 FROM submissions WHERE created_at>=? AND created_at<?`, start, end).Scan(&m).Error
	return m, err
}
