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
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

func reminderRecoveryFixture(t *testing.T) (reminder.LogicalReminder, entity.ReminderDecision) {
	t.Helper()
	start := time.Date(2000, 2, 1, 12, 0, 0, 123456789, time.UTC)
	at := start.Add(-time.Minute).Truncate(time.Microsecond)
	contest := uuid.New()
	fact := reminder.LogicalReminder{
		Fact:      entity.Fact{ID: uuid.New(), Source: "astracode/contest-service", Subject: contest.String(), Type: "astracode.contest.starting-soon.v1", Digest: [32]byte{1}, OccurredAt: at},
		ContestID: contest, ReminderID: uuid.New(), RecipientID: uuid.New(), ScheduleRevision: 7, StartsAt: start, ExpiresAt: start, RemindAt: start.Add(-30 * time.Minute),
	}
	plan, err := reminder.PlanLogicalReminder(fact, at)
	if err != nil {
		t.Fatal(err)
	}
	binding := entity.ReminderBinding{
		Fence:      entity.Fence{DeliveryID: plan.Effects[0].TargetID, AttemptID: uuid.New(), OwnerID: uuid.New(), Generation: 3},
		ReminderID: fact.ReminderID, ContestID: contest, RecipientID: fact.RecipientID, ScheduleRevision: 7, Channel: entity.InApp, Kind: entity.ThirtyMinute, StartsAt: start,
	}
	return fact, entity.ReminderDecision{Binding: binding, Decision: entity.DecisionGranted, Category: entity.Eligible, Revision: 2, ObservedAt: at,
		Grant: &entity.Grant{ID: uuid.New(), AuthorizedAt: at, StartsAt: start, NotAfter: at.Add(30 * time.Second)}}
}

func TestInAppPrimaryReaderBindsOriginalAliasAndGrant(t *testing.T) {
	for name, change := range map[string]func(*entity.ReminderDecision){
		"channel":   func(d *entity.ReminderDecision) { d.Binding.Channel = entity.Email },
		"delivery":  func(d *entity.ReminderDecision) { d.Binding.Fence.DeliveryID = uuid.New() },
		"recipient": func(d *entity.ReminderDecision) { d.Binding.RecipientID = uuid.New() },
		"revision":  func(d *entity.ReminderDecision) { d.Binding.ScheduleRevision++ },
		"reminder":  func(d *entity.ReminderDecision) { d.Binding.ReminderID = uuid.New() },
		"start": func(d *entity.ReminderDecision) {
			d.Binding.StartsAt = d.Binding.StartsAt.Add(time.Nanosecond)
			d.Grant.StartsAt = d.Binding.StartsAt
		},
		"native precision": func(d *entity.ReminderDecision) {
			d.ObservedAt = d.ObservedAt.Add(time.Nanosecond)
			d.Grant.AuthorizedAt = d.ObservedAt
			d.Grant.NotAfter = d.Grant.NotAfter.Add(time.Nanosecond)
		},
	} {
		t.Run(name, func(t *testing.T) {
			fact, decision := reminderRecoveryFixture(t)
			change(&decision)
			if _, err := NewInAppPrimaryReader(&pgxpool.Pool{}, fact, decision); !errors.Is(err, domain.ErrConflict) {
				t.Fatalf("unbound reader: %v", err)
			}
		})
	}
}

func TestInAppPrimaryReaderRecoversOnlyLinkedWinner(t *testing.T) {
	for _, tc := range []struct {
		name       string
		want       error
		recovering bool
	}{
		{"committed", nil, false}, {"reported", nil, false}, {"absent", nil, true}, {"stale", domain.ErrStaleFence, true},
		{"missing alias", domain.ErrConflict, true}, {"different winner", domain.ErrConflict, true}, {"missing inbox", domain.ErrConflict, true},
		{"uncertain read commit", domain.ErrUnavailable, true}, {"unavailable", domain.ErrUnavailable, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fact, d := reminderRecoveryFixture(t)
			reader, err := NewInAppPrimaryReader(&pgxpool.Pool{}, fact, d)
			if err != nil {
				t.Fatal(err)
			}
			f := d.Binding.Fence
			queries := 0
			id := uuid.New()
			tx := &revisionTxStub{}
			if tc.name == "uncertain read commit" {
				tx.commitErr = errors.New("sensitive SQL detail")
			}
			tx.query = func(sql string, args ...any) pgx.Row {
				queries++
				return revisionRow(func(out ...any) error {
					if queries == 1 {
						if !strings.Contains(sql, "FOR UPDATE OF d,a") || !strings.Contains(sql, "NOT pg_is_in_recovery()") || args[0] != f.DeliveryID || args[1] != f.AttemptID || args[2] != f.OwnerID || args[3] != f.Generation || args[9] != int16(789) || args[12] != d.Grant.ID {
							t.Fatal("missing primary or grant fence")
						}
						if tc.name == "stale" {
							return pgx.ErrNoRows
						}
						if tc.name == "unavailable" {
							return errors.New("private diagnostic")
						}
						*out[0].(*string) = "effect_committed"
						if tc.name == "absent" {
							*out[0].(*string) = "recovering"
						}
						return nil
					}
					if queries != 2 || !strings.Contains(sql, "public.reminder_fact_aliases") || !strings.Contains(sql, "e.inbox_id=i.id") || args[2] != fact.Fact.ID {
						t.Fatal("missing winner or source alias")
					}
					if tc.name == "missing alias" {
						return pgx.ErrNoRows
					}
					if tc.name == "absent" {
						return nil
					}
					recorded := d.ObservedAt.Add(time.Second)
					*out[0].(**uuid.UUID) = &id
					*out[1].(**time.Time) = &recorded
					if tc.name == "reported" {
						revision := int64(1)
						committed := recorded.Add(time.Second)
						*out[2].(**time.Time) = &committed
						*out[3].(**int64) = &revision
					}
					*out[4].(*bool) = tc.name != "missing inbox"
					*out[5].(*bool) = tc.name != "different winner"
					return nil
				})
			}
			reader.begin = func(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
				deadline, ok := ctx.Deadline()
				if !ok || time.Until(deadline) > 2*time.Second || opts.IsoLevel != pgx.ReadCommitted {
					t.Fatal("unbounded or stale read")
				}
				return tx, nil
			}
			got, recovering, err := reminder.NewInAppRecovery(reader, nil).Recover(t.Context(), d.Binding, entity.AttemptState{Decision: d})
			if !errors.Is(err, tc.want) || recovering != tc.recovering || !tx.rolledBack {
				t.Fatalf("recovery=%v err=%v closed=%v", recovering, err, tx.rolledBack)
			}
			if recovering {
				if got.Outcome != nil {
					t.Fatal("unresolved evidence became an outcome")
				}
				return
			}
			if !tx.committed || got.Outcome == nil || got.Outcome.ID != id || got.Outcome.Outcome != entity.EffectCommitted || got.Outcome.GrantID != d.Grant.ID || got.Outcome.Binding != d.Binding || (got.Outcome.OutcomeRevision == 1) != (tc.name == "reported") {
				t.Fatal("changed original winner")
			}
		})
	}
}
