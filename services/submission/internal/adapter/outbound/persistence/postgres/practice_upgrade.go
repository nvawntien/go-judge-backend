package postgres

import (
	"context"
	"database/sql"

	"go-judge-system/pkg/outbox"
	shared "go-judge-system/pkg/outbox/postgres"
)

const (
	ContestJudgedVersion  = "submission-contest-judged.v1"
	PracticeJudgedVersion = "submission-judged.v2"
)

// AdvancePracticeMappings runs only inside the Submission owner's offline
// migration transaction. Roll back on every error. No service startup calls it.
func AdvancePracticeMappings(ctx context.Context, db *sql.DB, tx *sql.Tx) error {
	if tx == nil {
		return outbox.ErrInvalid
	}
	prior, err := outbox.NewRegistry(ContestJudgedVersion, []outbox.Mapping{ContestJudgedMapping()})
	if err != nil {
		return err
	}
	next, err := outbox.NewRegistry(PracticeJudgedVersion, []outbox.Mapping{PracticeJudgedMapping()})
	if err != nil {
		return err
	}
	store, err := shared.New(db, next)
	if err != nil {
		return err
	}
	// Fail immediately on concurrent writers, including a relay or a retry.
	if _, err = tx.ExecContext(ctx, `LOCK TABLE submissions,submission_attempts,outbox_messages,
 outbox_registry_versions,outbox_streams,outbox_facts,outbox_publications,submission_practice_facts
 IN SHARE ROW EXCLUSIVE MODE NOWAIT`); err != nil {
		return err
	}
	var ready bool
	err = tx.QueryRowContext(ctx, `SELECT
 (SELECT version_id=3 AND is_applied FROM goose_db_version ORDER BY id DESC LIMIT 1)
 AND NOT EXISTS (SELECT FROM submissions WHERE status IN ('PENDING','JUDGING'))
 AND NOT EXISTS (SELECT FROM submission_attempts WHERE status IN ('PENDING','JUDGING'))
 AND NOT EXISTS (SELECT FROM outbox_messages WHERE status<>'PUBLISHED')
 AND NOT EXISTS (SELECT FROM outbox_publications WHERE state<>'PUBLISHED')
 AND NOT EXISTS (SELECT FROM outbox_registry_versions WHERE (version,fingerprint) NOT IN (($1,$2),($3,$4)))
 AND NOT EXISTS (SELECT FROM outbox_streams s WHERE producer<>'submission' OR kind<>'submission'
 OR aggregate_key !~ '^[1-9][0-9]*$'
 OR NOT EXISTS (SELECT FROM outbox_registry_versions r WHERE r.version=s.mapping_version AND r.fingerprint=s.mapping_fingerprint))`,
		prior.Version(), prior.Fingerprint(), next.Version(), next.Fingerprint()).Scan(&ready)
	if err != nil {
		return err
	}
	if !ready {
		return outbox.ErrMapping
	}
	// Bound client memory even on a large retained catalog.
	for {
		rows, err := tx.QueryContext(ctx, `SELECT aggregate_key FROM outbox_streams WHERE mapping_version=$1 ORDER BY aggregate_key LIMIT 256`, prior.Version())
		if err != nil {
			return err
		}
		var keys []string
		for rows.Next() {
			var key string
			if err := rows.Scan(&key); err != nil {
				rows.Close()
				return err
			}
			keys = append(keys, key)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(keys) == 0 {
			return verifyMappings(ctx, tx)
		}
		for _, key := range keys {
			if err := store.AdvanceMappingTx(ctx, tx, "submission", "submission", key, prior.Version()); err != nil {
				return err
			}
		}
	}
}

// VerifyPracticeMappings is read-only. A service restart may encounter normal
// pending v2 delivery, but cannot adopt a partially transitioned registry.
func VerifyPracticeMappings(ctx context.Context, db *sql.DB) error {
	return verifyMappings(ctx, db)
}

func verifyMappings(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) error {
	next, err := outbox.NewRegistry(PracticeJudgedVersion, []outbox.Mapping{PracticeJudgedMapping()})
	if err != nil {
		return err
	}
	prior, err := outbox.NewRegistry(ContestJudgedVersion, []outbox.Mapping{ContestJudgedMapping()})
	if err != nil {
		return err
	}
	var ready bool
	err = db.QueryRowContext(ctx, `SELECT
 NOT EXISTS (SELECT FROM outbox_registry_versions WHERE (version,fingerprint) NOT IN (($1,$2),($3,$4)))
 AND NOT EXISTS (SELECT FROM outbox_streams s WHERE producer<>'submission' OR kind<>'submission'
 OR aggregate_key !~ '^[1-9][0-9]*$' OR mapping_version<>$3 OR mapping_fingerprint<>$4
 OR NOT EXISTS (SELECT FROM outbox_registry_versions r WHERE r.version=s.mapping_version AND r.fingerprint=s.mapping_fingerprint))
 AND NOT EXISTS (SELECT FROM outbox_publications p JOIN outbox_facts f ON f.id=p.fact_id
 WHERE p.state<>'PUBLISHED' AND (f.mapping_version<>$3 OR f.mapping_fingerprint<>$4))`,
		prior.Version(), prior.Fingerprint(), next.Version(), next.Fingerprint()).Scan(&ready)
	if err != nil {
		return err
	}
	if !ready {
		return outbox.ErrMapping
	}
	return nil
}
