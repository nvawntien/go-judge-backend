// Package postgres implements owning-transaction outbox persistence. It never
// installs schemas; testdata/schema.sql is a separately authorized fixture.
package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/outbox"
)

type Store struct {
	db       *sql.DB
	registry *outbox.Registry
}

func New(db *sql.DB, r *outbox.Registry) (*Store, error) {
	if db == nil || r == nil {
		return nil, outbox.ErrInvalid
	}
	return &Store{db, r}, nil
}
func storage(ctx context.Context, e error) error {
	if e == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return outbox.ErrStorage
}
func (s *Store) Enqueue(ctx context.Context, tx *sql.Tx, p outbox.Prepared) error {
	if tx == nil {
		return outbox.ErrInvalid
	}
	rs := p.Records()
	if len(rs) == 0 {
		return outbox.ErrInvalid
	}
	if rs[0].MappingVersion != s.registry.Version() {
		return outbox.ErrMapping
	}
	f := rs[0].Fact
	// Revalidate the sealed snapshot against this store's immutable registry.
	inputs := make([]outbox.Input, len(rs))
	for i, v := range rs {
		inputs[i] = v.Input
	}
	if _, e := s.registry.Prepare(f, inputs); e != nil {
		return e
	}
	if _, e := tx.ExecContext(ctx, `SELECT set_config('lock_timeout','2s',true),set_config('statement_timeout','3s',true)`); e != nil {
		return storage(ctx, e)
	}
	if _, e := tx.ExecContext(ctx, `INSERT INTO outbox_registry_versions(version,fingerprint) VALUES($1,$2) ON CONFLICT DO NOTHING`, s.registry.Version(), s.registry.Fingerprint()); e != nil {
		return storage(ctx, e)
	}
	var registered string
	if e := tx.QueryRowContext(ctx, `SELECT fingerprint FROM outbox_registry_versions WHERE version=$1 FOR SHARE`, s.registry.Version()).Scan(&registered); e != nil {
		return storage(ctx, e)
	}
	if registered != s.registry.Fingerprint() {
		return outbox.ErrMapping
	}
	_, e := tx.ExecContext(ctx, `INSERT INTO outbox_streams(producer,kind,aggregate_key,mapping_version,mapping_fingerprint) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, f.Producer, f.Kind, f.AggregateKey, s.registry.Version(), s.registry.Fingerprint())
	if e != nil {
		return storage(ctx, e)
	}
	var version, fingerprint string
	var seq int64
	e = tx.QueryRowContext(ctx, `SELECT mapping_version,mapping_fingerprint,next_sequence FROM outbox_streams WHERE producer=$1 AND kind=$2 AND aggregate_key=$3 FOR UPDATE`, f.Producer, f.Kind, f.AggregateKey).Scan(&version, &fingerprint, &seq)
	if e != nil {
		return storage(ctx, e)
	}
	if version != s.registry.Version() || fingerprint != s.registry.Fingerprint() {
		return outbox.ErrMapping
	}
	seq++
	_, e = tx.ExecContext(ctx, `UPDATE outbox_streams SET next_sequence=$4 WHERE producer=$1 AND kind=$2 AND aggregate_key=$3`, f.Producer, f.Kind, f.AggregateKey, seq)
	if e != nil {
		return storage(ctx, e)
	}
	var event any
	if f.EventID != "" {
		event = f.EventID
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO outbox_facts(id,event_id,producer,kind,aggregate_key,source,fact_time,sequence,mapping_version,mapping_fingerprint) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, f.ID, event, f.Producer, f.Kind, f.AggregateKey, f.Source, f.Time.UTC().Format(time.RFC3339Nano), seq, version, s.registry.Fingerprint())
	if e != nil {
		return storage(ctx, e)
	}
	for _, v := range rs {
		_, e = tx.ExecContext(ctx, `INSERT INTO outbox_publications(id,fact_id,full_type,destination,message_key,lane,payload) VALUES($1,$2,$3,$4,$5,$6,$7)`, v.Input.ID, f.ID, v.Input.Type, v.Input.Destination, v.Input.Key, v.Input.Lane, v.Input.Payload)
		if e != nil {
			return storage(ctx, e)
		}
	}
	return nil
}
func (s *Store) transaction(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return storage(ctx, e)
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `SELECT set_config('lock_timeout','2s',true),set_config('statement_timeout','3s',true)`); e != nil {
		return storage(ctx, e)
	}
	if e = fn(tx); e != nil {
		return e
	}
	return storage(ctx, tx.Commit())
}
func (s *Store) ClaimHeads(ctx context.Context, n int, owner string, lease time.Duration) ([]outbox.Claim, error) {
	if n < 1 || n > 100 || owner == "" || lease <= 0 {
		return nil, outbox.ErrInvalid
	}
	var result []outbox.Claim
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		rows, e := tx.QueryContext(ctx, `SELECT p.id FROM outbox_publications p JOIN outbox_facts f ON f.id=p.fact_id
 WHERE f.mapping_version=$2 AND f.mapping_fingerprint=$3 AND ((p.state IN ('PENDING','RETRY_WAIT') AND p.next_attempt_at<=clock_timestamp()) OR (p.state='CLAIMED' AND p.expires_at<=clock_timestamp()))
 AND NOT EXISTS (SELECT 1 FROM outbox_publications q JOIN outbox_facts g ON g.id=q.fact_id
 WHERE g.producer=f.producer AND g.kind=f.kind AND g.aggregate_key=f.aggregate_key
 AND q.destination=p.destination AND q.lane=p.lane AND g.sequence<f.sequence AND q.state<>'PUBLISHED')
 ORDER BY p.next_attempt_at,p.id LIMIT $1 FOR UPDATE OF p SKIP LOCKED`, n, s.registry.Version(), s.registry.Fingerprint())
		if e != nil {
			return storage(ctx, e)
		}
		var ids []string
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return storage(ctx, e)
			}
			ids = append(ids, id)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return storage(ctx, e)
		}
		for _, id := range ids {
			c := outbox.Claim{ID: id, Token: uuid.NewString()}
			// SET expressions inspect the old generation; outcome and replacement ownership commit together.
			e = tx.QueryRowContext(ctx, `UPDATE outbox_publications SET
 uncertain_count=uncertain_count+CASE
  WHEN state='CLAIMED' AND dispatch_generation=generation AND outcome_generation<>generation THEN 1 ELSE 0 END,
 outcome_generation=CASE
  WHEN state='CLAIMED' AND dispatch_generation=generation AND outcome_generation<>generation THEN generation ELSE outcome_generation END,
 reason=CASE
  WHEN state='CLAIMED' AND dispatch_generation=generation AND outcome_generation<>generation THEN 'expired_dispatch' ELSE reason END,
 state='CLAIMED',owner=$2,token=$3,generation=generation+1,
 expires_at=clock_timestamp()+$4*interval '1 microsecond'
 WHERE id=$1 AND ((state IN ('PENDING','RETRY_WAIT') AND next_attempt_at<=clock_timestamp())
  OR (state='CLAIMED' AND expires_at<=clock_timestamp()))
 RETURNING generation,retry_steps`, id, owner, c.Token, lease.Microseconds()).Scan(&c.Generation, &c.RetrySteps)
			if errors.Is(e, sql.ErrNoRows) {
				continue
			}
			if e != nil {
				return storage(ctx, e)
			}
			result = append(result, c)
		}
		return nil
	})
	return result, e
}
func (s *Store) locked(ctx context.Context, tx *sql.Tx, c outbox.Claim, margin time.Duration) error {
	var token, state string
	var gen int64
	var expiry sql.NullTime
	e := tx.QueryRowContext(ctx, `SELECT token,generation,state,expires_at FROM outbox_publications WHERE id=$1 FOR UPDATE`, c.ID).Scan(&token, &gen, &state, &expiry)
	if errors.Is(e, sql.ErrNoRows) {
		return outbox.ErrOwnership
	}
	if e != nil {
		return storage(ctx, e)
	}
	var now time.Time
	if e = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return storage(ctx, e)
	}
	if token != c.Token || gen != c.Generation || state != "CLAIMED" || !expiry.Valid || !expiry.Time.After(now.Add(margin)) {
		return outbox.ErrOwnership
	}
	return nil
}
func (s *Store) record(ctx context.Context, tx *sql.Tx, id string) (outbox.Publication, error) {
	var v outbox.Record
	var event sql.NullString
	var timestamp string
	e := tx.QueryRowContext(ctx, `SELECT f.id,f.event_id,f.producer,f.kind,f.aggregate_key,f.source,f.fact_time,f.sequence,f.mapping_version,f.mapping_fingerprint,p.id,p.full_type,p.destination,p.message_key,p.lane,p.payload FROM outbox_facts f JOIN outbox_publications p ON p.fact_id=f.id WHERE p.id=$1`, id).Scan(&v.Fact.ID, &event, &v.Fact.Producer, &v.Fact.Kind, &v.Fact.AggregateKey, &v.Fact.Source, &timestamp, &v.Sequence, &v.MappingVersion, &v.MappingFingerprint, &v.Input.ID, &v.Input.Type, &v.Input.Destination, &v.Input.Key, &v.Input.Lane, &v.Input.Payload)
	if e != nil {
		return outbox.Publication{}, storage(ctx, e)
	}
	v.Fact.Time, e = time.Parse(time.RFC3339Nano, timestamp)
	if e != nil {
		return outbox.Publication{}, outbox.ErrInvalid
	}
	v.Fact.EventID = event.String
	p, e := s.registry.FromRecord(v)
	if errors.Is(e, outbox.ErrMapping) && v.MappingVersion == s.registry.Version() && v.MappingFingerprint == s.registry.Fingerprint() {
		e = outbox.ErrInvalid
	}
	return p, e
}
func (s *Store) Preflight(ctx context.Context, c outbox.Claim, margin time.Duration) (outbox.Publication, error) {
	var p outbox.Publication
	if margin <= 0 {
		return p, outbox.ErrInvalid
	}
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		if e := s.locked(ctx, tx, c, margin); e != nil {
			return e
		}
		var e error
		p, e = s.record(ctx, tx, c.ID)
		if e != nil {
			return e
		}
		var count int
		e = tx.QueryRowContext(ctx, `UPDATE outbox_publications SET dispatch_generation=generation,dispatch_count=dispatch_count+1 WHERE id=$1 AND dispatch_generation<>generation AND outcome_generation<>generation AND expires_at>clock_timestamp()+$2*interval '1 microsecond' RETURNING dispatch_count`, c.ID, margin.Microseconds()).Scan(&count)
		if errors.Is(e, sql.ErrNoRows) {
			return outbox.ErrOwnership
		}
		return storage(ctx, e)
	})
	return p, e
}
func (s *Store) update(ctx context.Context, c outbox.Claim, query string, args ...any) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		if e := s.locked(ctx, tx, c, 0); e != nil {
			return e
		}
		params := append([]any{c.ID}, args...)
		res, e := tx.ExecContext(ctx, query+` AND expires_at>clock_timestamp()`, params...)
		if e != nil {
			return storage(ctx, e)
		}
		n, e := res.RowsAffected()
		if e != nil {
			return storage(ctx, e)
		}
		if n != 1 {
			return outbox.ErrOwnership
		}
		return nil
	})
}
func (s *Store) Renew(ctx context.Context, c outbox.Claim, lease time.Duration) error {
	if lease <= 0 {
		return outbox.ErrInvalid
	}
	return s.update(ctx, c, `UPDATE outbox_publications SET expires_at=clock_timestamp()+$2*interval '1 microsecond' WHERE id=$1`, lease.Microseconds())
}
func (s *Store) Complete(ctx context.Context, c outbox.Claim, a outbox.Ack) error {
	if a.Partition < 0 || a.Offset < 0 {
		return outbox.ErrInvalid
	}
	return s.update(ctx, c, `UPDATE outbox_publications SET state='PUBLISHED',outcome_generation=generation,reason='acknowledged',published_at=clock_timestamp(),partition=$2,broker_offset=$3 WHERE id=$1 AND dispatch_generation=generation AND outcome_generation<>generation`, a.Partition, a.Offset)
}
func (s *Store) Retry(ctx context.Context, c outbox.Claim, d time.Duration, o outbox.Outcome) error {
	if d < 0 || (o != outbox.Retryable && o != outbox.Uncertain && o != outbox.Deferred) {
		return outbox.ErrInvalid
	}
	failed, uncertain := 0, 0
	if o == outbox.Retryable {
		failed = 1
	}
	if o == outbox.Uncertain {
		uncertain = 1
	}
	guard := `dispatch_generation=generation AND outcome_generation<>generation`
	if o == outbox.Deferred {
		guard = `dispatch_generation<>generation AND outcome_generation<>generation`
	}
	return s.update(ctx, c, `UPDATE outbox_publications SET state='RETRY_WAIT',outcome_generation=generation,retry_steps=retry_steps+1,next_attempt_at=clock_timestamp()+$2*interval '1 microsecond',failed_send_count=failed_send_count+$3,uncertain_count=uncertain_count+$4,reason=$5 WHERE id=$1 AND `+guard, d.Microseconds(), failed, uncertain, string(o))
}
func (s *Store) Release(ctx context.Context, c outbox.Claim) error {
	return s.update(ctx, c, `UPDATE outbox_publications SET state='PENDING' WHERE id=$1 AND dispatch_generation<>generation AND outcome_generation<>generation`)
}
func (s *Store) Quarantine(ctx context.Context, c outbox.Claim) error {
	return s.update(ctx, c, `UPDATE outbox_publications SET state='FAILED',disposition='quarantined',reason='invalid_persisted_data' WHERE id=$1 AND dispatch_generation<>generation AND outcome_generation<>generation`)
}

// Requeue is a store primitive, not a production management endpoint or CLI.
func (s *Store) Requeue(ctx context.Context, id string, generation int64, action string) error {
	if _, e := uuid.Parse(action); e != nil {
		return outbox.ErrInvalid
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		// Serialize reuse of the action identity as well as concurrent recovery of a publication.
		if _, e := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, action); e != nil {
			return storage(ctx, e)
		}
		var prior string
		var priorGen int64
		e := tx.QueryRowContext(ctx, `SELECT publication_id,expected_generation FROM outbox_recovery_actions WHERE action_id=$1`, action).Scan(&prior, &priorGen)
		if e == nil {
			if prior == id && priorGen == generation {
				return nil
			}
			return outbox.ErrInvalid
		}
		if !errors.Is(e, sql.ErrNoRows) {
			return storage(ctx, e)
		}
		var state, disposition string
		var gen int64
		e = tx.QueryRowContext(ctx, `SELECT state,disposition,generation FROM outbox_publications WHERE id=$1 FOR UPDATE`, id).Scan(&state, &disposition, &gen)
		if errors.Is(e, sql.ErrNoRows) {
			return outbox.ErrOwnership
		}
		if e != nil {
			return storage(ctx, e)
		}
		if state != "FAILED" || disposition != "recoverable" || gen != generation {
			return outbox.ErrOwnership
		}
		if _, e = s.record(ctx, tx, id); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, `UPDATE outbox_publications SET state='PENDING',generation=generation+1,next_attempt_at=clock_timestamp() WHERE id=$1`, id); e != nil {
			return storage(ctx, e)
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO outbox_recovery_actions(action_id,publication_id,expected_generation) VALUES($1,$2,$3)`, action, id, generation)
		return storage(ctx, e)
	})
}

// Mapping transition is owner-reviewed and drain-only; there is no automatic lane rebucketing.
func (s *Store) AdvanceMapping(ctx context.Context, producer, kind, key, oldVersion string) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		return s.AdvanceMappingTx(ctx, tx, producer, kind, key, oldVersion)
	})
}

// AdvanceMappingTx keeps an owner's drain checks and mapping transition under
// the same locks. The caller must roll back the transaction on any error.
func (s *Store) AdvanceMappingTx(ctx context.Context, tx *sql.Tx, producer, kind, key, oldVersion string) error {
	if tx == nil {
		return outbox.ErrInvalid
	}
	if oldVersion == s.registry.Version() {
		return outbox.ErrMapping
	}
	if _, e := tx.ExecContext(ctx, `INSERT INTO outbox_registry_versions(version,fingerprint) VALUES($1,$2) ON CONFLICT DO NOTHING`, s.registry.Version(), s.registry.Fingerprint()); e != nil {
		return storage(ctx, e)
	}
	var fp string
	if e := tx.QueryRowContext(ctx, `SELECT fingerprint FROM outbox_registry_versions WHERE version=$1 FOR SHARE`, s.registry.Version()).Scan(&fp); e != nil {
		return storage(ctx, e)
	}
	if fp != s.registry.Fingerprint() {
		return outbox.ErrMapping
	}
	var version string
	e := tx.QueryRowContext(ctx, `SELECT mapping_version FROM outbox_streams WHERE producer=$1 AND kind=$2 AND aggregate_key=$3 FOR UPDATE`, producer, kind, key).Scan(&version)
	if e != nil {
		return storage(ctx, e)
	}
	if version != oldVersion {
		return outbox.ErrMapping
	}
	var count int
	e = tx.QueryRowContext(ctx, `SELECT count(*) FROM outbox_publications p JOIN outbox_facts f ON p.fact_id=f.id WHERE f.producer=$1 AND f.kind=$2 AND f.aggregate_key=$3 AND p.state<>'PUBLISHED'`, producer, kind, key).Scan(&count)
	if e != nil {
		return storage(ctx, e)
	}
	if count != 0 {
		return outbox.ErrMapping
	}
	_, e = tx.ExecContext(ctx, `UPDATE outbox_streams SET mapping_version=$4,mapping_fingerprint=$5 WHERE producer=$1 AND kind=$2 AND aggregate_key=$3`, producer, kind, key, s.registry.Version(), s.registry.Fingerprint())
	return storage(ctx, e)
}

var _ outbox.Store = (*Store)(nil)
