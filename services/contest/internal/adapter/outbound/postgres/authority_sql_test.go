//go:build contest_sql

package postgres

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

func newAuthoritySQLFixture(t *testing.T) (context.Context, *sql.DB, domain.Binding) {
	t.Helper()
	return newContestSQLFixture(t, false)
}

func newContestSQLFixture(t *testing.T, integrated bool) (context.Context, *sql.DB, domain.Binding) {
	t.Helper()
	socket := os.Getenv("CONTEST_SQL_SOCKET")
	if os.Getenv("CONTEST_DISPOSABLE_SQL_FIXTURE") != "1" || socket == "" {
		t.Skip("requires isolated Contest PostgreSQL campaign")
	}
	scratch := filepath.Dir(socket)
	if filepath.Dir(scratch) != "/tmp" || !strings.HasPrefix(filepath.Base(scratch), "astracode-contest-sql.") ||
		filepath.Base(socket) != "socket" || strings.ContainsAny(socket, " \t\n'\\") {
		t.Fatal("invalid Contest fixture socket directory")
	}
	info, err := os.Lstat(filepath.Join(socket, ".s.PGSQL.5432"))
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		t.Fatal("Contest fixture Unix socket is absent")
	}
	config, err := pgx.ParseConfig("host=" + socket + " port=5432 dbname=contest_fixture user=contest_fixture_client sslmode=disable")
	if err != nil {
		t.Fatal("invalid PostgreSQL fixture configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)

	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	schema := "contest_authority_fixture_" + hex.EncodeToString(suffix[:])
	control := stdlib.OpenDB(*config)
	t.Cleanup(func() { _ = control.Close() })
	var isolated bool
	if err := control.QueryRowContext(ctx, `SELECT inet_server_addr() IS NULL AND
		current_database() = 'contest_fixture' AND current_user = 'contest_fixture_client' AND
		NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls)
		FROM pg_roles WHERE rolname = current_user`).Scan(&isolated); err != nil || !isolated {
		t.Fatal("Contest fixture lacks the required isolated database role")
	}
	if _, err := control.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal("cannot create PostgreSQL fixture schema")
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := control.ExecContext(cleanupCtx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error("cannot remove PostgreSQL fixture schema")
		}
	})

	fixtureConfig := config.Copy()
	fixtureConfig.RuntimeParams["search_path"] = schema
	fixtureConfig.RuntimeParams["application_name"] = schema
	fixtureConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	db := stdlib.OpenDB(*fixtureConfig)
	t.Cleanup(func() { _ = db.Close() })
	schemaPath := filepath.Join("..", "..", "..", "..", "candidate", "schema.sql")
	if integrated {
		schemaPath = filepath.Join("..", "..", "..", "..", "migrations", "00001_initial_schema.sql")
	}
	ddl, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, strings.Split(string(ddl), "-- +goose Down")[0]); err != nil {
		t.Fatalf("install candidate SQL: %v", err)
	}

	reminder := domain.Reminder{
		ID: sqlIDPrefix + "01", FactID: sqlIDPrefix + "02", ContestID: sqlIDPrefix + "03",
		Revision: 1 << 32, UserID: sqlIDPrefix + "04",
	}
	var startsAt time.Time
	store := New(db, nil)
	if err := store.Transact(ctx, reminder.ContestID, func(tx application.Tx) error {
		now, err := tx.Now()
		if err != nil {
			return err
		}
		startsAt = now.Add(5 * time.Minute)
		if err := tx.SaveContest(domain.Contest{ID: reminder.ContestID, CurrentRevision: reminder.Revision}); err != nil {
			return err
		}
		if err := tx.InsertSchedule(domain.Schedule{
			Revision: reminder.Revision, StartsAt: startsAt, EndsAt: startsAt.Add(90 * time.Minute), ProblemIDs: sqlProblemIDs(),
		}); err != nil {
			return err
		}
		return tx.InsertRegistration(domain.Registration{ID: sqlIDPrefix + "05", UserID: reminder.UserID})
	}); err != nil {
		t.Fatalf("seed Contest fixture: %v", err)
	}

	// This slice consumes reminder records. The scheduler and its owning
	// publication are separate, so seed a single synthetic reminder directly.
	body, err := json.Marshal(reminder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO contest_reminders
		(contest_id, revision, user_id, reminder_id, fact_id, body) VALUES ($1, $2, $3, $4, $5, $6::jsonb)`,
		reminder.ContestID, reminder.Revision, reminder.UserID, reminder.ID, reminder.FactID, string(body)); err != nil {
		t.Fatalf("seed reminder fixture: %v", err)
	}

	return ctx, db, domain.Binding{
		ContestID: reminder.ContestID, Revision: reminder.Revision, StartsAt: startsAt, UserID: reminder.UserID,
		ReminderID: reminder.ID, DeliveryID: sqlIDPrefix + "07", Channel: domain.Email,
		AttemptID: sqlIDPrefix + "08", WorkerFence: "email-fixture",
	}
}

const sqlIDPrefix = "b7e97d4c-88dc-4c50-9cd0-0000000000"
const sqlCaller = application.NotificationReminderCaller

func sqlProblemIDs() []int64 {
	return []int64{70, 71, 72, 73}
}

func TestAuthorityPostgreSQLRecoversGrantOutcomeAndSeal(t *testing.T) {
	ctx, db, binding := newAuthoritySQLFixture(t)
	store := New(db, nil)

	const authorizationID = sqlIDPrefix + "06"
	lost := &discardedCommit{Store: store, next: true}
	authority := application.NewReminderAuthority(lost, func() (string, error) { return authorizationID, nil })
	recovery := application.NewReminderAuthority(New(db, nil), nil)
	if state, err := authority.AuthorizeReminderAttempt(ctx, sqlCaller, binding); !errors.Is(err, application.ErrUnavailable) || state.Decision.Grant != nil {
		t.Fatalf("lost grant response: %v", err)
	}
	recovered, err := recovery.ResolveReminderAttempt(ctx, sqlCaller, binding, domain.Observe)
	grant := recovered.Decision.Grant
	if err != nil || recovered.Decision.Class != domain.Granted || recovered.Decision.Revision != 1 ||
		grant == nil || grant.ID != authorizationID || !grant.NotAfter.Equal(grant.AuthorizedAt.Add(30*time.Second)) {
		t.Fatalf("recover grant: %+v, %v", recovered.Decision, err)
	}

	report := domain.OutcomeReport{
		AuthorizationID: authorizationID, Kind: domain.NotStarted,
		EvidenceID: sqlIDPrefix + "09", RecordedAt: grant.AuthorizedAt.Add(789 * time.Nanosecond),
	}
	lost.next = true
	if state, err := authority.RecordReminderAttemptOutcome(ctx, sqlCaller, binding, report); !errors.Is(err, application.ErrUnavailable) || state.Outcome != nil {
		t.Fatalf("lost outcome response: %v", err)
	}
	observed, err := recovery.ResolveReminderAttempt(ctx, sqlCaller, binding, domain.Observe)
	if err != nil || observed.Outcome == nil || observed.Outcome.Revision != 1 ||
		!observed.Outcome.Report.RecordedAt.Equal(report.RecordedAt) {
		t.Fatalf("recover outcome: %+v, %v", observed.Outcome, err)
	}
	repeated, err := recovery.RecordReminderAttemptOutcome(ctx, sqlCaller, binding, report)
	if err != nil || !reflect.DeepEqual(repeated, observed) {
		t.Fatalf("idempotent outcome report: %v", err)
	}

	binding.Channel = domain.InApp
	binding.AttemptID, binding.DeliveryID, binding.WorkerFence = sqlIDPrefix+"10", sqlIDPrefix+"11", "in-app-fixture"
	binding.PredecessorAttemptID = sqlIDPrefix + "12"
	deferred, err := authority.AuthorizeReminderAttempt(ctx, sqlCaller, binding)
	if err != nil || deferred.Decision.Class != domain.DeferredNoGrant || deferred.Decision.Revision != 1 {
		t.Fatalf("commit predecessor deferral: %+v, %v", deferred.Decision, err)
	}
	alternateBinding := binding
	alternateBinding.StartsAt = binding.StartsAt.In(time.FixedZone("fixture offset", 3600))
	sealed, err := authority.ResolveReminderAttempt(ctx, sqlCaller, alternateBinding, domain.SealNoGrant)
	if err != nil || sealed.Decision.Class != domain.ClosedNoGrant || sealed.Decision.Revision != 2 {
		t.Fatalf("commit terminal seal: %+v, %v", sealed.Decision, err)
	}
	authorizedAfterSeal, err := recovery.AuthorizeReminderAttempt(ctx, sqlCaller, binding)
	if err != nil || !reflect.DeepEqual(authorizedAfterSeal.Decision, sealed.Decision) {
		t.Fatalf("recover terminal seal from delayed authorize: %+v, %v", authorizedAfterSeal.Decision, err)
	}
}

type discardedCommit struct {
	application.Store
	next bool
}

func (s *discardedCommit) Transact(ctx context.Context, contestID string, fn func(application.Tx) error) error {
	err := s.Store.Transact(ctx, contestID, fn)
	if err == nil && s.next {
		s.next = false
		return application.ErrUnavailable
	}
	return err
}

func TestAuthorityPostgreSQLRaceOrders(t *testing.T) {
	for _, group := range []string{"reschedule", "seal", "competing-attempt", "predecessor-outcome"} {
		for _, reverse := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reverse=%t", group, reverse), func(t *testing.T) {
				ctx, db, binding := newAuthoritySQLFixture(t)
				base := New(db, nil)
				var a, b domain.Attempt
				first := authorizeSQLAttempt(ctx, binding, "20", &a)
				var second func(application.Store) error

				switch group {
				case "reschedule":
					proposed := domain.Schedule{
						StartsAt: binding.StartsAt.Add(-time.Minute), EndsAt: binding.StartsAt.Add(89 * time.Minute),
						ProblemIDs: sqlProblemIDs(),
					}
					var intent domain.Intent
					begin := func(store application.Store) error {
						var err error
						intent, err = application.NewCore(store, sqlNewID("21")).BeginSchedule(ctx, binding.ContestID, binding.Revision, proposed)
						return err
					}
					if reverse {
						if err := begin(base); err != nil {
							t.Fatal(err)
						}
					}
					second = func(store application.Store) error {
						if !reverse {
							if err := begin(store); err != nil {
								return err
							}
						}
						_, err := application.NewCore(store, nil).ConfirmSchedule(ctx, domain.ReservationEvidence{
							ContestID: binding.ContestID, OperationID: intent.OperationID, Revision: intent.Schedule.Revision,
							StartsAt: proposed.StartsAt, EndsAt: proposed.EndsAt, ConfirmedProblemIDs: proposed.ProblemIDs,
						})
						return err
					}
				case "seal":
					second = func(store application.Store) error {
						var err error
						b, err = sqlAuthority(store, "21").ResolveReminderAttempt(ctx, sqlCaller, binding, domain.SealNoGrant)
						return err
					}
				case "competing-attempt":
					other := binding
					other.AttemptID = sqlIDPrefix + "22"
					second = authorizeSQLAttempt(ctx, other, "21", &b)
				case "predecessor-outcome":
					var predecessor domain.Attempt
					if err := authorizeSQLAttempt(ctx, binding, "23", &predecessor)(base); err != nil ||
						predecessor.Decision.Class != domain.Granted || predecessor.Decision.Grant == nil {
						t.Fatalf("prepare predecessor: %v", err)
					}
					next := binding
					next.AttemptID, next.PredecessorAttemptID = sqlIDPrefix+"22", binding.AttemptID
					first = authorizeSQLAttempt(ctx, next, "20", &a)
					if err := first(base); err != nil {
						t.Fatal(err)
					}
					assertSQLDecision(t, a.Decision, domain.DeferredNoGrant, domain.PredecessorUnresolved, 1)
					second = func(store application.Store) error {
						_, err := sqlAuthority(store, "21").RecordReminderAttemptOutcome(ctx, sqlCaller, binding, domain.OutcomeReport{
							AuthorizationID: predecessor.Decision.Grant.ID, Kind: domain.NotStarted,
							EvidenceID: sqlIDPrefix + "24", RecordedAt: predecessor.Decision.Grant.AuthorizedAt,
						})
						return err
					}
				}

				if reverse {
					runAuthoritySQLRace(t, ctx, db, second, first)
				} else {
					runAuthoritySQLRace(t, ctx, db, first, second)
				}
				switch group {
				case "reschedule":
					if reverse {
						assertSQLDecision(t, a.Decision, domain.DeniedIneligible, domain.ObsoleteRevision, 1)
					} else {
						assertSQLDecision(t, a.Decision, domain.Granted, "", 1)
						recovered, err := sqlAuthority(base, "25").AuthorizeReminderAttempt(ctx, sqlCaller, binding)
						if err != nil || !reflect.DeepEqual(recovered.Decision, a.Decision) {
							t.Fatalf("grant changed after reschedule: %+v, %v", recovered.Decision, err)
						}
						binding.AttemptID = sqlIDPrefix + "26"
						if err := authorizeSQLAttempt(ctx, binding, "27", &b)(base); err != nil {
							t.Fatal(err)
						}
						assertSQLDecision(t, b.Decision, domain.DeniedIneligible, domain.ObsoleteRevision, 1)
					}
				case "seal":
					if reverse {
						assertSQLDecision(t, a.Decision, domain.ClosedNoGrant, domain.ExplicitSeal, 1)
					} else {
						assertSQLDecision(t, a.Decision, domain.Granted, "", 1)
					}
					if !reflect.DeepEqual(a.Decision, b.Decision) {
						t.Fatal("grant/seal winner changed")
					}
				case "competing-attempt":
					if reverse {
						a, b = b, a
					}
					assertSQLDecision(t, a.Decision, domain.Granted, "", 1)
					assertSQLDecision(t, b.Decision, domain.DeferredNoGrant, domain.RetryBlocked, 1)
				case "predecessor-outcome":
					if reverse {
						assertSQLDecision(t, a.Decision, domain.Granted, "", 2)
					} else {
						assertSQLDecision(t, a.Decision, domain.DeferredNoGrant, domain.PredecessorUnresolved, 2)
						if err := first(base); err != nil {
							t.Fatal(err)
						}
						assertSQLDecision(t, a.Decision, domain.Granted, "", 3)
					}
				}
			})
		}
	}
}

func authorizeSQLAttempt(ctx context.Context, binding domain.Binding, suffix string, result *domain.Attempt) func(application.Store) error {
	return func(store application.Store) error {
		var err error
		*result, err = sqlAuthority(store, suffix).AuthorizeReminderAttempt(ctx, sqlCaller, binding)
		return err
	}
}

func assertSQLDecision(t *testing.T, decision domain.Decision, class domain.DecisionClass, reason domain.Reason, revision int64) {
	t.Helper()
	if decision.Class != class || decision.Reason != reason || decision.Revision != revision ||
		(decision.Grant != nil) != (class == domain.Granted) {
		t.Fatalf("unexpected decision: %+v, want class %s, reason %s, revision %d", decision, class, reason, revision)
	}
}

func sqlNewID(suffix string) application.NewID {
	return func() (string, error) { return sqlIDPrefix + suffix, nil }
}

func sqlAuthority(store application.Store, suffix string) *application.ReminderAuthority {
	return application.NewReminderAuthority(store, sqlNewID(suffix))
}

func TestAuthorityPostgreSQLPredecessorChainR01(t *testing.T) {
	for _, scenario := range []string{"deferred", "absent", "cycle", "foreign"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, db, a := newAuthoritySQLFixture(t)
			base := New(db, nil)
			authority := sqlAuthority(base, "40")
			b, c := a, a
			b.AttemptID, b.PredecessorAttemptID = sqlIDPrefix+"41", a.AttemptID
			c.AttemptID, c.PredecessorAttemptID = sqlIDPrefix+"42", b.AttemptID
			seal := func(binding domain.Binding) {
				t.Helper()
				attempt, err := authority.ResolveReminderAttempt(ctx, sqlCaller, binding, domain.SealNoGrant)
				if err != nil || attempt.Decision.Class != domain.ClosedNoGrant {
					t.Fatalf("prepare terminal seal: %+v, %v", attempt.Decision, err)
				}
			}
			switch scenario {
			case "deferred":
				a.PredecessorAttemptID = sqlIDPrefix + "43"
				decision, err := authority.AuthorizeReminderAttempt(ctx, sqlCaller, a)
				if err != nil {
					t.Fatal(err)
				}
				assertSQLDecision(t, decision.Decision, domain.DeferredNoGrant, domain.PredecessorUnresolved, 1)
				ancestor := a
				ancestor.AttemptID, ancestor.PredecessorAttemptID = a.PredecessorAttemptID, ""
				seal(ancestor)
			case "cycle":
				a.PredecessorAttemptID = b.AttemptID
				seal(a)
			case "foreign":
				a.DeliveryID = sqlIDPrefix + "44"
				seal(a)
			}
			seal(b)
			decision, err := authority.AuthorizeReminderAttempt(ctx, sqlCaller, c)
			if scenario == "cycle" || scenario == "foreign" {
				if !errors.Is(err, application.ErrConflict) {
					t.Fatalf("invalid ancestry accepted: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			assertSQLDecision(t, decision.Decision, domain.DeferredNoGrant, domain.PredecessorUnresolved, 1)
			seal(a)
			decision, err = authority.AuthorizeReminderAttempt(ctx, sqlCaller, c)
			if err != nil {
				t.Fatal(err)
			}
			assertSQLDecision(t, decision.Decision, domain.Granted, "", 2)
		})
	}
}

// Pause the first operation after its actual writes and before commit. Confirm
// that the other operation is waiting on a PostgreSQL advisory lock before
// releasing the first transaction.
func runAuthoritySQLRace(t *testing.T, ctx context.Context, db *sql.DB, first, second func(application.Store) error) {
	t.Helper()
	ready, release := make(chan struct{}), make(chan struct{})
	var released sync.Once
	commit := func() { released.Do(func() { close(release) }) }
	raceCtx, cancelRace := context.WithTimeout(ctx, 8*time.Second)
	var workers sync.WaitGroup
	defer func() {
		cancelRace()
		commit()
		workers.Wait()
	}()

	base := &scopedSQLStore{Store: New(db, nil), ctx: raceCtx}
	winner := &heldCommit{Store: base, ready: ready, release: release}
	firstDone, secondDone := make(chan error, 1), make(chan error, 1)
	workers.Add(1)
	go func() {
		defer workers.Done()
		firstDone <- first(winner)
	}()
	select {
	case <-ready:
	case err := <-firstDone:
		t.Fatalf("first operation returned before staging writes: %v", err)
	case <-raceCtx.Done():
		t.Fatal("first operation did not stage writes")
	}
	workers.Add(1)
	go func() {
		defer workers.Done()
		secondDone <- second(base)
	}()

	waitCtx, cancel := context.WithTimeout(raceCtx, 4*time.Second)
	defer cancel()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		var waiting bool
		if err := db.QueryRowContext(waitCtx, `SELECT EXISTS (
			SELECT 1 FROM pg_locks l JOIN pg_stat_activity a USING (pid)
			WHERE a.datname = current_database() AND a.application_name = current_setting('application_name')
			AND l.locktype = 'advisory' AND NOT l.granted
		)`).Scan(&waiting); err != nil {
			t.Fatalf("observe PostgreSQL advisory wait: %v", err)
		}
		if waiting {
			break
		}
		select {
		case <-poll.C:
		case err := <-secondDone:
			t.Fatalf("second operation did not queue on the Contest anchor: %v", err)
		case <-waitCtx.Done():
			t.Fatal("second operation did not reach PostgreSQL advisory wait")
		}
	}
	commit()
	for _, done := range []<-chan error{firstDone, secondDone} {
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("competing operation did not commit: %v", err)
			}
		case <-raceCtx.Done():
			t.Fatal("competing operation did not return")
		}
	}
}

type scopedSQLStore struct {
	application.Store
	ctx context.Context
}

func (s *scopedSQLStore) Transact(_ context.Context, contestID string, fn func(application.Tx) error) error {
	return s.Store.Transact(s.ctx, contestID, fn)
}

type heldCommit struct {
	application.Store
	ready   chan<- struct{}
	release <-chan struct{}
}

func (s *heldCommit) Transact(ctx context.Context, contestID string, fn func(application.Tx) error) error {
	return s.Store.Transact(ctx, contestID, func(tx application.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		close(s.ready)
		select {
		case <-s.release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
}
