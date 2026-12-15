package postgres

import (
	"go-judge-system/services/contest/internal/application"
	"time"
)

var _ application.FocusTx = (*transaction)(nil)

func (t *transaction) SwitchCount(user, event string) (int, bool, error) {
	var n, max int
	var seen bool
	err := t.tx.QueryRowContext(t.ctx, `SELECT count(*),coalesce(max(ordinal),0),coalesce(bool_or(event_id=$3),false)
 FROM contest_tab_switches WHERE contest_id=$1 AND user_id=$2`, t.contestID, user, event).Scan(&n, &max, &seen)
	if err != nil || n != max {
		return 0, false, application.ErrUnavailable
	}
	return n, seen, nil
}
func (t *transaction) InsertSwitch(user, event string, n int, at time.Time) error {
	_, err := t.tx.ExecContext(t.ctx, `INSERT INTO contest_tab_switches(contest_id,user_id,event_id,ordinal,recorded_at) VALUES($1,$2,$3,$4,$5)`, t.contestID, user, event, n, at)
	return err
}
func (t *transaction) Flagged(start, end time.Time) ([]string, error) {
	rows, err := t.tx.QueryContext(t.ctx, `SELECT user_id,count(*),max(ordinal),bool_and(recorded_at >= $2 AND recorded_at < $3)
 FROM contest_tab_switches WHERE contest_id=$1 GROUP BY user_id ORDER BY user_id`, t.contestID, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		var n, max int
		var valid bool
		if err = rows.Scan(&id, &n, &max, &valid); err != nil || !valid || n != max {
			return nil, application.ErrUnavailable
		}
		if n == application.SwitchThreshold {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}
