package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain/accountstate"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type RatingAccountSnapshotStore struct{ db *gorm.DB }

var _ outbound.RatingAccountSnapshotStore = (*RatingAccountSnapshotStore)(nil)

func NewRatingAccountSnapshotStore(db *gorm.DB) (*RatingAccountSnapshotStore, error) {
	if db == nil || db.Config == nil {
		return nil, accountstate.ErrUnavailable
	}
	return &RatingAccountSnapshotStore{db: db.Session(&gorm.Session{NewDB: true, Logger: logger.Discard})}, nil
}

func lookupRatingAccountSnapshot(ctx context.Context, db *gorm.DB, request accountstate.RatingAccountRequest) (accountstate.AccountEvidence, bool, error) {
	var row struct{ RequestJSON, EvidenceJSON []byte }
	result := db.WithContext(ctx).Raw(`SELECT request_json, evidence_json
FROM public.auth_rating_account_snapshots WHERE rating_input_id = ?`, request.RatingInputID).Scan(&row)
	if ctx.Err() != nil {
		return accountstate.AccountEvidence{}, false, ctx.Err()
	}
	if result.Error != nil {
		return accountstate.AccountEvidence{}, false, accountstate.ErrUnavailable
	}
	if result.RowsAffected == 0 {
		return accountstate.AccountEvidence{}, false, nil
	}
	var saved accountstate.RatingAccountRequest
	var evidence accountstate.AccountEvidence
	if result.RowsAffected != 1 || json.Unmarshal(row.RequestJSON, &saved) != nil {
		return accountstate.AccountEvidence{}, false, accountstate.ErrUnavailable
	}
	if !accountstate.SameRatingAccountRequest(saved, request) {
		return accountstate.AccountEvidence{}, false, accountstate.ErrBindingConflict
	}
	if json.Unmarshal(row.EvidenceJSON, &evidence) != nil || !evidence.ValidFor(request) {
		return accountstate.AccountEvidence{}, false, accountstate.ErrUnavailable
	}
	return evidence, true, nil
}

var errRatingAccountAlreadyBound = errors.New("account snapshot already bound")

func (s *RatingAccountSnapshotStore) ResolveRatingAccountSnapshot(ctx context.Context, request accountstate.RatingAccountRequest) (accountstate.AccountEvidence, error) {
	if err := ctx.Err(); err != nil {
		return accountstate.AccountEvidence{}, err
	}
	r, err := request.Canonical()
	if err != nil {
		return accountstate.AccountEvidence{}, err
	}
	if s == nil || s.db == nil {
		return accountstate.AccountEvidence{}, accountstate.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if prior, found, err := lookupRatingAccountSnapshot(ctx, s.db, r); err != nil || found {
		return prior, err
	}
	var evidence accountstate.AccountEvidence
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Bound a disconnected/idle private observer too; a canceled caller must
		// not leave lifecycle writers behind an idle transaction indefinitely.
		for _, setting := range []string{"statement_timeout", "idle_in_transaction_session_timeout"} {
			// Keep stricter owning-role defaults; never lengthen their limits.
			if tx.Exec(`SELECT set_config(?, CASE
WHEN current_setting(?)::interval > interval '0s' AND current_setting(?)::interval < interval '2s'
THEN current_setting(?) ELSE '2s' END, true)`, setting, setting, setting, setting).Error != nil {
				return accountstate.ErrUnavailable
			}
		}
		var clock struct {
			StartedAt, ObservedAt time.Time
			Acquired              bool
		}
		result := tx.Raw(`SELECT started_at, clock_timestamp() AS observed_at,
pg_try_advisory_xact_lock(4707198747791278932::bigint) AS acquired
FROM public.auth_account_state_coverage WHERE singleton`).Scan(&clock)
		if result.Error != nil || result.RowsAffected != 1 || clock.StartedAt.IsZero() || !clock.Acquired {
			return accountstate.ErrUnavailable
		}
		if r.Cutoff.After(clock.ObservedAt) {
			return accountstate.ErrInvalidBinding
		}
		var facts []accountstate.Fact
		if !r.Cutoff.Before(clock.StartedAt) && len(r.Participants) > 0 {
			// The writer barrier was acquired BEFORE this fresh READ COMMITTED
			// observation. Earlier writers have committed; later journal writes
			// wait. All requested facts come from this ONE whole-set SELECT.
			result = tx.Raw(`SELECT DISTINCT ON (user_id) user_id, revision, effective_at, present, active, suspended
FROM public.auth_account_state_facts WHERE user_id = ANY(?::uuid[]) AND effective_at <= ?
ORDER BY user_id, effective_at DESC, revision DESC`, "{"+strings.Join(r.Participants, ",")+"}", r.Cutoff).Scan(&facts)
			if result.Error != nil {
				return accountstate.ErrUnavailable
			}
		}
		var err error
		evidence, err = accountstate.ResolveAccountEvidence(uuid.NewString(), r, clock.StartedAt, facts)
		if err != nil || !evidence.ValidFor(r) {
			return accountstate.ErrUnavailable
		}
		requestJSON, err := json.Marshal(r)
		if err != nil {
			return accountstate.ErrInvalidBinding
		}
		evidenceJSON, err := json.Marshal(evidence)
		if err != nil {
			return accountstate.ErrUnavailable
		}
		result = tx.Exec(`INSERT INTO public.auth_rating_account_snapshots
(rating_input_id, evidence_id, request_json, evidence_json) VALUES (?, ?, ?::jsonb, ?::jsonb)
ON CONFLICT (rating_input_id) DO NOTHING`, r.RatingInputID, evidence.ID, string(requestJSON), string(evidenceJSON))
		if result.Error != nil {
			return accountstate.ErrUnavailable
		}
		if result.RowsAffected != 1 {
			return errRatingAccountAlreadyBound
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if ctx.Err() != nil {
		return accountstate.AccountEvidence{}, ctx.Err()
	}
	if err == nil {
		return evidence, nil
	}
	if errors.Is(err, accountstate.ErrInvalidBinding) {
		return accountstate.AccountEvidence{}, accountstate.ErrInvalidBinding
	}
	// Recover the winning immutable record after a concurrent insertion or an
	// ambiguous COMMIT. This lookup never creates a replacement observation.
	if prior, found, lookupErr := lookupRatingAccountSnapshot(ctx, s.db, r); lookupErr != nil || found {
		return prior, lookupErr
	}
	return accountstate.AccountEvidence{}, accountstate.ErrUnavailable
}
