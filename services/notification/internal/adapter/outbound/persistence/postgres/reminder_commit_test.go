package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/domain"
)

type effectRollbackTx struct {
	revisionTxStub
	rollbackErr error
}

func (tx *effectRollbackTx) Rollback(ctx context.Context) error {
	tx.rolledBack = true
	return tx.rollbackErr
}

func TestReminderCommitRequiresAcknowledgedRollbackAndFreshFence(t *testing.T) {
	for _, tc := range []struct {
		name         string
		want         error
		transactions int
	}{
		{"aborted", nil, 2},
		{"lost rollback", domain.ErrUnavailable, 1},
		{"lost closure commit", domain.ErrUnavailable, 2},
		{"concurrent winner", domain.ErrStaleFence, 2},
		{"missing grant", domain.ErrStaleFence, 1},
		{"changed owner", domain.ErrStaleFence, 0},
		{"invalid alias", domain.ErrConflict, 1},
		{"expired after lock", domain.ErrUnavailable, 1},
		{"evidence appeared", domain.ErrStaleFence, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now().UTC().Truncate(time.Microsecond)
			fact, d := commitFixture(t, now)
			reader, err := NewInAppPrimaryReader(&pgxpool.Pool{}, fact, d)
			if err != nil {
				t.Fatal(err)
			}
			first, second := &effectRollbackTx{}, &effectRollbackTx{}
			if tc.name == "lost rollback" {
				first.rollbackErr = errors.New("lost reply")
			}
			if tc.name == "lost closure commit" {
				second.commitErr = errors.New("unknown closure")
			}
			transactions := 0
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			deadline, _ := ctx.Deadline()
			reader.begin = func(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
				transactions++
				if opts.IsoLevel != pgx.ReadCommitted || transactions > 2 {
					t.Fatal("unexpected transaction")
				}
				tx := first
				if transactions == 2 {
					if !first.rolledBack || first.rollbackErr != nil {
						t.Fatal("closure before acknowledged abort")
					}
					tx = second
				}
				step := 0
				tx.query = func(sql string, args ...any) pgx.Row {
					step++
					return revisionRow(func(out ...any) error {
						switch step {
						case 1:
							if !strings.Contains(sql, "recipient_state") || !strings.Contains(sql, "FOR UPDATE") || args[0] != fact.RecipientID {
								t.Fatal("recipient lock missing")
							}
							*out[0].(*bool) = true
						case 2:
							if !strings.Contains(sql, "reminder_fact_aliases") || !strings.Contains(sql, "FOR UPDATE OF d") || args[7] != fact.Fact.ID {
								t.Fatal("delivery lock missing")
							}
							*out[0].(*string) = "claimed"
							if tx == second && tc.name == "concurrent winner" {
								*out[0].(*string) = "effect_committed"
							}
						case 3:
							if args[1] != d.Binding.Fence.AttemptID || args[2] != d.Binding.Fence.OwnerID || args[4] != d.Grant.ID || !strings.Contains(sql, "FOR UPDATE OF a") {
								t.Fatal("attempt lock missing")
							}
							if tc.name == "missing grant" {
								return pgx.ErrNoRows
							}
							*out[0].(*bool) = true
						case 4:
							if strings.Count(sql, "NOT EXISTS") != 2 || !strings.Contains(sql, "INSERT INTO public.attempt_evidence") {
								t.Fatal("missing authoritative absence or evidence")
							}
							if tx == first {
								if sql != inAppStageSQL || !args[4].(time.Time).Equal(deadline.UTC().Truncate(time.Microsecond)) {
									t.Fatal("caller deadline not applied")
								}
								if tc.name == "expired after lock" {
									return pgx.ErrNoRows
								}
							} else {
								if strings.Contains(sql, "INSERT INTO public.inbox_items") || !strings.Contains(sql, "effect_not_committed") {
									t.Fatal("closure wrote an Inbox effect")
								}
								if tc.name == "evidence appeared" {
									return pgx.ErrNoRows
								}
							}
							*out[0].(*uuid.UUID) = args[len(args)-1].(uuid.UUID)
						default:
							t.Fatal("unexpected statement")
						}
						return nil
					})
				}
				return tx, nil
			}
			owner := d.Binding.Fence.OwnerID
			if tc.name == "changed owner" {
				owner = uuid.New()
			}
			if tc.name == "invalid alias" {
				fact.Fact.ID = uuid.New()
			}
			w, err := reader.stageInApp(ctx, fact, owner)
			if err == nil {
				err = w.abortAndClose(ctx)
			}
			if !errors.Is(err, tc.want) || transactions != tc.transactions || first.committed || transactions > 0 && !first.rolledBack {
				t.Fatalf("result=%v transactions=%d staged commit=%t", err, transactions, first.committed)
			}
			if second.committed != (tc.name == "aborted" || tc.name == "lost closure commit") {
				t.Fatal("unexpected closure commit")
			}
		})
	}
}
