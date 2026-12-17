package postgres

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/domain/accountstate"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newAccountSnapshotMock(t *testing.T) (*RatingAccountSnapshotStore, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(pg.New(pg.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Discard, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewRatingAccountSnapshotStore(db)
	if err != nil {
		t.Fatal(err)
	}
	return s, mock
}

func accountSnapshotRequest() accountstate.RatingAccountRequest {
	return accountstate.RatingAccountRequest{ContestID: uuid.NewString(), RatingInputID: uuid.NewString(), SnapshotID: uuid.NewString(), Cutoff: time.Date(2026, 12, 12, 11, 0, 0, 123, time.UTC), Participants: []string{uuid.NewString()}}
}

func snapshotRows(r accountstate.RatingAccountRequest, e accountstate.AccountEvidence) *sqlmock.Rows {
	a, _ := json.Marshal(r)
	b, _ := json.Marshal(e)
	return sqlmock.NewRows([]string{"request_json", "evidence_json"}).AddRow(a, b)
}

func TestRatingAccountSnapshotImmutableReplayAndConflict(t *testing.T) {
	for _, name := range []string{"replay", "changed_participants", "changed_cutoff", "source_unavailable"} {
		t.Run(name, func(t *testing.T) {
			s, mock := newAccountSnapshotMock(t)
			r := accountSnapshotRequest()
			e, _ := accountstate.ResolveAccountEvidence(uuid.NewString(), r, r.Cutoff.Add(-time.Hour), nil)
			request := r
			if name == "changed_participants" {
				request.Participants = []string{uuid.NewString()}
			}
			if name == "changed_cutoff" {
				request.Cutoff = request.Cutoff.Add(time.Nanosecond)
			}
			expect := mock.ExpectQuery("SELECT request_json, evidence_json").WithArgs(r.RatingInputID)
			if name == "source_unavailable" {
				expect.WillReturnError(errors.New("private account/database details"))
			} else {
				expect.WillReturnRows(snapshotRows(r, e))
			}
			got, err := s.ResolveRatingAccountSnapshot(t.Context(), request)
			switch name {
			case "replay":
				if err != nil || got.ID != e.ID || !got.ValidFor(r) {
					t.Fatal("original immutable proof not recovered")
				}
			case "source_unavailable":
				if err != accountstate.ErrUnavailable {
					t.Fatal("raw source failure or fabricated state")
				}
			default:
				if err != accountstate.ErrBindingConflict {
					t.Fatal("changed binding did not conflict")
				}
			}
			// No source/history/current re-read is expected for persisted binding.
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRatingAccountSnapshotWholeObservationAndRecovery(t *testing.T) {
	for _, name := range []string{"covered", "unknown_before_enrollment", "ambiguous_commit", "future_cutoff", "concurrent_writer"} {
		t.Run(name, func(t *testing.T) {
			s, mock := newAccountSnapshotMock(t)
			r := accountSnapshotRequest()
			boundary := r.Cutoff.Add(-time.Hour)
			if name == "unknown_before_enrollment" {
				boundary = r.Cutoff.Add(time.Hour)
			}
			mock.ExpectQuery("SELECT request_json, evidence_json").WithArgs(r.RatingInputID).WillReturnRows(sqlmock.NewRows([]string{"request_json", "evidence_json"}))
			mock.ExpectBegin()
			mock.ExpectExec("SELECT set_config").WithArgs("statement_timeout", "statement_timeout", "statement_timeout", "statement_timeout").WillReturnResult(sqlmock.NewResult(0, 0))
			mock.ExpectExec("SELECT set_config").WithArgs("idle_in_transaction_session_timeout", "idle_in_transaction_session_timeout", "idle_in_transaction_session_timeout", "idle_in_transaction_session_timeout").WillReturnResult(sqlmock.NewResult(0, 0))
			observed := r.Cutoff.Add(2 * time.Hour)
			if name == "future_cutoff" {
				observed = r.Cutoff.Add(-time.Second)
			}
			mock.ExpectQuery("SELECT started_at, clock_timestamp").WillReturnRows(sqlmock.NewRows([]string{"started_at", "observed_at", "acquired"}).AddRow(boundary, observed, name != "concurrent_writer"))
			if name == "future_cutoff" || name == "concurrent_writer" {
				mock.ExpectRollback()
				if name == "concurrent_writer" {
					mock.ExpectQuery("SELECT request_json, evidence_json").WithArgs(r.RatingInputID).WillReturnRows(sqlmock.NewRows([]string{"request_json", "evidence_json"}))
				}
			} else {
				if name != "unknown_before_enrollment" {
					mock.ExpectQuery("SELECT DISTINCT ON").WithArgs("{"+r.Participants[0]+"}", r.Cutoff).WillReturnRows(sqlmock.NewRows([]string{"user_id", "revision", "effective_at", "present", "active", "suspended"}).AddRow(r.Participants[0], 1, boundary, true, true, false))
				}
				mock.ExpectExec("INSERT INTO public.auth_rating_account_snapshots").WithArgs(r.RatingInputID, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1))
				if name == "ambiguous_commit" {
					mock.ExpectCommit().WillReturnError(errors.New("private lost COMMIT response"))
					e, _ := accountstate.ResolveAccountEvidence(uuid.NewString(), r, boundary, nil)
					mock.ExpectQuery("SELECT request_json, evidence_json").WithArgs(r.RatingInputID).WillReturnRows(snapshotRows(r, e))
				} else {
					mock.ExpectCommit()
				}
			}
			got, err := s.ResolveRatingAccountSnapshot(t.Context(), r)
			if name == "future_cutoff" {
				if err != accountstate.ErrInvalidBinding {
					t.Fatal("future cutoff accepted")
				}
			} else if name == "concurrent_writer" {
				if err != accountstate.ErrUnavailable {
					t.Fatal("concurrent writer promoted incomplete observation")
				}
			} else if err != nil || !got.ValidFor(r) || got.AccountsComplete != (name != "unknown_before_enrollment") {
				t.Fatalf("invalid whole-set evidence: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
