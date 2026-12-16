// Package postgres implements the Learning transaction port without schema DDL.
package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

// One transaction-scoped lock per Learning database covers missing row creates,
// definitions, personal progress AND user-wide facts. Every Store instance must
// use this same protocol. This initial adapter deliberately serializes reads and
// writes; replacing it requires preserving the complete port consistency contract.
const transactionLock int64 = 0x4c4541524e

type learningRepository struct{ db *sql.DB }

var _ outbound.LearningRepository = (*learningRepository)(nil)
var _ outbound.LearningTx = (*transaction)(nil)

// NewLearningRepository uses a caller-owned database/sql pool (driver "pgx"). The caller must bind
// it to Learning's own migrated database. Construction performs no connection or DDL.
func NewLearningRepository(db *sql.DB) outbound.LearningRepository {
	return &learningRepository{db: db}
}

func (s *learningRepository) Transact(ctx context.Context, fn func(outbound.LearningTx) error) error {
	// READ COMMITTED is intentional: queries after the lock must see the preceding
	// holder's commit, including when BeginTx ran while that holder was active.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("begin learning transaction: %w", err)
	}
	defer tx.Rollback() // also releases the advisory lock on callback error or panic
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, transactionLock); err != nil {
		return fmt.Errorf("lock learning transaction: %w", err)
	}
	if err = fn(&transaction{tx: tx, ctx: ctx}); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit learning transaction: %w", err)
	}
	return nil
}

type transaction struct {
	tx  *sql.Tx
	ctx context.Context
}

func (t *transaction) Roadmap(id string) (domain.Roadmap, error) {
	var r domain.Roadmap
	var nodes []byte
	err := t.tx.QueryRowContext(t.ctx, `SELECT id,title,owner_id,track,published,nodes FROM public.learning_roadmaps WHERE id=$1`, id).Scan(&r.ID, &r.Title, &r.OwnerID, &r.Track, &r.Published, &nodes)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Roadmap{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Roadmap{}, fmt.Errorf("read learning roadmap: %w", err)
	}
	if err = json.Unmarshal(nodes, &r.Nodes); err != nil {
		return domain.Roadmap{}, fmt.Errorf("decode learning nodes: %w", err)
	}
	return r, nil
}
func (t *transaction) PutRoadmap(r domain.Roadmap) error {
	if err := r.Validate(); err != nil {
		return err
	}
	nodes, err := json.Marshal(r.Nodes)
	if err != nil {
		return fmt.Errorf("encode learning nodes: %w", err)
	}
	_, err = t.tx.ExecContext(t.ctx, `INSERT INTO public.learning_roadmaps(id,title,owner_id,track,published,nodes) VALUES($1,$2,$3,$4,$5,$6::jsonb)
 ON CONFLICT(id) DO UPDATE SET title=EXCLUDED.title,owner_id=EXCLUDED.owner_id,track=EXCLUDED.track,published=EXCLUDED.published,nodes=EXCLUDED.nodes`, r.ID, r.Title, r.OwnerID, r.Track, r.Published, nodes)
	if err != nil {
		return fmt.Errorf("write learning roadmap: %w", err)
	}
	return nil
}
func (t *transaction) Progress(userID, roadmapID string) (domain.Progress, error) {
	var p domain.Progress
	var reading []byte
	err := t.tx.QueryRowContext(t.ctx, `SELECT followed,reading_done FROM public.learning_progress WHERE user_id=$1 AND roadmap_id=$2`, userID, roadmapID).Scan(&p.Followed, &reading)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Progress{ReadingDone: map[string]bool{}}, nil
	}
	if err != nil {
		return domain.Progress{}, fmt.Errorf("read learning progress: %w", err)
	}
	if err = json.Unmarshal(reading, &p.ReadingDone); err != nil {
		return domain.Progress{}, fmt.Errorf("decode learning reading marks: %w", err)
	}
	return p, nil
}
func (t *transaction) PutProgress(userID, roadmapID string, p domain.Progress) error {
	// An empty reading set is an object, never JSON null.
	reading, err := json.Marshal(p.Clone().ReadingDone)
	if err != nil {
		return fmt.Errorf("encode learning reading marks: %w", err)
	}
	_, err = t.tx.ExecContext(t.ctx, `INSERT INTO public.learning_progress(user_id,roadmap_id,followed,reading_done) VALUES($1,$2,$3,$4::jsonb)
 ON CONFLICT(user_id,roadmap_id) DO UPDATE SET followed=EXCLUDED.followed,reading_done=EXCLUDED.reading_done`, userID, roadmapID, p.Followed, reading)
	if err != nil {
		return fmt.Errorf("write learning progress: %w", err)
	}
	return nil
}
func (t *transaction) Followed(userID string) ([]string, error) {
	rows, err := t.tx.QueryContext(t.ctx, `SELECT roadmap_id FROM public.learning_progress WHERE user_id=$1 AND followed ORDER BY roadmap_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("read learning follows: %w", err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan learning follows: %w", err)
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read learning follows: %w", err)
	}
	return ids, nil
}
func (t *transaction) Solved(userID string) (map[domain.Item]bool, error) {
	rows, err := t.tx.QueryContext(t.ctx, `SELECT kind,item_id FROM public.learning_solved_items WHERE user_id=$1 ORDER BY kind,item_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("read learning solved facts: %w", err)
	}
	defer rows.Close()
	solved := map[domain.Item]bool{}
	for rows.Next() {
		var item domain.Item
		if err = rows.Scan(&item.Kind, &item.ID); err != nil {
			return nil, fmt.Errorf("scan learning solved facts: %w", err)
		}
		solved[item] = true
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read learning solved facts: %w", err)
	}
	return solved, nil
}
func (t *transaction) MarkSolved(userID string, item domain.Item) error {
	_, err := t.tx.ExecContext(t.ctx, `INSERT INTO public.learning_solved_items(user_id,kind,item_id) VALUES($1,$2,$3) ON CONFLICT(user_id,kind,item_id) DO NOTHING`, userID, item.Kind, item.ID)
	if err != nil {
		return fmt.Errorf("write learning solved fact: %w", err)
	}
	return nil
}

// PublishedRoadmaps returns a bounded, ordered page in the same transaction as
// personal progress. The application strips private sections from catalog output.
func (t *transaction) PublishedRoadmaps(after string, track contenttrack.Track, limit int) ([]domain.Roadmap, error) {
	if limit < 1 || limit > 51 || (track != "" && !domain.LearningTrack(track)) {
		return nil, domain.ErrInvalid
	}
	rows, err := t.tx.QueryContext(t.ctx, `SELECT id,title,owner_id,track,published,nodes FROM public.learning_roadmaps WHERE published AND id COLLATE "C">$1 AND ($2='' OR track=$2) ORDER BY id COLLATE "C" LIMIT $3`, after, track, limit)
	if err != nil {
		return nil, fmt.Errorf("read learning catalog: %w", err)
	}
	defer rows.Close()
	result := []domain.Roadmap{}
	for rows.Next() {
		var r domain.Roadmap
		var nodes []byte
		if err = rows.Scan(&r.ID, &r.Title, &r.OwnerID, &r.Track, &r.Published, &nodes); err != nil {
			return nil, fmt.Errorf("scan learning catalog: %w", err)
		}
		if err = json.Unmarshal(nodes, &r.Nodes); err != nil {
			return nil, fmt.Errorf("decode learning catalog: %w", err)
		}
		result = append(result, r)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
