package postgres

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"github.com/google/uuid"
	"time"

	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

var _ outbound.CreditTx = (*creditTx)(nil)
var _ outbound.LearningRepository = (*creditStore)(nil)

type enqueueCompletion func(context.Context, *sql.Tx, string, string, string, time.Time) error
type creditStore struct {
	outbound.LearningRepository
	enqueue enqueueCompletion
	notify  enqueueGrade
}
type creditTx struct {
	*transaction
	enqueue enqueueCompletion
	notify  enqueueGrade
}

// Only the post-cutover composition provides CreditTx. Schema 1 keeps NewLearningRepository.
func (s *creditStore) Transact(ctx context.Context, f func(outbound.LearningTx) error) error {
	return s.LearningRepository.Transact(ctx, func(base outbound.LearningTx) error {
		return f(&creditTx{base.(*transaction), s.enqueue, s.notify})
	})
}

func (t *creditTx) PutRoadmap(r domain.Roadmap) error {
	for _, n := range r.Nodes {
		for _, item := range n.Practice {
			if item.Kind == domain.Design {
				id, err := uuid.Parse(item.ID)
				if err != nil || id == uuid.Nil || id.String() != item.ID {
					return domain.ErrInvalid
				}
				challenge, err := t.Challenge(id)
				if err != nil {
					return err
				}
				if challenge.Status != "published" {
					return domain.ErrInvalid
				}
			}
		}
	}
	old, err := t.Roadmap(r.ID)
	if errors.Is(err, domain.ErrNotFound) {
		old.ID = r.ID
	} else if err != nil {
		return err
	}
	rows, err := t.tx.QueryContext(t.ctx, `SELECT node_id, retired FROM learning_node_identities WHERE roadmap_id=$1`, r.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	retired := map[domain.NodeKey]bool{}
	active := map[string]bool{}
	for rows.Next() {
		var id string
		var gone bool
		if err = rows.Scan(&id, &gone); err != nil {
			return err
		}
		if gone {
			retired[domain.NodeKey{RoadmapID: r.ID, NodeID: id}] = true
		} else {
			active[id] = true
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(active) != len(old.Nodes) {
		return domain.ErrConflict
	}
	for _, n := range old.Nodes {
		if !active[n.ID] {
			return domain.ErrConflict
		}
	}
	if err = domain.ValidateNodeRevision(old, r, retired); err != nil {
		return err
	}
	if err = t.transaction.PutRoadmap(r); err != nil {
		return err
	}
	for _, n := range r.Nodes {
		if active[n.ID] {
			delete(active, n.ID)
			continue
		}
		if _, err = t.tx.ExecContext(t.ctx, `INSERT INTO learning_node_identities(roadmap_id,node_id) VALUES($1,$2)`, r.ID, n.ID); err != nil {
			return err
		}
	}
	for id := range active {
		if _, err = t.tx.ExecContext(t.ctx, `UPDATE learning_node_identities SET retired=true WHERE roadmap_id=$1 AND node_id=$2`, r.ID, id); err != nil {
			return err
		}
	}
	return nil
}

func (t *creditTx) Seen(e dto.Evidence) (bool, error) {
	var digest []byte
	var matches bool
	err := t.tx.QueryRowContext(t.ctx, `SELECT payload_sha256,user_id=$3 AND kind=$4 AND item_id=$5 AND attempt_id=$6 AND qualified=$7 FROM learning_practice_event_receipts WHERE source=$1 AND event_id=$2`, e.Source, e.EventID, e.UserID, e.Item.Kind, e.Item.ID, e.AttemptID, e.Qualified).Scan(&digest, &matches)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !matches || !bytes.Equal(digest, e.Digest[:]) {
		return false, domain.ErrConflict
	}
	return true, nil
}
func (t *creditTx) Record(e dto.Evidence) error {
	_, err := t.tx.ExecContext(t.ctx, `INSERT INTO learning_practice_event_receipts(source,event_id,payload_sha256,user_id,kind,item_id,attempt_id,qualified) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, e.Source, e.EventID, e.Digest[:], e.UserID, e.Item.Kind, e.Item.ID, e.AttemptID, e.Qualified)
	return err
}
func (t *creditTx) Complete(user string, k domain.NodeKey) error {
	var node, event string
	var at time.Time
	err := t.tx.QueryRowContext(t.ctx, `SELECT internal_node_uuid FROM learning_node_identities WHERE roadmap_id=$1 AND node_id=$2 AND NOT retired`, k.RoadmapID, k.NodeID).Scan(&node)
	if err != nil {
		return err
	}
	err = t.tx.QueryRowContext(t.ctx, `INSERT INTO learning_node_completions(user_id,internal_node_uuid) VALUES($1,$2) ON CONFLICT(user_id,internal_node_uuid) DO NOTHING RETURNING event_id,completed_at`, user, node).Scan(&event, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return t.enqueue(t.ctx, t.tx, user, node, event, at.UTC())
}
