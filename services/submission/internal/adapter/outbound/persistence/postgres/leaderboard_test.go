package postgres

import (
	"context"
	"testing"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/submission/internal/application/dto"
	"gorm.io/gorm"
)

func testBoard(t *testing.T, ctx context.Context, db *gorm.DB) {
	tx := db.WithContext(ctx).Begin()
	defer tx.Rollback()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(tx.Exec(`INSERT INTO submissions(id,problem_id,problem_name,user_id,username,language,current_attempt_id,status,execution_time,memory_used,source_code,practice_track)
 SELECT id,81,'sum',actor,actor,lang,'try-'||id,'ACCEPTED',runtime,memory,'private',track FROM (VALUES
 (1,'a','GO',20,200,'dsa'),(2,'a','GO',10,300,'dsa'),(3,'b','GO',20,201,'dsa'),
 (4,'c','GO',30,150,'dsa'),(5,'d','CPP',1,10,'dsa'),(6,'e','GO',NULL,1,'dsa'),
 (7,'f','GO',0,0,NULL),(8,'g','GO',1,1,'dsa'),(9,'h','GO',1,NULL,'dsa')
 ) AS input(id,actor,lang,runtime,memory,track)`).Error)
	check(tx.Exec(`INSERT INTO submission_attempts(submission_id,attempt_id,trigger_type,status) SELECT id,current_attempt_id,'SUBMIT',CASE WHEN id=8 THEN 'WRONG_ANSWER' ELSE status END FROM submissions WHERE problem_id=81`).Error)
	repo := NewLeaderboardReader(tx)
	id := int64(1)
	query := dto.BoardQuery{ProblemID: 81, Language: "GO", SubmissionID: &id}
	rows, stats, err := repo.ReadBoard(ctx, query, "a", contenttrack.DSA)
	check(err)
	if len(rows) != 3 || rows[0].Username != "a" || rows[0].Runtime != 10 || rows[1].Rank != 2 || stats == nil || *stats != (dto.Comparison{Peers: 2, RuntimeBeaten: 1, MemoryBeaten: 1}) {
		t.Fatal("wrong cohort", rows, stats)
	}
	_, stats, err = repo.ReadBoard(ctx, query, "b", contenttrack.DSA)
	check(err)
	if stats != nil {
		t.Fatal("another learner's submission compared")
	}
	query.Language = "CPP"
	id = 5
	rows, stats, err = repo.ReadBoard(ctx, query, "d", contenttrack.DSA)
	check(err)
	if len(rows) != 1 || stats == nil || stats.Peers != 0 {
		t.Fatal("language isolation")
	}
	query.SubmissionID = nil
	rows, stats, err = repo.ReadBoard(ctx, query, "d", contenttrack.BeyondLeetcode)
	check(err)
	if len(rows) != 0 || stats != nil {
		t.Fatal("wrong track")
	}
	check(tx.Exec(`UPDATE submissions SET status='JUDGING' WHERE id=5`).Error)
	rows, _, err = repo.ReadBoard(ctx, query, "d", contenttrack.DSA)
	check(err)
	if len(rows) != 0 {
		t.Fatal("stale rejudge")
	}
}
