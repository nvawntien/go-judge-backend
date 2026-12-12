package postgres

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

type revisionDBStub struct {
	begin func(context.Context, pgx.TxOptions) (pgx.Tx, error)
	query func(context.Context, string, ...any) (pgx.Rows, error)
}

func (s revisionDBStub) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	return s.begin(ctx, opts)
}

func (s revisionDBStub) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return s.query(ctx, sql, args...)
}

type revisionRow func(...any) error

func (row revisionRow) Scan(out ...any) error { return row(out...) }

type revisionTxStub struct {
	pgx.Tx
	query      func(string, ...any) pgx.Row
	commitErr  error
	committed  bool
	rolledBack bool
}

func (tx *revisionTxStub) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	return tx.query(sql, args...)
}

func (tx *revisionTxStub) Commit(context.Context) error {
	tx.committed = true
	return tx.commitErr
}

func (tx *revisionTxStub) Rollback(context.Context) error {
	tx.rolledBack = true
	return nil
}

func TestRevisionSnapshotUsesOneReadOnlyRepeatableReadTransaction(t *testing.T) {
	for _, tc := range []struct {
		name  string
		role  auth.Role
		count int64
	}{
		{"user excludes digest", auth.User, 2},
		{"moderator includes digest", auth.Moderator, 5},
		{"admin includes digest", auth.Admin, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actor := testkit.Actor()
			actor.Role = tc.role
			queries := 0
			tx := &revisionTxStub{query: func(query string, args ...any) pgx.Row {
				queries++
				for _, clause := range []string{"SELECT state.version", "SELECT count(*)", "item.recipient_id = state.recipient_id", "item.read_at IS NULL", "($2::boolean OR item.kind <> $3)", "state.recipient_id = $1"} {
					if !strings.Contains(query, clause) {
						t.Fatalf("snapshot query is missing %q", clause)
					}
				}
				if !slices.Equal(args, []any{actor.UserID, tc.role != auth.User, string(entity.ModeratorDigest)}) {
					t.Fatalf("incorrect owner/filter parameters: %v", args)
				}
				return revisionRow(func(out ...any) error {
					*out[0].(*int64), *out[1].(*int64) = math.MaxInt64, tc.count
					return nil
				})
			}}
			reader := newRevisionReader(revisionDBStub{begin: func(_ context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
				if opts != (pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}) {
					t.Fatalf("transaction options = %+v", opts)
				}
				return tx, nil
			}})
			got, err := reader.Snapshot(t.Context(), actor)
			if err != nil || got.Version != math.MaxInt64 || got.UnreadCount != tc.count || queries != 1 || !tx.committed || !tx.rolledBack {
				t.Fatalf("expected one coherent snapshot and transaction cleanup, got %+v, %v", got, err)
			}
		})
	}
}

func TestRevisionSnapshotMissingOwnerAndDBErrors(t *testing.T) {
	dbErr := errors.New("internal database detail")
	for _, tc := range []struct {
		name      string
		readErr   error
		commitErr error
		wantErr   error
		commit    bool
	}{
		{"missing owner yields zero", pgx.ErrNoRows, nil, nil, true},
		{"read failure", dbErr, nil, domain.ErrUnavailable, false},
		{"commit failure", nil, dbErr, domain.ErrUnavailable, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &revisionTxStub{commitErr: tc.commitErr, query: func(string, ...any) pgx.Row {
				return revisionRow(func(out ...any) error {
					*out[0].(*int64), *out[1].(*int64) = 7, 3
					return tc.readErr
				})
			}}
			reader := newRevisionReader(revisionDBStub{begin: func(context.Context, pgx.TxOptions) (pgx.Tx, error) {
				return tx, nil
			}})
			snapshot, err := reader.Snapshot(t.Context(), testkit.Actor())
			if !errors.Is(err, tc.wantErr) || snapshot.Version != 0 || snapshot.UnreadCount != 0 || tx.committed != tc.commit || !tx.rolledBack {
				t.Fatalf("unexpected snapshot or cleanup: %+v, %v", snapshot, err)
			}
		})
	}
}

type revisionRowsStub struct {
	pgx.Rows
	owner   uuid.UUID
	version int64
	err     error
	read    bool
	closed  bool
}

func (rows *revisionRowsStub) Next() bool {
	if rows.read {
		return false
	}
	rows.read = true
	return true
}

func (rows *revisionRowsStub) Scan(out ...any) error {
	*out[0].(*pgtype.UUID) = pgtype.UUID{Bytes: rows.owner, Valid: true}
	*out[1].(*int64) = rows.version
	return nil
}

func (rows *revisionRowsStub) Err() error { return rows.err }

func (rows *revisionRowsStub) Close() { rows.closed = true }

func TestRevisionVersionsPollOnlyOwnerVersions(t *testing.T) {
	owner, missing := testkit.Actor().UserID, uuid.UUID{2}
	for _, dbErr := range []error{nil, errors.New("failed after first row")} {
		rows := &revisionRowsStub{owner: owner, version: math.MaxInt64, err: dbErr}
		reader := newRevisionReader(revisionDBStub{query: func(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
			if !strings.Contains(sql, "SELECT recipient_id, version") || !strings.Contains(sql, "ANY($1::uuid[])") || strings.Contains(sql, "inbox_items") {
				t.Fatal("version poll must only read owner versions")
			}
			want := []pgtype.UUID{{Bytes: owner, Valid: true}, {Bytes: missing, Valid: true}}
			if len(args) != 1 || !slices.Equal(args[0].([]pgtype.UUID), want) {
				t.Fatal("wrong owner batch")
			}
			return rows, nil
		}})
		got, err := reader.Versions(t.Context(), []uuid.UUID{owner, missing})
		if !rows.closed {
			t.Fatal("poll rows not closed")
		}
		if dbErr != nil {
			if !errors.Is(err, domain.ErrUnavailable) || got != nil {
				t.Fatal("partial poll result escaped on database failure")
			}
		} else if err != nil || len(got) != 1 || got[owner] != math.MaxInt64 || got[missing] != 0 {
			t.Fatalf("wrong versions: %v, %v", got, err)
		}
	}
}

func TestRevisionReadersShareBoundedCancelableReadSlots(t *testing.T) {
	reader := newRevisionReader(revisionDBStub{})
	for range 4 {
		if err := reader.acquire(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := reader.Snapshot(ctx, testkit.Actor()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled snapshot = %v", err)
	}
	if _, err := reader.Versions(ctx, []uuid.UUID{testkit.Actor().UserID}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled poll = %v", err)
	}
	for range 4 {
		reader.release()
	}
	if len(reader.slots) != 0 || cap(reader.slots) != 4 {
		t.Fatal("revision read limit or slot cleanup differs from design")
	}
}
