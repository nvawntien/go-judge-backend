package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	d "go-judge-system/services/auth/internal/domain/directory"
	gormpg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func directorySQLFixture(t *testing.T) (*ModeratorDirectoryStore, sqlmock.Sqlmock, d.Binding, time.Time) {
	t.Helper()
	db, m, e := sqlmock.New()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = db.Close() })
	g, e := gorm.Open(gormpg.New(gormpg.Config{Conn: db}), &gorm.Config{Logger: logger.Discard})
	if e != nil {
		t.Fatal(e)
	}
	s, e := NewModeratorDirectoryStore(g, 4, 1024)
	if e != nil {
		t.Fatal(e)
	}
	due := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	return s, m, d.Binding{Caller: "spiffe://astracode/service/notification", RequestID: uuid.New(), DueAt: due, PageSize: 100, SigningKeyID: strings.Repeat("a", 64)}, due.Add(time.Minute)
}
func directorySQLRead(m sqlmock.Sqlmock, b d.Binding, rows *sqlmock.Rows) {
	m.ExpectBegin()
	m.ExpectExec(regexp.QuoteMeta("SELECT pg_advisory_xact_lock(795033,15)")).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectQuery("SELECT request_id,.*signing_key_id,recipient_count,population_erased_at FROM auth_moderator_snapshots").WithArgs(b.RequestID).WillReturnRows(rows)
}
func directorySQLBegin(m sqlmock.Sqlmock, b d.Binding, now time.Time, rows *sqlmock.Rows) {
	directorySQLRead(m, b, rows)
	m.ExpectQuery(regexp.QuoteMeta("SELECT clock_timestamp()")).WillReturnRows(sqlmock.NewRows([]string{"clock_timestamp"}).AddRow(now))
}
func TestAuthDirectoryCandidateAtomicallyFreezesEligiblePopulation(t *testing.T) {
	s, m, b, now := directorySQLFixture(t)
	directorySQLBegin(m, b, now, sqlmock.NewRows([]string{"request_id"}))
	m.ExpectQuery("SELECT count\\(\\*\\) FROM auth_moderator_snapshots$").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	m.ExpectQuery("SELECT count\\(\\*\\) FROM auth_moderator_snapshots WHERE").WithArgs(b.Caller, b.DueAt).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	// The actual production query must own eligibility, ordering and overflow detection.
	m.ExpectQuery("SELECT statement_timestamp.*WHERE is_active IS TRUE AND is_suspended IS FALSE AND role IN \\('moderator','admin'\\) ORDER BY id LIMIT \\$1").WithArgs(10001).WillReturnRows(sqlmock.NewRows([]string{"observed_at", "member_json"}).AddRow(now, `["11111111-1111-4111-8111-111111111111"]`))
	m.ExpectExec("INSERT INTO auth_moderator_snapshots").WithArgs(b.RequestID, sqlmock.AnyArg(), b.Caller, b.DueAt, 100, now, b.DueAt.Add(15*time.Minute), b.SigningKeyID, 1, `["11111111-1111-4111-8111-111111111111"]`).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectCommit()
	snapshot, e := s.Snapshot(context.Background(), b, true)
	if e != nil || len(snapshot.Members) != 1 || !snapshot.ObservedAt.Equal(now) {
		t.Fatal("candidate population transaction failed", e)
	}
	if e := m.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
}

func directoryPopulationJSON(n int) string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
	}
	data, _ := json.Marshal(ids)
	return string(data)
}

func TestAuthDirectoryPopulationBoundPreventsInvalidCommit(t *testing.T) {
	for _, tc := range []struct {
		size, count int
		ok          bool
	}{{1, 100, true}, {1, 101, false}, {50, 5000, true}, {50, 5001, false}, {0, 10000, true}} {
		t.Run(fmt.Sprintf("size%d_count%d", tc.size, tc.count), func(t *testing.T) {
			s, m, b, now := directorySQLFixture(t)
			b.PageSize = tc.size
			effective := tc.size
			if effective == 0 {
				effective = 100
			}
			directorySQLBegin(m, b, now, sqlmock.NewRows([]string{"request_id"}))
			m.ExpectQuery("SELECT count\\(\\*\\) FROM auth_moderator_snapshots$").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			m.ExpectQuery("SELECT count\\(\\*\\) FROM auth_moderator_snapshots WHERE").WithArgs(b.Caller, b.DueAt).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			population := directoryPopulationJSON(tc.count)
			m.ExpectQuery("SELECT statement_timestamp.*LIMIT \\$1").WithArgs(100*effective + 1).WillReturnRows(sqlmock.NewRows([]string{"observed_at", "member_json"}).AddRow(now, population))
			if tc.ok {
				m.ExpectExec("INSERT INTO auth_moderator_snapshots").WithArgs(b.RequestID, sqlmock.AnyArg(), b.Caller, b.DueAt, effective, now, b.DueAt.Add(15*time.Minute), b.SigningKeyID, tc.count, population).WillReturnResult(sqlmock.NewResult(0, 1))
				m.ExpectCommit()
			} else {
				m.ExpectRollback()
			}
			_, err := s.Snapshot(context.Background(), b, true)
			if (tc.ok && err != nil) || (!tc.ok && !errors.Is(err, d.ErrCapacity)) {
				t.Fatal("population bound differs", err)
			}
			if err := m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAuthDirectoryRecoveredOversizePopulationIsRejected(t *testing.T) {
	s, m, b, now := directorySQLFixture(t)
	b.PageSize = 1
	rows := sqlmock.NewRows([]string{"request_id", "snapshot_id", "caller", "due_at", "page_size", "observed_at", "expires_at", "member_json", "signing_key_id", "recipient_count", "population_erased_at"}).AddRow(b.RequestID, uuid.New(), b.Caller, b.DueAt, 1, now, b.DueAt.Add(15*time.Minute), directoryPopulationJSON(101), b.SigningKeyID, 101, nil)
	directorySQLBegin(m, b, now, rows)
	m.ExpectRollback()
	if _, err := s.Snapshot(context.Background(), b, true); !errors.Is(err, d.ErrCapacity) {
		t.Fatal("malformed recovered population accepted", err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestAuthDirectoryReplayNeverRequeriesCurrentEligibility(t *testing.T) {
	s, m, b, now := directorySQLFixture(t)
	id := uuid.New()
	rows := sqlmock.NewRows([]string{"request_id", "snapshot_id", "caller", "due_at", "page_size", "observed_at", "expires_at", "member_json", "signing_key_id", "recipient_count", "population_erased_at"}).AddRow(b.RequestID, id, b.Caller, b.DueAt, 100, now, b.DueAt.Add(15*time.Minute), `[]`, b.SigningKeyID, 0, nil)
	directorySQLBegin(m, b, now, rows)
	m.ExpectCommit()
	snapshot, e := s.Snapshot(context.Background(), b, true)
	if e != nil || snapshot.ID != id || len(snapshot.Members) != 0 {
		t.Fatal("immutable replay failed", e)
	}
	if e := m.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
}
func TestAuthDirectoryMissingPageCannotCreateReplacement(t *testing.T) {
	s, m, b, now := directorySQLFixture(t)
	directorySQLBegin(m, b, now, sqlmock.NewRows([]string{"request_id"}))
	m.ExpectRollback()
	if _, e := s.Snapshot(context.Background(), b, false); !errors.Is(e, d.ErrBinding) {
		t.Fatal("missing page recreated snapshot")
	}
	if e := m.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
}
func TestAuthDirectoryAdmissionCapacityAndSanitizedRollback(t *testing.T) {
	for _, capacity := range []bool{true, false} {
		s, m, b, now := directorySQLFixture(t)
		directorySQLBegin(m, b, now, sqlmock.NewRows([]string{"request_id"}))
		want := d.ErrCapacity
		if capacity {
			m.ExpectQuery("SELECT count\\(\\*\\) FROM auth_moderator_snapshots$").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1024))
			m.ExpectQuery("SELECT count\\(\\*\\) FROM auth_moderator_snapshots WHERE").WithArgs(b.Caller, b.DueAt).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		} else {
			want = d.ErrUnavailable
			m.ExpectQuery("SELECT count\\(\\*\\) FROM auth_moderator_snapshots$").WillReturnError(errors.New("sensitive SQL and recipient"))
		}
		m.ExpectRollback()
		if _, e := s.Snapshot(context.Background(), b, true); e != want {
			t.Fatal("capacity/error boundary differs", e)
		}
		if e := m.ExpectationsWereMet(); e != nil {
			t.Fatal(e)
		}
	}
}

func TestAuthDirectoryErasedPopulationRejectedBeforeAnyClockOrCreation(t *testing.T) {
	for _, create := range []bool{false, true} {
		for _, count := range []int{0, 1} {
			t.Run(fmt.Sprintf("create%t_count%d", create, count), func(t *testing.T) {
				s, m, b, now := directorySQLFixture(t)
				rows := sqlmock.NewRows([]string{"request_id", "snapshot_id", "caller", "due_at", "page_size", "observed_at", "expires_at", "member_json", "signing_key_id", "recipient_count", "population_erased_at"}).AddRow(b.RequestID, uuid.New(), b.Caller, b.DueAt, 100, now, b.DueAt.Add(15*time.Minute), `[]`, b.SigningKeyID, count, b.DueAt.Add(time.Hour))
				directorySQLRead(m, b, rows)
				// No clock query, eligibility query, capacity query or INSERT is permitted.
				// Rejection is unconditional even if wall-clock recovery would otherwise pass.
				m.ExpectRollback()
				snapshot, err := s.Snapshot(context.Background(), b, create)
				if !errors.Is(err, d.ErrBinding) || snapshot.ID != uuid.Nil || snapshot.Members != nil {
					t.Fatal("erased population became authoritative evidence", err)
				}
				if err := m.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
func TestAuthDirectoryRecoveredPopulationCountMustMatch(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		count      any
		valid      bool
	}{
		{"authoritative_empty", `[]`, 0, true},
		{"intact_one", directoryPopulationJSON(1), 1, true},
		{"erased_shape_without_marker", `[]`, 1, false},
		{"count_zero_with_member", directoryPopulationJSON(1), 0, false},
		{"partial_population", directoryPopulationJSON(1), 2, false},
		{"missing_count", `[]`, nil, false},
		{"negative_count", `[]`, -1, false},
		{"missing_array", `null`, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, m, b, now := directorySQLFixture(t)
			id := uuid.New()
			rows := sqlmock.NewRows([]string{"request_id", "snapshot_id", "caller", "due_at", "page_size", "observed_at", "expires_at", "member_json", "signing_key_id", "recipient_count", "population_erased_at"}).AddRow(b.RequestID, id, b.Caller, b.DueAt, 100, now, b.DueAt.Add(15*time.Minute), tc.body, b.SigningKeyID, tc.count, nil)
			directorySQLBegin(m, b, now, rows)
			if tc.valid {
				m.ExpectCommit()
			} else {
				m.ExpectRollback()
			}
			result, err := s.Snapshot(context.Background(), b, true)
			if tc.valid {
				if err != nil || result.ID != id {
					t.Fatal("legitimate immutable population rejected", err)
				}
			} else if !errors.Is(err, d.ErrUnavailable) || result.ID != uuid.Nil {
				t.Fatal("inconsistent recovered count accepted", err)
			}
			if err := m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
