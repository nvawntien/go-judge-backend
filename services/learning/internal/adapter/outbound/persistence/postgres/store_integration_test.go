package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	learninghttp "go-judge-system/services/learning/internal/adapter/inbound/http"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/application/usecase/learning"
	"go-judge-system/services/learning/internal/domain"
	"go.uber.org/zap"
)

// Only the dedicated disposable fixture runner opts in; no configurable DSN or
// production database is accepted. All writes use a restricted DML-only role.
func TestLearningPostgres(t *testing.T) {
	port := os.Getenv("ASTRACODE_LEARNING_TEST_PGPORT")
	if port == "" {
		t.Skip("requires isolated PostgreSQL 15.6 candidate fixture; see module README")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		t.Fatal("invalid fixture loopback port")
	}
	dsn := fmt.Sprintf("host=127.0.0.1 port=%d user=learning_fixture password=disposable_learning_fixture dbname=learning_persistence_test sslmode=disable connect_timeout=5", n)
	open := func() *sql.DB {
		db, err := sql.Open("pgx", dsn)
		check(t, err)
		db.SetMaxOpenConns(8)
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := open()
	other := open()
	var version int
	var role, database, comment string
	var super, create bool
	check(t, db.QueryRow(`SELECT current_setting('server_version_num')::int,current_user,current_database(),shobj_description(oid,'pg_database') FROM pg_database WHERE datname=current_database()`).Scan(&version, &role, &database, &comment))
	check(t, db.QueryRow(`SELECT rolsuper,has_schema_privilege(current_user,'public','CREATE') FROM pg_roles WHERE rolname=current_user`).Scan(&super, &create))
	_, source, _, _ := runtime.Caller(0)
	candidate, err := os.ReadFile(filepath.Join(filepath.Dir(source), "../../../../../migrations/00001_initial_schema.sql"))
	check(t, err)
	expected := fmt.Sprintf("AstraCode disposable Learning candidate %x", sha256.Sum256(candidate))
	if version != 150006 || role != "learning_fixture" || database != "learning_persistence_test" || comment != expected || super || create {
		t.Fatal("database is not the exact isolated candidate fixture with restricted runtime role")
	}
	var rows int
	check(t, db.QueryRow(`SELECT (SELECT count(*) FROM public.learning_roadmaps)+(SELECT count(*) FROM public.learning_progress)+(SELECT count(*) FROM public.learning_solved_items)`).Scan(&rows))
	if rows != 0 {
		t.Fatal("fixture is not empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	fresh := func() outbound.LearningRepository {
		_, err := db.ExecContext(ctx, `DELETE FROM public.learning_solved_items; DELETE FROM public.learning_progress; DELETE FROM public.learning_roadmaps`)
		check(t, err)
		return NewLearningRepository(db)
	}

	t.Run("SolvedHelperSharesOwningSQLCommitAndRollback", func(t *testing.T) {
		store := fresh()
		problem := domain.Item{Kind: domain.Problem, ID: "17"}
		quiz := domain.Item{Kind: domain.Quiz, ID: "17"}
		abort := errors.New("later owning transaction operation failed")
		err := store.Transact(ctx, func(tx outbound.LearningTx) error {
			check(t, learning.ApplySolvedInTx(tx, "alice", problem))
			check(t, learning.ApplySolvedInTx(tx, "alice", quiz))
			check(t, tx.PutProgress("alice", "roadmap", domain.Progress{Followed: true}))
			return abort
		})
		if !errors.Is(err, abort) {
			t.Fatal("callback failure lost")
		}
		check(t, NewLearningRepository(other).Transact(ctx, func(tx outbound.LearningTx) error {
			facts, err := tx.Solved("alice")
			if err != nil {
				return err
			}
			progress, err := tx.Progress("alice", "roadmap")
			if err != nil {
				return err
			}
			if len(facts) != 0 || progress.Followed {
				t.Fatal("fact or progress escaped rollback")
			}
			return nil
		}))
		check(t, store.Transact(ctx, func(tx outbound.LearningTx) error {
			for range 2 {
				if err := learning.ApplySolvedInTx(tx, "alice", problem); err != nil {
					return err
				}
				if err := learning.ApplySolvedInTx(tx, "alice", quiz); err != nil {
					return err
				}
			}
			return tx.PutProgress("alice", "roadmap", domain.Progress{Followed: true})
		}))
		check(t, NewLearningRepository(other).Transact(ctx, func(tx outbound.LearningTx) error {
			facts, err := tx.Solved("alice")
			if err != nil {
				return err
			}
			bob, err := tx.Solved("bob")
			if err != nil {
				return err
			}
			progress, err := tx.Progress("alice", "roadmap")
			if err != nil {
				return err
			}
			if len(facts) != 2 || !facts[problem] || !facts[quiz] || len(bob) != 0 || !progress.Followed {
				t.Fatal("committed facts lost, duplicated or crossed accounts")
			}
			return nil
		}))
	})
	t.Run("AllPortsRoundTripIsolationAndRemovedMarks", func(t *testing.T) {
		store := fresh()
		r := roadmap()
		check(t, store.Transact(ctx, func(tx outbound.LearningTx) error {
			_, err := tx.Roadmap("missing")
			if !errors.Is(err, domain.ErrNotFound) {
				return fmt.Errorf("missing roadmap: %w", err)
			}
			p, err := tx.Progress("alice", "missing")
			if err != nil {
				return err
			}
			if p.Followed || len(p.ReadingDone) != 0 {
				return errors.New("nonempty missing progress")
			}
			ids, err := tx.Followed("alice")
			if err != nil {
				return err
			}
			if len(ids) != 0 {
				return errors.New("nonempty missing follows")
			}
			facts, err := tx.Solved("alice")
			if err != nil {
				return err
			}
			if len(facts) != 0 {
				return errors.New("nonempty missing facts")
			}
			if err = tx.PutRoadmap(r); err != nil {
				return err
			}
			if err = tx.PutProgress("alice", r.ID, domain.Progress{Followed: true, ReadingDone: map[string]bool{"a": true, "removed": true}}); err != nil {
				return err
			}
			if err = tx.PutProgress("bob", r.ID, domain.Progress{ReadingDone: map[string]bool{"b": true}}); err != nil {
				return err
			}
			if err = tx.PutProgress("alice", "absent", domain.Progress{}); err != nil {
				return err
			}
			for _, user := range []string{"alice", "bob"} {
				if err = tx.MarkSolved(user, domain.Item{Kind: domain.Problem, ID: "same"}); err != nil {
					return err
				}
			}
			for range 2 {
				if err = tx.MarkSolved("alice", domain.Item{Kind: domain.Quiz, ID: "same"}); err != nil {
					return err
				}
			}
			return nil
		}))
		// A separate Store/pool must see durable data and preserve authored slice order.
		check(t, NewLearningRepository(other).Transact(ctx, func(tx outbound.LearningTx) error {
			got, err := tx.Roadmap(r.ID)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(got, r) {
				t.Fatalf("roundtrip definition differs: %+v", got)
			}
			p, err := tx.Progress("alice", r.ID)
			if err != nil {
				return err
			}
			if !p.Followed || !p.ReadingDone["a"] || !p.ReadingDone["removed"] || p.ReadingDone["b"] {
				t.Fatal("progress isolation failed")
			}
			bob, err := tx.Progress("bob", r.ID)
			if err != nil {
				return err
			}
			if bob.Followed || bob.ReadingDone["a"] || !bob.ReadingDone["b"] {
				t.Fatal("bob progress differs")
			}
			ids, err := tx.Followed("alice")
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(ids, []string{r.ID}) {
				t.Fatal("follow scope failed")
			}
			ids, err = tx.Followed("bob")
			if err != nil {
				return err
			}
			if len(ids) != 0 {
				t.Fatal("follow leaked")
			}
			facts, err := tx.Solved("alice")
			if err != nil {
				return err
			}
			if len(facts) != 2 {
				t.Fatal("kind-sensitive fact key lost")
			}
			facts, err = tx.Solved("bob")
			if err != nil {
				return err
			}
			if len(facts) != 1 {
				t.Fatal("facts leaked across users")
			}
			got.Nodes = got.Nodes[1:]
			return tx.PutRoadmap(got)
		}))
		check(t, store.Transact(ctx, func(tx outbound.LearningTx) error {
			p, err := tx.Progress("alice", r.ID)
			if err != nil {
				return err
			}
			if !p.ReadingDone["removed"] || !p.ReadingDone["a"] {
				t.Fatal("definition replacement removed marks")
			}
			return nil
		}))
	})

	t.Run("CallbackSQLErrorContextAndPanicRollback", func(t *testing.T) {
		store := fresh()
		sentinel := errors.New("callback refused")
		err := store.Transact(ctx, func(tx outbound.LearningTx) error {
			if err := tx.PutRoadmap(roadmap()); err != nil {
				return err
			}
			if err := tx.PutProgress("alice", "r", domain.Progress{Followed: true}); err != nil {
				return err
			}
			if err := tx.MarkSolved("alice", domain.Item{Kind: domain.Quiz, ID: "q"}); err != nil {
				return err
			}
			return sentinel
		})
		if !errors.Is(err, sentinel) {
			t.Fatalf("callback error lost: %v", err)
		}
		err = store.Transact(ctx, func(tx outbound.LearningTx) error {
			if err := tx.PutRoadmap(roadmap()); err != nil {
				return err
			}
			return tx.MarkSolved("alice", domain.Item{Kind: "invalid", ID: "q"})
		})
		if err == nil {
			t.Fatal("SQL constraint failure swallowed")
		}
		cancelled, stop := context.WithCancel(ctx)
		err = store.Transact(cancelled, func(tx outbound.LearningTx) error {
			if err := tx.PutRoadmap(roadmap()); err != nil {
				return err
			}
			stop()
			return nil
		})
		if err == nil {
			t.Fatal("context cancellation swallowed")
		}
		stop()
		func() {
			defer func() {
				if recover() != "panic-marker" {
					t.Error("callback panic not propagated")
				}
			}()
			_ = store.Transact(ctx, func(tx outbound.LearningTx) error {
				if err := tx.PutRoadmap(roadmap()); err != nil {
					return err
				}
				panic("panic-marker")
			})
		}()
		check(t, NewLearningRepository(other).Transact(ctx, func(tx outbound.LearningTx) error {
			_, err := tx.Roadmap("r")
			if !errors.Is(err, domain.ErrNotFound) {
				t.Fatal("rolled-back roadmap remained")
			}
			p, err := tx.Progress("alice", "r")
			if err != nil {
				return err
			}
			facts, err := tx.Solved("alice")
			if err != nil {
				return err
			}
			if p.Followed || len(facts) != 0 {
				t.Fatal("rolled-back personal data remained")
			}
			return nil
		}))
	})

	t.Run("ConcurrentProgressFactsAndAbsentCreate", func(t *testing.T) {
		store := fresh()
		second := NewLearningRepository(other)
		service := learning.NewService(store)
		actor := domain.Actor{UserID: "alice", Role: rbac.RoleUser}
		staff := domain.Actor{UserID: "author", Role: rbac.RoleModerator}
		def := dto.Definition{ID: "r", Title: "Roadmap", Track: contenttrack.DSA, Published: true, Nodes: []domain.Node{{ID: "a", Title: "A", Reading: "read"}, {ID: "b", Title: "B", Reading: "read"}}}
		var wg sync.WaitGroup
		errs := make(chan error, 40)
		var creates, conflicts atomic.Int32
		for i := range 8 {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				s := store
				if i%2 == 1 {
					s = second
				}
				err := learning.NewService(s).Create(ctx, staff, def)
				if err == nil {
					creates.Add(1)
				} else if errors.Is(err, domain.ErrConflict) {
					conflicts.Add(1)
				} else {
					errs <- err
				}
			}(i)
		}
		wg.Wait()
		if creates.Load() != 1 || conflicts.Load() != 7 {
			t.Fatalf("creates %d conflicts %d", creates.Load(), conflicts.Load())
		}
		for i := range 24 {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				s := store
				if i%2 == 1 {
					s = second
				}
				svc := learning.NewService(s)
				if err := svc.Follow(ctx, actor, "r", true, clockAt(time.Unix(123, 0))); err != nil {
					errs <- err
					return
				}
				node := "a"
				if i%2 == 1 {
					node = "b"
				}
				if err := svc.MarkReading(ctx, actor, "r", node, clockAt(time.Unix(123, 0))); err != nil {
					errs <- err
					return
				}
				if err := learning.NewPracticeProjection(s).ApplySolved(ctx, actor.UserID, domain.Item{Kind: domain.Problem, ID: fmt.Sprintf("item-%d", i%6)}); err != nil {
					errs <- err
				}
			}(i)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			check(t, err)
		}
		view, err := service.Read(ctx, actor, "r", clockAt(time.Unix(123, 0)))
		check(t, err)
		if !view.Followed || view.Completed != 2 || view.Next != nil {
			t.Fatal("lost concurrent follow/reading update")
		}
		check(t, store.Transact(ctx, func(tx outbound.LearningTx) error {
			facts, err := tx.Solved("alice")
			if err != nil {
				return err
			}
			if len(facts) != 6 {
				t.Fatal("lost distinct fact or inflated duplicate")
			}
			facts, err = tx.Solved("bob")
			if err != nil {
				return err
			}
			if len(facts) != 0 {
				t.Fatal("concurrent fact leaked")
			}
			return nil
		}))
	})

	t.Run("SnapshotAndSuccessorSeeCommittedDefinitionAndSharedFacts", func(t *testing.T) {
		store := fresh()
		check(t, store.Transact(ctx, func(tx outbound.LearningTx) error { return tx.PutRoadmap(roadmap()) }))
		// Pin separate pool to one backend so pg_stat_activity can prove it is waiting.
		other.SetMaxOpenConns(1)
		defer other.SetMaxOpenConns(8)
		var pid int
		check(t, other.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&pid))
		held := make(chan struct{})
		release := make(chan struct{})
		var releaseOnce sync.Once
		unlock := func() { releaseOnce.Do(func() { close(release) }) }
		defer unlock()
		firstDone := make(chan error, 1)
		secondDone := make(chan error, 1)
		go func() {
			firstDone <- store.Transact(ctx, func(tx outbound.LearningTx) error {
				before, err := tx.Roadmap("r")
				if err != nil {
					return err
				}
				close(held)
				<-release
				after, err := tx.Roadmap("r")
				if err != nil {
					return err
				}
				facts, err := tx.Solved("alice")
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(before, after) || len(facts) != 0 {
					return errors.New("transaction snapshot changed")
				}
				after.Title = "committed-before-successor"
				if err = tx.PutRoadmap(after); err != nil {
					return err
				}
				return tx.MarkSolved("alice", domain.Item{Kind: domain.Problem, ID: "shared"})
			})
		}()
		<-held
		go func() {
			secondDone <- NewLearningRepository(other).Transact(ctx, func(tx outbound.LearningTx) error {
				r, err := tx.Roadmap("r")
				if err != nil {
					return err
				}
				facts, err := tx.Solved("alice")
				if err != nil {
					return err
				}
				if r.Title != "committed-before-successor" || !facts[domain.Item{Kind: domain.Problem, ID: "shared"}] {
					return errors.New("successor read a pre-lock snapshot")
				}
				r.Nodes = r.Nodes[1:]
				if err = tx.PutRoadmap(r); err != nil {
					return err
				}
				return tx.MarkSolved("alice", domain.Item{Kind: domain.Quiz, ID: "shared"})
			})
		}()
		waitForAdvisoryLock(t, ctx, db, pid)
		unlock()
		check(t, <-firstDone)
		check(t, <-secondDone)
		check(t, store.Transact(ctx, func(tx outbound.LearningTx) error {
			r, err := tx.Roadmap("r")
			if err != nil {
				return err
			}
			facts, err := tx.Solved("alice")
			if err != nil {
				return err
			}
			if len(r.Nodes) != 1 || len(facts) != 2 {
				t.Fatal("definition/fact pair did not commit")
			}
			return nil
		}))
	})

	t.Run("CancellationWhileWaitingDoesNotRunCallback", func(t *testing.T) {
		store := fresh()
		other.SetMaxOpenConns(1)
		defer other.SetMaxOpenConns(8)
		var pid int
		check(t, other.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&pid))
		held := make(chan struct{})
		release := make(chan struct{})
		var releaseOnce sync.Once
		unlock := func() { releaseOnce.Do(func() { close(release) }) }
		defer unlock()
		done := make(chan error, 1)
		go func() {
			done <- store.Transact(ctx, func(tx outbound.LearningTx) error { close(held); <-release; return nil })
		}()
		<-held
		blocked, cancel := context.WithCancel(ctx)
		defer cancel()
		var ran atomic.Bool
		waiter := make(chan error, 1)
		go func() {
			waiter <- NewLearningRepository(other).Transact(blocked, func(tx outbound.LearningTx) error { ran.Store(true); return nil })
		}()
		waitForAdvisoryLock(t, ctx, db, pid)
		cancel()
		err := <-waiter
		unlock()
		check(t, <-done)
		if err == nil || ran.Load() {
			t.Fatal("cancelled lock wait ran callback or returned success")
		}
		check(t, NewLearningRepository(other).Transact(ctx, func(tx outbound.LearningTx) error {
			return tx.MarkSolved("alice", domain.Item{Kind: domain.Problem, ID: "after-cancel"})
		}))
	})
	t.Run("CatalogBytewiseCursorTrackAndPublication", func(t *testing.T) {
		store := fresh()
		check(t, store.Transact(ctx, func(tx outbound.LearningTx) error {
			for _, id := range []string{"z", "a", "Z", "A"} {
				r := roadmap()
				r.ID = id
				r.Published = id != "A"
				if id == "a" {
					r.Track = contenttrack.BeyondLeetcode
				}
				if err := tx.PutRoadmap(r); err != nil {
					return err
				}
			}
			first, err := tx.PublishedRoadmaps("", "", 2)
			if err != nil {
				return err
			}
			if len(first) != 2 || first[0].ID != "Z" || first[1].ID != "a" {
				t.Fatal("catalog order/publication differs from bytewise cursor")
			}
			next, err := tx.PublishedRoadmaps(first[1].ID, "", 2)
			if err != nil {
				return err
			}
			if len(next) != 1 || next[0].ID != "z" {
				t.Fatal("cursor omitted or repeated a record")
			}
			filtered, err := tx.PublishedRoadmaps("", contenttrack.DSA, 51)
			if err != nil {
				return err
			}
			if len(filtered) != 2 || filtered[0].ID != "Z" || filtered[1].ID != "z" {
				t.Fatal("catalog track filter leaked another track")
			}
			if _, err = tx.PublishedRoadmaps("", "", 52); !errors.Is(err, domain.ErrInvalid) {
				t.Fatal("unbounded catalog query accepted")
			}
			return nil
		}))
	})

	t.Run("EntitlementSampledAfterAdvisoryLockAcrossExpiry", func(t *testing.T) {
		for _, name := range []string{"Read", "ReadNode", "Continue", "Catalog", "MarkReading"} {
			t.Run(name, func(t *testing.T) {
				store := fresh()
				r := roadmap()
				r.Track = contenttrack.BeyondLeetcode
				check(t, store.Transact(ctx, func(tx outbound.LearningTx) error {
					if err := tx.PutRoadmap(r); err != nil {
						return err
					}
					return tx.PutProgress("alice", r.ID, domain.Progress{Followed: true})
				}))
				expiry := time.Unix(2000, 0)
				actor := domain.Actor{UserID: "alice", Role: rbac.RoleUser, PremiumUntil: expiry}
				var instant, clockCalls atomic.Int64
				instant.Store(expiry.Add(-time.Nanosecond).UnixNano())
				clock := func() time.Time { clockCalls.Add(1); return time.Unix(0, instant.Load()) }
				other.SetMaxOpenConns(1)
				defer other.SetMaxOpenConns(8)
				var pid int
				check(t, other.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&pid))
				holder, err := db.BeginTx(ctx, nil)
				check(t, err)
				defer holder.Rollback()
				_, err = holder.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, transactionLock)
				check(t, err)
				type outcome struct {
					value any
					err   error
				}
				done := make(chan outcome, 1)
				go func() {
					s := learning.NewService(NewLearningRepository(other))
					var v any
					var e error
					switch name {
					case "Read":
						v, e = s.Read(ctx, actor, r.ID, clock)
					case "ReadNode":
						v, e = s.ReadNode(ctx, actor, r.ID, "a", clock)
					case "Continue":
						v, e = s.Continue(ctx, actor, clock)
					case "Catalog":
						v, e = s.Catalog(ctx, actor, "", "", 20, clock)
					case "MarkReading":
						e = s.MarkReading(ctx, actor, r.ID, "a", clock)
					}
					done <- outcome{v, e}
				}()
				// PostgreSQL confirms the request is waiting on the actual owning
				// lock. Advance the trusted deterministic clock across exact expiry.
				waitForAdvisoryLock(t, ctx, db, pid)
				if clockCalls.Load() != 0 {
					t.Fatal("authorization time sampled before owning lock")
				}
				instant.Store(expiry.UnixNano())
				check(t, holder.Rollback())
				got := <-done
				if clockCalls.Load() == 0 {
					t.Fatal("authorization did not sample its trusted clock")
				}
				if name == "MarkReading" {
					if !errors.Is(got.err, domain.ErrForbidden) {
						t.Fatal("expired lock-wait reading mutation authorized")
					}
				} else {
					check(t, got.err)
				}
				locked := func(v dto.RoadmapView) {
					t.Helper()
					if v.Access != contenttrack.Teaser {
						t.Fatal("stale Full entitlement survived lock wait")
					}
					for _, n := range v.Nodes {
						if n.Content != nil || !n.Locked {
							t.Fatal("protected reading disclosed after expiry")
						}
					}
				}
				switch v := got.value.(type) {
				case dto.RoadmapView:
					locked(v)
				case dto.NodeView:
					if v.Content != nil || !v.Locked {
						t.Fatal("protected node disclosed after expiry")
					}
				case []dto.RoadmapView:
					if len(v) != 1 {
						t.Fatal("missing followed roadmap")
					}
					locked(v[0])
				case dto.CatalogPage:
					if len(v.Items) != 1 || v.Items[0].Access != contenttrack.Teaser {
						t.Fatal("catalog retained stale Full access")
					}
				}
				check(t, store.Transact(ctx, func(tx outbound.LearningTx) error {
					p, e := tx.Progress("alice", r.ID)
					if e == nil && p.ReadingDone["a"] {
						t.Fatal("expired request persisted reading progress")
					}
					return e
				}))
			})
		}
	})

	t.Run("RuntimeRoleRejectsSchemaHistoryAndEscalatedGrants", func(t *testing.T) {
		check(t, VerifyRuntimeRole(ctx, db))
		owner, e := sql.Open("pgx", fmt.Sprintf("host=127.0.0.1 port=%d user=postgres dbname=learning_persistence_test sslmode=disable connect_timeout=5", n))
		check(t, e)
		defer owner.Close()
		// This is the already-guarded disposable fixture administrator, never a
		// runtime credential or arbitrary configured database.
		t.Run("MinimalPracticeGrants", func(t *testing.T) {
			_, err := owner.ExecContext(ctx, "REVOKE DELETE ON learning_roadmaps,learning_progress,learning_solved_items FROM learning_fixture; REVOKE UPDATE ON learning_solved_items FROM learning_fixture")
			check(t, err)
			defer func() {
				_, err := owner.ExecContext(ctx, "GRANT DELETE ON learning_roadmaps,learning_progress,learning_solved_items TO learning_fixture; GRANT UPDATE ON learning_solved_items TO learning_fixture")
				check(t, err)
			}()
			check(t, VerifyRuntimeRole(ctx, db))
		})
		cases := []struct{ name, grant, revoke string }{
			{"missing-progress-update", "REVOKE UPDATE ON learning_progress FROM learning_fixture", "GRANT UPDATE ON learning_progress TO learning_fixture"},
			{"schema-create", "GRANT CREATE ON SCHEMA public TO learning_fixture", "REVOKE CREATE ON SCHEMA public FROM learning_fixture"},
			{"history-write", "GRANT INSERT ON public.goose_db_version TO learning_fixture", "REVOKE INSERT ON public.goose_db_version FROM learning_fixture"},
			{"history-column-write", "GRANT UPDATE (is_applied) ON public.goose_db_version TO learning_fixture", "REVOKE UPDATE (is_applied) ON public.goose_db_version FROM learning_fixture"},
			{"history-column-insert", "GRANT INSERT (version_id) ON public.goose_db_version TO learning_fixture", "REVOKE INSERT (version_id) ON public.goose_db_version FROM learning_fixture"},
			{"column-reference", "GRANT REFERENCES (id) ON public.learning_roadmaps TO learning_fixture", "REVOKE REFERENCES (id) ON public.learning_roadmaps FROM learning_fixture"},
			{"truncate", "GRANT TRUNCATE ON public.learning_roadmaps TO learning_fixture", "REVOKE TRUNCATE ON public.learning_roadmaps FROM learning_fixture"},
			{"owner-membership", "GRANT postgres TO learning_fixture", "REVOKE postgres FROM learning_fixture"},
			{"server-program-membership", "GRANT pg_execute_server_program TO learning_fixture", "REVOKE pg_execute_server_program FROM learning_fixture"},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				_, e := owner.ExecContext(ctx, c.grant)
				check(t, e)
				defer func() { _, e := owner.ExecContext(ctx, c.revoke); check(t, e) }()
				if VerifyRuntimeRole(ctx, db) == nil {
					t.Fatal("unsafe runtime role accepted")
				}
			})
			check(t, VerifyRuntimeRole(ctx, db))
		}
	})

	t.Run("ActualHTTPAuthoringLibraryAndContinueJourney", func(t *testing.T) {
		service := learning.NewService(fresh())
		actor := auth.Claims{UserID: "00000000-0000-4000-8000-000000000010", Role: rbac.RoleModerator}
		router := learninghttp.NewRouterWithMetrics(service, func(c *gin.Context) { auth.SetClaims(c, actor); c.Next() }, zap.NewNop(), nil)
		call := func(method, path string, body any, want int) map[string]json.RawMessage {
			t.Helper()
			var payload []byte
			if body != nil {
				var err error
				payload, err = json.Marshal(body)
				check(t, err)
			}
			req := httptest.NewRequest(method, path, bytes.NewReader(payload))
			req.Header.Set("Content-Type", "application/json")
			// These untrusted headers must never upgrade a public Guest read.
			req.Header.Set("X-Role", "admin")
			req.Header.Set("X-User-Premium-Until", "9999999999")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != want {
				t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, want, w.Body.String())
			}
			var envelope map[string]json.RawMessage
			check(t, json.Unmarshal(w.Body.Bytes(), &envelope))
			var data map[string]json.RawMessage
			if raw, ok := envelope["data"]; ok {
				check(t, json.Unmarshal(raw, &data))
			}
			return data
		}
		data := call("GET", "/api/v1/admin/learning/templates", nil, 200)
		var drafts []map[string]any
		check(t, json.Unmarshal(data["items"], &drafts))
		if len(drafts) != 3 || drafts[2]["id"] != "data-structures" {
			t.Fatal("missing authored templates")
		}
		dsa := drafts[0]
		call("POST", "/api/v1/admin/learning/roadmaps", dsa, 201)
		call("GET", "/api/v1/learning/roadmaps/dsa-foundations", nil, 404)
		dsa["published"] = true
		call("PUT", "/api/v1/admin/learning/roadmaps/dsa-foundations", dsa, 200)
		catalog := call("GET", "/api/v1/learning/roadmaps?track=dsa&limit=1", nil, 200)
		if bytes.Contains(catalog["items"], []byte(`"reading":`)) {
			t.Fatal("catalog leaked a reading body")
		}
		actor = auth.Claims{UserID: "00000000-0000-4000-8000-000000000020", Role: rbac.RoleUser}
		call("GET", "/api/v1/admin/learning/templates", nil, 403)
		call("PUT", "/api/v1/me/learning/roadmaps/dsa-foundations/follow", map[string]any{"followed": true}, 200)
		call("POST", "/api/v1/me/learning/roadmaps/dsa-foundations/nodes/arrays/reading", map[string]any{}, 200)
		continued := call("GET", "/api/v1/me/learning/continue", nil, 200)
		var followed []struct {
			Completed int `json:"completed"`
		}
		check(t, json.Unmarshal(continued["items"], &followed))
		if len(followed) != 1 || followed[0].Completed != 1 {
			t.Fatal("actual persisted reading progress missing")
		}
		actor = auth.Claims{UserID: "00000000-0000-4000-8000-000000000010", Role: rbac.RoleModerator}
		osDraft := drafts[1]
		osDraft["published"] = true
		call("POST", "/api/v1/admin/learning/roadmaps", osDraft, 201)
		teaser := call("GET", "/api/v1/learning/roadmaps/os-basics", nil, 200)
		if bytes.Contains(teaser["nodes"], []byte(`"content":`)) {
			t.Fatal("public spoof upgraded premium teaser")
		}
		actor = auth.Claims{UserID: "00000000-0000-4000-8000-000000000020", Role: rbac.RoleUser, PremiumUntil: time.Now().Add(time.Minute)}
		full := call("GET", "/api/v1/me/learning/roadmaps/os-basics", nil, 200)
		if !bytes.Contains(full["nodes"], []byte(`"reading":`)) {
			t.Fatal("verified premium read has no authored OS content")
		}
		actor.PremiumUntil = time.Now().Add(-time.Second)
		locked := call("GET", "/api/v1/me/learning/roadmaps/os-basics", nil, 200)
		if bytes.Contains(locked["nodes"], []byte(`"content":`)) {
			t.Fatal("expired account retained premium body")
		}
	})

}
func roadmap() domain.Roadmap {
	return domain.Roadmap{ID: "r", Title: "Roadmap", OwnerID: "staff", Track: contenttrack.DSA, Published: true, Nodes: []domain.Node{
		{ID: "b", Title: "B", Reading: "PRIVATE_B", Prerequisites: []string{"a"}, Practice: []domain.Item{{Kind: domain.Quiz, ID: "same"}}},
		{ID: "a", Title: "A", Reading: "PRIVATE_A", Practice: []domain.Item{{Kind: domain.Problem, ID: "same"}}, Resources: []domain.Resource{{Title: "external", URL: "https://example.org/guide"}}},
	}}
}
func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func waitForAdvisoryLock(t *testing.T, ctx context.Context, db *sql.DB, pid int) {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waiting bool
		check(t, db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND NOT granted)`, pid).Scan(&waiting))
		if waiting {
			return
		}
		select {
		case <-deadline.C:
			t.Fatal("successor did not wait for database advisory lock")
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
}

// clockAt is a deterministic trusted clock; sampling occurs inside the transaction.
func clockAt(at time.Time) func() time.Time { return func() time.Time { return at } }
