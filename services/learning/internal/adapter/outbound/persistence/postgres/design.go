package postgres

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

var _ outbound.DesignTx = (*creditTx)(nil)

func (t *creditTx) Counts(user string) (int, int, error) {
	var solved, pending int
	err := t.tx.QueryRowContext(t.ctx, `SELECT
 (SELECT count(*) FROM learning_first_awards WHERE user_id=$1 AND kind='problem'),
 (SELECT count(*) FROM design_challenges WHERE author_id=$1 AND status='pending')`, user).Scan(&solved, &pending)
	return solved, pending, err
}

type scanner interface{ Scan(...any) error }

func scanBrief(row scanner) (domain.Challenge, error) {
	var c domain.Challenge
	var b []byte
	err := row.Scan(&c.ID, &c.Author, &c.Reviewer, &c.Status, &b, &c.Reason)
	if errors.Is(err, sql.ErrNoRows) {
		err = domain.ErrNotFound
	}
	if err == nil {
		err = json.Unmarshal(b, &c.Brief)
	}
	return c, err
}

const briefs = `SELECT id,coalesce(author_id::text,''),coalesce(reviewer_id::text,''),status,brief,reason FROM design_challenges `

func (t *creditTx) Challenge(id uuid.UUID) (domain.Challenge, error) {
	return scanBrief(t.tx.QueryRowContext(t.ctx, briefs+"WHERE id=$1", id))
}
func (t *creditTx) Challenges(user string, staff bool, after uuid.UUID) ([]domain.Challenge, error) {
	rows, err := t.tx.QueryContext(t.ctx, briefs+`WHERE id>$1 AND (status='published' OR author_id=$2 OR ($3 AND status='pending')) ORDER BY id LIMIT 21`, after, user, staff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Challenge{}
	for rows.Next() {
		c, e := scanBrief(rows)
		if e != nil {
			return nil, e
		}
		result = append(result, c)
	}
	return result, rows.Err()
}
func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return domain.ErrConflict
	}
	return nil
}
func (t *creditTx) SaveChallenge(c domain.Challenge) error {
	raw, err := json.Marshal(c.Brief)
	if err != nil {
		return err
	}
	if c.Reviewer == "" {
		return affected(t.tx.ExecContext(t.ctx, `INSERT INTO design_challenges(id,author_id,brief,status) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, c.ID, c.Author, raw, c.Status))
	}
	return affected(t.tx.ExecContext(t.ctx, `UPDATE design_challenges SET brief=$2,status=$3,reviewer_id=$4,reason=$5 WHERE id=$1 AND status='pending' AND author_id<>$4`, c.ID, raw, c.Status, c.Reviewer, c.Reason))
}

const answers = `SELECT id,challenge_id,author_id::text,coalesce(reviewer_id::text,''),drawing,grade FROM design_answers `

func scanAnswer(row scanner) (domain.Answer, error) {
	var a domain.Answer
	var b, g []byte
	err := row.Scan(&a.ID, &a.ChallengeID, &a.Author, &a.Reviewer, &b, &g)
	if errors.Is(err, sql.ErrNoRows) {
		err = domain.ErrNotFound
	}
	if err == nil {
		err = json.Unmarshal(b, &a.Drawing)
	}
	if err == nil && len(g) > 0 {
		err = json.Unmarshal(g, &a.Grade)
	}
	return a, err
}
func (t *creditTx) Answers(user string, staff bool, after uuid.UUID) ([]domain.Answer, error) {
	rows, err := t.tx.QueryContext(t.ctx, answers+`WHERE id>$1 AND (author_id=$2 OR ($3 AND grade IS NULL)) ORDER BY id LIMIT 11`, after, user, staff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Answer{}
	for rows.Next() {
		a, e := scanAnswer(rows)
		if e != nil {
			return nil, e
		}
		result = append(result, a)
	}
	return result, rows.Err()
}
func (t *creditTx) Answer(id uuid.UUID) (domain.Answer, error) {
	return scanAnswer(t.tx.QueryRowContext(t.ctx, answers+"WHERE id=$1", id))
}
func (t *creditTx) Submit(a domain.Answer) error {
	raw, err := json.Marshal(a.Drawing)
	if err != nil {
		return err
	}
	return affected(t.tx.ExecContext(t.ctx, `INSERT INTO design_answers(id,challenge_id,author_id,drawing) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, a.ID, a.ChallengeID, a.Author, raw))
}
func (t *creditTx) Award(a domain.Answer, points int, at time.Time) error {
	raw, err := json.Marshal(a.Grade)
	if err != nil {
		return err
	}
	if err = affected(t.tx.ExecContext(t.ctx, `UPDATE design_answers SET reviewer_id=$2,grade=$3,score=$4,graded_at=$5 WHERE id=$1 AND grade IS NULL AND author_id<>$2`, a.ID, a.Reviewer, raw, points, at)); err != nil {
		return err
	}
	digest := sha256.Sum256(raw)
	if err = affected(t.tx.ExecContext(t.ctx, `INSERT INTO learning_activity_receipts(owner,event_id,payload_sha256,user_id,kind,item_id,occurred_at,difficulty,points)
 VALUES ('learning',$1,$2,$3,'design',$4,$5,'',$6)`, a.ID, digest[:], a.Author, a.ChallengeID.String(), at, points)); err != nil {
		return err
	}
	if err = affected(t.tx.ExecContext(t.ctx, `INSERT INTO learning_first_awards(user_id,kind,item_id,owner,event_id) VALUES ($1,'design',$2,'learning',$3)`, a.Author, a.ChallengeID.String(), a.ID)); err != nil {
		return err
	}
	return t.notify(t.ctx, t.tx, a.Author, at.UTC().Truncate(time.Microsecond))
}
