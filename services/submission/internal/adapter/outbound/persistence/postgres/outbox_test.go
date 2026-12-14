package postgres

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"go-judge-system/services/submission/internal/domain/entity"
	"gorm.io/gorm"
	"strings"
	"testing"
	"time"
)

const testContestTopic = "judge.submission.jobs.contest"

func TestPriorityOutboxBoundedQueryAndExhaustionFilter(t *testing.T) {
	calls := 0
	db := newRepositoryReadGormDB(t, func(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
		calls++
		if len(args) != 2 || args[0].Value != int64(100) || args[1].Value != int64(100) {
			t.Fatal("lane reads exceed bounded production batch", args)
		}
		if strings.Count(q, "LIMIT ") != 2 || strings.Count(q, "retry_count<5") != 2 || strings.Count(q, "ORDER BY created_at,id") != 2 || strings.Contains(strings.ToUpper(q), "OVER (") {
			t.Fatal("unbounded or exhausted-row selection", q)
		}
		for _, part := range []string{"topic=", "topic<>", "UNION ALL"} {
			if !strings.Contains(q, part) {
				t.Fatal("missing lane selection", part)
			}
		}
		return &repositoryReadRows{columns: []string{"id", "topic", "created_at"}, values: [][]driver.Value{{int64(1), "legacy", time.Now()}, {int64(2), testContestTopic, time.Now()}}}, nil
	})
	rows, err := NewPriorityOutboxRepository(db, testContestTopic).GetPending(context.Background(), 10000)
	if err != nil || len(rows) != 2 || rows[0].Topic != testContestTopic || rows[1].Topic != "legacy" || calls != 1 {
		t.Fatal("lane query lost legacy or ordering", err)
	}
	if _, err := NewPriorityOutboxRepository(nil, testContestTopic).GetPending(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
}

func TestPriorityOutboxInterleavesFIFOAndBorrowsIdleCapacity(t *testing.T) {
	for _, counts := range [][2]int{{150, 150}, {150, 0}, {0, 150}, {1, 150}, {150, 1}, {2, 2}} {
		t.Run(fmt.Sprint(counts), func(t *testing.T) {
			var rows []OutboxMessageDAO
			for lane, count := range counts {
				for i := count; i > 0; i-- {
					topic := testContestTopic
					if lane == 1 {
						topic = "unknown.legacy"
					}
					rows = append(rows, OutboxMessageDAO{ID: int64(i + lane*1000), Topic: topic, CreatedAt: time.Unix(1, 0)})
				}
			}
			got := interleavePriorityOutbox(rows, testContestTopic, 100)
			want := min(100, counts[0]+counts[1])
			if len(got) != want {
				t.Fatal("idle slots not borrowed")
			}
			c, n := 0, 0
			last := [2]int64{}
			for i, row := range got {
				lane := 0
				if row.Topic != testContestTopic {
					lane = 1
					n++
				} else {
					c++
				}
				if row.ID <= last[lane] {
					t.Fatal("FIFO per lane not deterministic")
				}
				last[lane] = row.ID
				if counts[0] >= 100 && counts[1] >= 100 {
					wantContest := i%4 != 3
					if (row.Topic == testContestTopic) != wantContest {
						t.Fatal("expected CCCN interleaving")
					}
				}
			}
			if counts[0] >= 100 && counts[1] >= 100 && (c != 75 || n != 25) {
				t.Fatal("not 75:25")
			}
		})
	}
}

func TestPriorityOutboxSmallBatchFairness(t *testing.T) {
	var rows []OutboxMessageDAO
	for i := 1; i <= 10; i++ {
		rows = append(rows, OutboxMessageDAO{ID: int64(i), Topic: testContestTopic}, OutboxMessageDAO{ID: int64(i + 100), Topic: "normal"})
	}
	for limit := 1; limit <= 4; limit++ {
		got := interleavePriorityOutbox(rows, testContestTopic, limit)
		if len(got) != limit || got[limit-1].Topic == testContestTopic {
			t.Fatal("small batch must reserve one Normal slot", limit)
		}
	}
}

// Parent runs through TestJudgePriorityPostgres on the enrolled SQL fixture.
func testPriorityOutboxSQL(t *testing.T, db *gorm.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Keep this test's backlog isolated and roll everything back, including changes
	// to already queued rows. No truncate, schema changes or permanent fixture edits.
	sentinel := errors.New("rollback backlog fixture")
	err := NewTransactionManager(db).ExecuteInTx(ctx, func(c context.Context) error {
		conn := getDB(c, db)
		if err := conn.Model(&OutboxMessageDAO{}).Where("status=?", entity.OutboxStatusPending).Update("status", entity.OutboxStatusPublished).Error; err != nil {
			return err
		}
		// 300 exhausted oldest rows must never obscure eligible jobs in either lane.
		for _, fixture := range []struct {
			topic          string
			count, retries int
		}{{"judge.submission.jobs", 300, 5}, {testContestTopic, 300, 5}, {"unknown.legacy.topic", 200, 0}, {testContestTopic, 150, 0}} {
			if err := conn.Exec(`INSERT INTO outbox_messages(aggregate_id,topic,payload,status,retry_count,created_at)
    SELECT 1,?,'{}'::jsonb,'PENDING',?,TIMESTAMPTZ '2020-01-01' FROM generate_series(1,?)`, fixture.topic, fixture.retries, fixture.count).Error; err != nil {
				return err
			}
		}
		var indexes bool
		if err := conn.Raw(`SELECT to_regclass('idx_outbox_priority_contest_fifo') IS NOT NULL
   AND to_regclass('idx_outbox_priority_normal_fifo') IS NOT NULL
   AND to_regclass('idx_outbox_priority_pending_fifo') IS NOT NULL`).Scan(&indexes).Error; err != nil {
			return err
		}
		if !indexes {
			return errors.New("parent must install priority-outbox.sql before SQL verification")
		}
		planRows, err := conn.Raw("EXPLAIN (FORMAT JSON) "+priorityOutboxQuery(testContestTopic), 100, 100).Rows()
		if err != nil {
			return err
		}
		for planRows.Next() {
			var plan string
			if err := planRows.Scan(&plan); err != nil {
				_ = planRows.Close()
				return err
			}
			t.Log("bounded priority query plan (not a performance acceptance):", plan)
		}
		planErr := planRows.Err()
		_ = planRows.Close()
		if planErr != nil {
			return planErr
		}
		repo := NewPriorityOutboxRepository(db, testContestTopic)
		rows, err := repo.GetPending(c, 10000)
		if err != nil {
			return err
		}
		if len(rows) != 100 {
			return errors.New("not bounded to production batch")
		}
		counts := [2]int{}
		last := [2]int64{}
		for i, row := range rows {
			lane := 0
			if row.Topic != testContestTopic {
				lane = 1
			}
			counts[lane]++
			if row.RetryCount >= 5 || row.ID <= last[lane] || (row.Topic == testContestTopic) != (i%4 != 3) {
				return errors.New("retry filter, FIFO or CCCN fairness failed")
			}
			last[lane] = row.ID
		}
		if counts != [2]int{75, 25} {
			return errors.New("wrong lane ratio")
		}
		first := rows[0]
		if err := repo.MarkFailed(c, first.ID, "synthetic retry"); err != nil {
			return err
		}
		var saved OutboxMessageDAO
		if err := conn.Where("id=?", first.ID).Take(&saved).Error; err != nil {
			return err
		}
		if saved.Topic != first.Topic || saved.AggregateID != first.AggregateID || saved.RetryCount != 1 || string(saved.Payload) != string(first.Payload) {
			return errors.New("retry mutated routing or payload")
		}
		if err := repo.MarkPublished(c, first.ID); err != nil {
			return err
		}
		if err := conn.Where("id=?", first.ID).Take(&saved).Error; err != nil {
			return err
		}
		if saved.Status != entity.OutboxStatusPublished || saved.Topic != testContestTopic {
			return errors.New("publish mutated topic")
		}
		// Exhaust eligible Contest and ensure Normal borrows all capacity.
		if err := conn.Model(&OutboxMessageDAO{}).Where("topic=?", testContestTopic).Update("retry_count", 5).Error; err != nil {
			return err
		}
		rows, err = repo.GetPending(c, 100)
		if err != nil {
			return err
		}
		if len(rows) != 100 {
			return errors.New("idle Contest capacity not borrowed")
		}
		for _, row := range rows {
			if row.Topic != "unknown.legacy.topic" {
				return errors.New("legacy Normal jobs lost")
			}
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		check(err)
	}
}

func TestPriorityOutboxQueryQuotesTopicAndKeepsIndexedPredicatesLiteral(t *testing.T) {
	query := priorityOutboxQuery("contest' OR true --")
	if strings.Count(query, "'contest'' OR true --'") != 2 || strings.Count(query, "LIMIT ?") != 2 {
		t.Fatal("topic literal not safely quoted or limits not bounded", query)
	}
}
