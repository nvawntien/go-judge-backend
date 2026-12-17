package postgres

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go-judge-system/services/notification/internal/domain"
)

type stubRow struct {
	scanFn func(dest ...any) error
}

func (r stubRow) Scan(dest ...any) error {
	return r.scanFn(dest...)
}

type stubRowQuerier struct {
	queryRowFn func(ctx context.Context, sql string, args ...any) pgx.Row
}

func (q stubRowQuerier) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return q.queryRowFn(ctx, sql, args...)
}

func TestReadRecipientVersion(t *testing.T) {
	ctx := context.Background()
	userID := uuid.MustParse("11111111-1111-4111-8111-111111111111")

	t.Run("missing_row_returns_zero_without_write", func(t *testing.T) {
		var capturedSQL string
		var capturedArgs []any
		q := stubRowQuerier{
			queryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
				capturedSQL = sql
				capturedArgs = args
				return stubRow{scanFn: func(...any) error { return pgx.ErrNoRows }}
			},
		}
		version, err := readRecipientVersion(ctx, q, userID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if version != 0 {
			t.Fatalf("version = %d, want 0", version)
		}
		if capturedSQL != queryRecipientVersionSQL {
			t.Fatalf("unexpected SQL: %q", capturedSQL)
		}
		if len(capturedArgs) != 1 || capturedArgs[0] != userID.String() {
			t.Fatalf("unexpected args: %v", capturedArgs)
		}
	})

	t.Run("existing_max_int64_version", func(t *testing.T) {
		q := stubRowQuerier{
			queryRowFn: func(context.Context, string, ...any) pgx.Row {
				return stubRow{scanFn: func(dest ...any) error {
					*(dest[0].(*int64)) = math.MaxInt64
					return nil
				}}
			},
		}
		version, err := readRecipientVersion(ctx, q, userID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if version != math.MaxInt64 {
			t.Fatalf("version = %d, want %d", version, int64(math.MaxInt64))
		}
	})

	t.Run("query_error_maps_to_unavailable", func(t *testing.T) {
		q := stubRowQuerier{
			queryRowFn: func(context.Context, string, ...any) pgx.Row {
				return stubRow{scanFn: func(...any) error { return errors.New("connection reset") }}
			},
		}
		if _, err := readRecipientVersion(ctx, q, userID); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("err = %v, want domain.ErrUnavailable", err)
		}
	})

	t.Run("nil_querier_or_nil_uuid_fails_closed", func(t *testing.T) {
		if _, err := readRecipientVersion(ctx, nil, userID); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("err = %v, want domain.ErrUnavailable", err)
		}
		q := stubRowQuerier{queryRowFn: func(context.Context, string, ...any) pgx.Row {
			t.Fatal("QueryRow must not be called for nil UUID")
			return nil
		}}
		if _, err := readRecipientVersion(ctx, q, uuid.Nil); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("err = %v, want domain.ErrUnavailable", err)
		}
	})
}
