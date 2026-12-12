package postgres

import (
	"context"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

func (s *Store) FindAdmission(ctx context.Context, id string, submission int64) (*domain.Admission, error) {
	if !domain.IsCanonicalUUID(id) || submission <= 0 {
		return nil, application.ErrInvalid
	}
	var result *domain.Admission
	err := s.Transact(ctx, id, func(base application.Tx) error {
		var err error
		result, err = readBody[domain.Admission](base.(*transaction), `SELECT body FROM contest_admissions WHERE contest_id=$1 AND submission_id=$2`, id, submission)
		return err
	})
	return result, err
}
func (s *Store) RejectEvent(ctx context.Context, topic string, partition int32, offset int64, digest, category string) error {
	if partition < 0 || offset < 0 || len(digest) != 64 || topic == "" {
		return application.ErrInvalid
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO contest_rejected_events(topic,partition,broker_offset,digest,category) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, topic, partition, offset, digest, category); err != nil {
		return application.ErrUnavailable
	}
	var existing string
	if err := s.db.QueryRowContext(ctx, `SELECT digest FROM contest_rejected_events WHERE topic=$1 AND partition=$2 AND broker_offset=$3`, topic, partition, offset).Scan(&existing); err != nil {
		return application.ErrUnavailable
	}
	if existing != digest {
		return application.ErrConflict
	}
	return nil
}
