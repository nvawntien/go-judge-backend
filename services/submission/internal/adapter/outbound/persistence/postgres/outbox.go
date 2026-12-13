package postgres

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/domain/entity"

	"gorm.io/gorm"
)

type OutboxMessageDAO struct {
	ID          int64      `gorm:"primaryKey;autoIncrement"`
	AggregateID int64      `gorm:"not null;index"`
	Topic       string     `gorm:"type:varchar(255);not null"`
	Payload     []byte     `gorm:"type:jsonb;not null"`
	Status      string     `gorm:"type:varchar(20);not null;default:'PENDING';index"`
	CreatedAt   time.Time  `gorm:"autoCreateTime;not null"`
	PublishedAt *time.Time `gorm:"type:timestamptz"`
	RetryCount  int        `gorm:"not null;default:0"`
	ErrorReason *string    `gorm:"type:text"`
}

func (OutboxMessageDAO) TableName() string { return "outbox_messages" }

type outboxRepository struct {
	db           *gorm.DB
	contestTopic string
	priority     bool
}

func NewOutboxRepository(db *gorm.DB) outbound.OutboxRepository {
	return &outboxRepository{db: db}
}

// NewPriorityOutboxRepository changes selection only; every mutation remains
// the existing Outbox implementation. Empty Contest topic treats all as Normal.
func NewPriorityOutboxRepository(db *gorm.DB, contestTopic string) outbound.OutboxRepository {
	return &outboxRepository{db: db, contestTopic: contestTopic, priority: true}
}

// Each lane is bounded BEFORE combining/sorting. Candidate partial FIFO indexes
// cover the configured Contest topic and its complement, including legacy topics.
// No window or materialization over the pending backlog is required.
const priorityOutboxSQL = `WITH contest AS (
 SELECT * FROM outbox_messages
 WHERE status='PENDING' AND retry_count<5 AND topic=%s
 ORDER BY created_at,id LIMIT ?
), normal AS (
 SELECT * FROM outbox_messages
 WHERE status='PENDING' AND retry_count<5 AND topic<>%s
 ORDER BY created_at,id LIMIT ?
)
 SELECT * FROM contest UNION ALL SELECT * FROM normal`

// Literal predicates keep the lane partial indexes usable even when PostgreSQL
// switches prepared statements to generic plans. Values are SQL-quoted here;
// batch limits remain bound parameters. Index predicates must match this topic.
func priorityOutboxQuery(contestTopic string) string {
	topic := "'" + strings.ReplaceAll(contestTopic, "'", "''") + "'"
	return fmt.Sprintf(priorityOutboxSQL, topic, topic)
}

const priorityOutboxBatch = 100 // Existing production relay batch; no new queue.

func (r *outboxRepository) priorityPending(ctx context.Context, limit int) ([]OutboxMessageDAO, error) {
	if limit <= 0 {
		return nil, nil
	}
	if limit > priorityOutboxBatch {
		limit = priorityOutboxBatch
	}
	var rows []OutboxMessageDAO
	db := getDB(ctx, r.db).WithContext(ctx)
	if r.contestTopic == "" {
		if err := db.Where("status = ? AND retry_count < 5", entity.OutboxStatusPending).Order("created_at,id").Limit(limit).Find(&rows).Error; err != nil {
			return nil, err
		}
		return rows, nil
	}
	if err := db.Raw(priorityOutboxQuery(r.contestTopic), limit, limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return interleavePriorityOutbox(rows, r.contestTopic, limit), nil
}

func interleavePriorityOutbox(rows []OutboxMessageDAO, contestTopic string, limit int) []OutboxMessageDAO {
	contest, normal := make([]OutboxMessageDAO, 0, len(rows)), make([]OutboxMessageDAO, 0, len(rows))
	for _, row := range rows {
		if row.Topic == contestTopic {
			contest = append(contest, row)
		} else {
			normal = append(normal, row)
		}
	}
	// UNION ALL has no ordering guarantee. Sorting only <=200 bounded candidates
	// also preserves deterministic FIFO when timestamps tie.
	fifo := func(rows []OutboxMessageDAO) {
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].CreatedAt.Equal(rows[j].CreatedAt) {
				return rows[i].ID < rows[j].ID
			}
			return rows[i].CreatedAt.Before(rows[j].CreatedAt)
		})
	}
	fifo(contest)
	fifo(normal)
	result := make([]OutboxMessageDAO, 0, limit)
	c, n := 0, 0
	for len(result) < limit && (c < len(contest) || n < len(normal)) {
		// Reserve one Normal slot for small batches too. Batch 1 prefers Normal;
		// stateless calls of size 1 cannot promise both lanes progress. Production
		// size 100 gives 75:25 with both backlogs, borrowing either idle lane.
		useNormal := n < len(normal) && (c == len(contest) || len(result)%4 == 3 || (n == 0 && len(result) == limit-1))
		if useNormal {
			result = append(result, normal[n])
			n++
		} else {
			result = append(result, contest[c])
			c++
		}
	}
	return result
}

func (r *outboxRepository) Create(ctx context.Context, message *entity.OutboxMessage) error {
	dao := &OutboxMessageDAO{
		AggregateID: message.AggregateID,
		Topic:       message.Topic,
		Payload:     message.Payload,
		Status:      message.Status,
	}

	db := getDB(ctx, r.db)
	if err := db.Create(dao).Error; err != nil {
		return fmt.Errorf("create outbox message: %w", err)
	}

	message.ID = dao.ID
	message.CreatedAt = dao.CreatedAt
	return nil
}

func (r *outboxRepository) GetPending(ctx context.Context, limit int) ([]*entity.OutboxMessage, error) {
	var daos []OutboxMessageDAO
	if r.priority {
		var err error
		daos, err = r.priorityPending(ctx, limit)
		if err != nil {
			return nil, fmt.Errorf("fetch pending outbox messages: %w", err)
		}
	} else {
		db := getDB(ctx, r.db)
		if err := db.Where("status = ?", entity.OutboxStatusPending).Limit(limit).Find(&daos).Error; err != nil {
			return nil, fmt.Errorf("fetch pending outbox messages: %w", err)
		}
	}

	msgs := make([]*entity.OutboxMessage, len(daos))
	for i, dao := range daos {
		msgs[i] = &entity.OutboxMessage{
			ID:          dao.ID,
			AggregateID: dao.AggregateID,
			Topic:       dao.Topic,
			Payload:     dao.Payload,
			Status:      dao.Status,
			CreatedAt:   dao.CreatedAt,
			PublishedAt: dao.PublishedAt,
			RetryCount:  dao.RetryCount,
			ErrorReason: dao.ErrorReason,
		}
	}
	return msgs, nil
}

func (r *outboxRepository) MarkPublished(ctx context.Context, id int64) error {
	now := time.Now()
	db := getDB(ctx, r.db)
	if err := db.Model(&OutboxMessageDAO{}).Where("id = ?", id).Updates(map[string]interface{}{
		"status":       entity.OutboxStatusPublished,
		"published_at": now,
	}).Error; err != nil {
		return fmt.Errorf("mark outbox message %d published: %w", id, err)
	}
	return nil
}

func (r *outboxRepository) MarkFailed(ctx context.Context, id int64, errReason string) error {
	db := getDB(ctx, r.db)
	if err := db.Model(&OutboxMessageDAO{}).Where("id = ?", id).Updates(map[string]interface{}{
		"retry_count":  gorm.Expr("retry_count + 1"),
		"error_reason": errReason,
	}).Error; err != nil {
		return fmt.Errorf("mark outbox message %d failed: %w", id, err)
	}
	return nil
}
