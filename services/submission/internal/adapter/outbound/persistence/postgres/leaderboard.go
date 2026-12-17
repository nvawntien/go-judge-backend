package postgres

import (
	"context"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/submission/internal/application/dto"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"gorm.io/gorm"
)

type boardReader struct{ primary *gorm.DB }

func NewLeaderboardReader(primary *gorm.DB) outbound.LeaderboardReader { return boardReader{primary} }

// The personal result may be slower than the viewer's best. Keep the full
// comparison cohort in the same statement snapshot as the visible top 20.
const boardSQL = `WITH measured AS MATERIALIZED (
 SELECT s.id,s.user_id,s.username,s.execution_time,s.memory_used,a.testcase_version,a.test_count,a.dataset_checksum
 FROM submissions s JOIN submission_attempts a
 ON a.submission_id=s.id AND a.attempt_id=s.current_attempt_id
 WHERE s.problem_id=? AND s.language=? AND s.practice_track=?
 AND s.status='ACCEPTED' AND a.status='ACCEPTED'
 AND a.testcase_version>0 AND a.test_count>0 AND a.dataset_checksum ~ '^[a-f0-9]{64}$'
 AND s.execution_time>=0 AND s.memory_used>=0
 AND NOT EXISTS(SELECT 1 FROM contest_submission_operations o WHERE o.submission_id=s.id)
), cohort AS (
 SELECT testcase_version,test_count,dataset_checksum FROM measured
 WHERE ?::bigint IS NULL OR (id=? AND user_id=?)
 ORDER BY testcase_version DESC,id DESC LIMIT 1
), eligible AS (
 SELECT m.*,CASE WHEN ?='memory' THEN memory_used ELSE execution_time END AS primary_metric,
 CASE WHEN ?='memory' THEN execution_time ELSE memory_used END AS secondary_metric
 FROM measured m JOIN cohort USING(testcase_version,test_count,dataset_checksum)
), best AS (
 SELECT DISTINCT ON (user_id) * FROM eligible
 ORDER BY user_id,primary_metric,secondary_metric,id
), mine AS (
 SELECT * FROM eligible WHERE id=? AND user_id=?
), summary AS (
 SELECT count(*) AS peers,
 count(*) FILTER (WHERE b.execution_time>m.execution_time) AS runtime_beaten,
 count(*) FILTER (WHERE b.memory_used>m.memory_used) AS memory_beaten
 FROM mine m JOIN best b ON b.user_id<>m.user_id
)
SELECT b.user_id,b.username,b.execution_time AS runtime,b.memory_used AS memory,
 row_number() OVER (ORDER BY b.primary_metric,b.secondary_metric,b.id) AS rank,
 EXISTS(SELECT FROM mine) AS matched,c.peers,c.runtime_beaten,c.memory_beaten
 FROM best b CROSS JOIN summary c ORDER BY rank LIMIT 20`

func (r boardReader) ReadBoard(ctx context.Context, q dto.BoardQuery, actor string, track contenttrack.Track) ([]outbound.RankedResult, *dto.Comparison, error) {
	var rows []struct {
		outbound.RankedResult `gorm:"embedded"`
		dto.Comparison        `gorm:"embedded"`
		Matched               bool
	}
	err := r.primary.WithContext(ctx).Raw(boardSQL, q.ProblemID, q.Language, track, q.SubmissionID, q.SubmissionID, actor, q.Order, q.Order, q.SubmissionID, actor).Scan(&rows).Error
	if err != nil {
		return nil, nil, err
	}
	var comparison *dto.Comparison
	if len(rows) > 0 && rows[0].Matched {
		comparison = &rows[0].Comparison
	}
	list := make([]outbound.RankedResult, len(rows))
	for i, r := range rows {
		list[i] = r.RankedResult
	}
	return list, comparison, nil
}
