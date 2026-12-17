package postgres

import (
	"context"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	"gorm.io/gorm"
	"time"
)

type dashboardReader struct{ db *gorm.DB }

func NewDashboardReader(db *gorm.DB) outbound.DashboardReader { return dashboardReader{db} }
func (r dashboardReader) ReadProblems(ctx context.Context, start, end time.Time) (domain.ProblemMetrics, error) {
	var m domain.ProblemMetrics
	err := r.db.WithContext(ctx).Raw(`WITH bounds AS (SELECT ?::timestamptz AS lo, ?::timestamptz AS hi)
 SELECT * FROM (
 SELECT count(*) AS decisions,count(*) FILTER(WHERE d.category='broken') AS broken,
 coalesce(sum(extract(epoch FROM d.decided_at-r.pending_at)),0) AS review_seconds
 FROM review_decisions d JOIN content_reviews r ON r.id=d.review_id CROSS JOIN bounds
 WHERE d.decided_at>=lo AND d.decided_at<hi
 ) reviews CROSS JOIN (
 SELECT count(*) FILTER(WHERE track='dsa') AS dsa,
 count(*) FILTER(WHERE track='beyond-leetcode') AS beyond
 FROM quiz_evaluation_attempts CROSS JOIN bounds
 WHERE occurred_at::timestamptz>=lo AND occurred_at::timestamptz<hi
 ) quizzes CROSS JOIN (
 SELECT count(DISTINCT review_id) AS failed FROM review_prechecks CROSS JOIN bounds
 WHERE outcome='failed' AND completed_at>=lo AND completed_at<hi
 ) checks`, start, end).Scan(&m).Error
	return m, err
}
