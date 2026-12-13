package postgres

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	authgrpc "go-judge-system/services/auth/internal/adapter/inbound/grpc"
	"go-judge-system/services/auth/internal/adapter/inbound/grpc/handler"
	uc "go-judge-system/services/auth/internal/application/usecase/directory"
	d "go-judge-system/services/auth/internal/domain/directory"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	gormpg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Real owning-PostgreSQL acceptance, never executed by ordinary unit tests.
// Every registered group must run without SKIP in one separately authorized
// existing-supervisor invocation. SQL clock control is test-only; no physical
// deadline or managed capacity evidence is inferred from these deterministic cases.
type directorySQLFixtureState struct {
	owner, app *gorm.DB
	store      *ModeratorDirectoryStore
	due        time.Time
}

func openDirectorySQLFixture(t *testing.T) *directorySQLFixtureState {
	t.Helper()
	if os.Getenv("AUTH_DIRECTORY_FIXTURE_ALLOW") != "1" {
		t.Skip("separate Auth directory candidate SQL authorization required")
	}
	ref := os.Getenv("AUTH_DIRECTORY_RESOURCE_AUTH_REF")
	source := os.Getenv("AUTH_DIRECTORY_TEST_SOURCE")
	_, sourceErr := hex.DecodeString(source)
	port, portErr := strconv.Atoi(os.Getenv("AUTH_DIRECTORY_TEST_PORT"))
	if runtime.GOOS != "linux" || runtime.Version() != "go1.25.8" || ref == "" || ref != os.Getenv("NOTIFICATION_RESOURCE_AUTH_REF") || sourceErr != nil || len(source) != 40 || portErr != nil || port < 1 || port > 65535 || os.Getenv("SLICE") != "auth-directory-candidate" {
		t.Fatal("invalid source-pinned owning fixture enrollment")
	}
	connect := func(user, password string) *gorm.DB {
		t.Helper()
		if _, err := hex.DecodeString(password); err != nil || len(password) < 32 {
			t.Fatal("invalid disposable credential")
		}
		g, err := gorm.Open(gormpg.Open(fmt.Sprintf("host=127.0.0.1 port=%d user=%s password=%s dbname=auth_db sslmode=disable connect_timeout=2", port, user, password)), &gorm.Config{Logger: logger.Discard})
		if err != nil {
			t.Fatal("owning connection failed")
		}
		pool, err := g.DB()
		if err != nil {
			t.Fatal(err)
		}
		pool.SetMaxOpenConns(2)
		pool.SetMaxIdleConns(2)
		t.Cleanup(func() {
			if err := pool.Close(); err != nil {
				t.Error("owning pool close failed")
			}
			if pool.Stats().OpenConnections != 0 {
				t.Error("owning pool connections remain")
			}
		})
		return g
	}
	f := &directorySQLFixtureState{owner: connect("postgres", os.Getenv("AUTH_DIRECTORY_TEST_OWNER_PASSWORD")), app: connect("auth_directory_fixture", os.Getenv("AUTH_DIRECTORY_TEST_PASSWORD")), due: time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)}
	var database, role, marker string
	var version int
	if err := f.app.Raw("SELECT current_database(),current_user,shobj_description((SELECT oid FROM pg_database WHERE datname=current_database()),'pg_database')").Row().Scan(&database, &role, &marker); err != nil || database != "auth_db" || role != "auth_directory_fixture" || marker != "AstraCode disposable Auth directory candidate:"+source {
		t.Fatal("foreign owning fixture or identity")
	}
	if err := f.app.Raw("SELECT version_id FROM goose_db_version WHERE is_applied ORDER BY id DESC LIMIT 1").Scan(&version).Error; err != nil || version != 3 {
		t.Fatal("candidate migration not enrolled")
	}
	f.store = f.newStore(t, 4, 1024)
	t.Log("Auth directory candidate: real SQL/transaction assertions; clock=fixture-controlled, not physical-deadline or managed readiness evidence")
	return f
}
func (f *directorySQLFixtureState) newStore(t *testing.T, daily, retained int) *ModeratorDirectoryStore {
	t.Helper()
	s, err := NewModeratorDirectoryStore(f.app, daily, retained)
	if err != nil {
		t.Fatal(err)
	}
	if s.nowExpr != "clock_timestamp()" || s.observedExpr != "statement_timestamp()" {
		t.Fatal("production clock defaults changed")
	}
	expr := "TIMESTAMPTZ '" + f.due.Add(time.Minute).Format(time.RFC3339Nano) + "'"
	s.nowExpr = expr
	s.observedExpr = expr
	return s
}
func (f *directorySQLFixtureState) seed(t *testing.T, n int) {
	t.Helper()
	if err := f.owner.Exec("TRUNCATE auth_moderator_snapshots,users").Error; err != nil {
		t.Fatal(err)
	}
	if err := f.owner.Exec(`INSERT INTO users(id,username,email,password,role,is_active,is_suspended) SELECT md5('directory-fixture:'||n)::uuid,'fixture_'||n,'fixture_'||n||'@example.invalid','unused','moderator',true,false FROM generate_series(1,?) n`, n).Error; err != nil {
		t.Fatal("synthetic source seed failed")
	}
	// Included admin plus excluded user/inactive/suspended/NULL cases.
	if n > 0 {
		if err := f.owner.Exec("UPDATE users SET role='admin' WHERE id=md5('directory-fixture:1')::uuid").Error; err != nil {
			t.Fatal(err)
		}
	}
	for i, fragment := range []string{"'user',true,false", "'admin',false,false", "'moderator',true,true", "'admin',NULL,false", "'moderator',true,NULL"} {
		q := fmt.Sprintf("INSERT INTO users(id,username,email,password,role,is_active,is_suspended) VALUES(md5('excluded:%d')::uuid,'excluded_%d','excluded_%d@example.invalid','unused',%s)", i, i, i, fragment)
		if err := f.owner.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
}
func (f *directorySQLFixtureState) binding() d.Binding {
	key := sha256.Sum256(make([]byte, 32))
	return d.Binding{Caller: "spiffe://astracode/service/notification", RequestID: uuid.New(), DueAt: f.due, PageSize: 100, SigningKeyID: hex.EncodeToString(key[:])}
}
func (f *directorySQLFixtureState) count(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var count int64
	if err := f.owner.Raw(query, args...).Scan(&count).Error; err != nil {
		t.Fatal("primary evidence query failed")
	}
	return count
}

func TestAuthDirectoryCandidateSQLPopulationBounds(t *testing.T) {
	f := openDirectorySQLFixture(t)
	t.Run("roleChangesAffectOnlyFreshSnapshots", func(t *testing.T) {
		f.seed(t, 1)
		ctx := context.Background()
		original := f.binding()
		before, err := f.store.Snapshot(ctx, original, true)
		if err != nil || len(before.Members) != 1 {
			t.Fatal("expected one eligible account before role changes", err)
		}

		formerModerator := before.Members[0]
		var newModerator uuid.UUID
		if err := f.owner.Raw("SELECT id FROM users WHERE role='user' AND is_active AND NOT is_suspended ORDER BY id LIMIT 1").Row().Scan(&newModerator); err != nil {
			t.Fatal("eligible promotion candidate missing from fixture", err)
		}
		if err := f.owner.Exec("UPDATE users SET role = CASE WHEN id = ? THEN 'user' ELSE 'moderator' END WHERE id IN (?,?)", formerModerator, formerModerator, newModerator).Error; err != nil {
			t.Fatal("synthetic role changes failed", err)
		}

		replayed, err := f.store.Snapshot(ctx, original, true)
		if err != nil || replayed.ID != before.ID || len(replayed.Members) != 1 || replayed.Members[0] != formerModerator {
			t.Fatal("role changes altered frozen membership", err)
		}
		fresh, err := f.store.Snapshot(ctx, f.binding(), true)
		if err != nil || fresh.ID == before.ID || len(fresh.Members) != 1 || fresh.Members[0] != newModerator {
			t.Fatal("fresh directory did not reflect the current roles", err)
		}
	})
	for _, tc := range []struct {
		size, count int
		ok          bool
	}{{1, 100, true}, {1, 101, false}, {50, 5000, true}, {50, 5001, false}, {0, 10000, true}} {
		t.Run(fmt.Sprintf("size%d_population%d", tc.size, tc.count), func(t *testing.T) {
			f.seed(t, tc.count)
			b := f.binding()
			b.PageSize = tc.size
			snapshot, err := f.store.Snapshot(context.Background(), b, true)
			if tc.ok {
				if err != nil || len(snapshot.Members) != tc.count {
					t.Fatal("eligible complete population differs", err)
				}
			} else {
				if !errors.Is(err, d.ErrCapacity) || f.count(t, "SELECT count(*) FROM auth_moderator_snapshots") != 0 {
					t.Fatal("oversized population committed", err)
				}
			}
		})
	}
	// Bypass the repository only to prove the candidate CHECK independently rejects
	// an oversized initial INSERT; this is not an immutable-UPDATE assertion.
	f.seed(t, 101)
	invalid := f.binding()
	if err := f.owner.Exec(`INSERT INTO auth_moderator_snapshots(request_id,snapshot_id,caller,due_at,page_size,signing_key_id,observed_at,expires_at,member_ids,recipient_count) VALUES(?,?,?,?,1,?,?,?,ARRAY(SELECT id FROM users WHERE is_active IS TRUE AND is_suspended IS FALSE AND role IN ('moderator','admin') ORDER BY id),101)`, invalid.RequestID, uuid.New(), invalid.Caller, invalid.DueAt, invalid.SigningKeyID, invalid.DueAt.Add(time.Minute), invalid.DueAt.Add(15*time.Minute)).Error; err == nil {
		t.Fatal("SQL accepted more than100pages")
	}
	if f.count(t, "SELECT count(*) FROM auth_moderator_snapshots") != 0 {
		t.Fatal("rejected insert persisted")
	}
	// The SQL constraint must independently reject100-page overflow, including NULLs.
	f.seed(t, 1)
	b := f.binding()
	snapshot, err := f.store.Snapshot(context.Background(), b, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"page_size=0", "member_ids=ARRAY[NULL::uuid]", "recipient_count=101,page_size=1"} {
		if err := f.owner.Exec("UPDATE auth_moderator_snapshots SET "+mutation+" WHERE snapshot_id=?", snapshot.ID).Error; err == nil {
			t.Fatal("invalid frozen evidence mutation accepted")
		}
	}
}

type directoryLostAckPool struct {
	gorm.ConnPool
	once *atomic.Bool
}
type directoryLostAckTx struct {
	*sql.Tx
	once *atomic.Bool
}

func (p *directoryLostAckPool) BeginTx(ctx context.Context, options *sql.TxOptions) (gorm.ConnPool, error) {
	tx, err := p.ConnPool.(interface {
		BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
	}).BeginTx(ctx, options)
	if err != nil {
		return nil, err
	}
	return &directoryLostAckTx{Tx: tx, once: p.once}, nil
}
func (t *directoryLostAckTx) Commit() error {
	if err := t.Tx.Commit(); err != nil {
		return err
	}
	if t.once.CompareAndSwap(false, true) {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func TestAuthDirectoryCandidateSQLConcurrentRecovery(t *testing.T) {
	f := openDirectorySQLFixture(t)
	f.seed(t, 101)
	b := f.binding()
	var wg sync.WaitGroup
	results := make(chan d.Snapshot, 8)
	failures := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := f.store.Snapshot(context.Background(), b, true)
			if err != nil {
				failures <- err
			} else {
				results <- s
			}
		}()
	}
	wg.Wait()
	close(results)
	close(failures)
	for err := range failures {
		t.Fatal("concurrent same-request call failed", err)
	}
	var id uuid.UUID
	for s := range results {
		if id == uuid.Nil {
			id = s.ID
		}
		if s.ID != id || len(s.Members) != 101 {
			t.Fatal("concurrent request created differing snapshots")
		}
	}
	if f.count(t, "SELECT count(*) FROM auth_moderator_snapshots") != 1 {
		t.Fatal("same request duplicated")
	}
	lost := new(atomic.Bool)
	copy := f.app.Session(&gorm.Session{NewDB: true, Context: context.Background()})
	copy.Statement.ConnPool = &directoryLostAckPool{ConnPool: f.app.Statement.ConnPool, once: lost}
	store, err := NewModeratorDirectoryStore(copy, 4, 1024)
	if err != nil {
		t.Fatal(err)
	}
	store.nowExpr = f.store.nowExpr
	store.observedExpr = f.store.observedExpr
	b.RequestID = uuid.New()
	if _, err := store.Snapshot(context.Background(), b, true); !errors.Is(err, d.ErrUnavailable) || !lost.Load() {
		t.Fatal("lost commit reply not exercised", err)
	}
	if f.count(t, "SELECT count(*) FROM auth_moderator_snapshots WHERE request_id=?", b.RequestID) != 1 {
		t.Fatal("actual primary commit missing")
	}
	if err := f.owner.Exec("UPDATE users SET is_suspended=true").Error; err != nil {
		t.Fatal(err)
	}
	app, err := uc.NewListDigestRecipients(f.store, func() time.Time { return f.due.Add(time.Minute) }, make([]byte, 32), 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := d.Request{RequestID: b.RequestID.String(), DueAt: b.DueAt}
	first, err := app.Execute(context.Background(), b.Caller, r)
	if err != nil {
		t.Fatal(err)
	}
	restarted, err := uc.NewListDigestRecipients(f.newStore(t, 4, 1024), func() time.Time { return f.due.Add(time.Minute) }, make([]byte, 32), 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	page, err := restarted.Execute(context.Background(), b.Caller, r)
	if err != nil || page.SnapshotID != first.SnapshotID || page.NextPageToken != first.NextPageToken || fmt.Sprint(page.UserIDs) != fmt.Sprint(first.UserIDs) {
		t.Fatal("primary recovery/restart changed immutable response")
	}
}

func TestAuthDirectoryCandidateSQLPrivilegeAndMinimization(t *testing.T) {
	f := openDirectorySQLFixture(t)
	f.seed(t, 2)
	b := f.binding()
	_, err := f.store.Snapshot(context.Background(), b, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"SELECT email FROM users",
		"SELECT premium_until FROM users",
		"SELECT id FROM membership_audit",
		"UPDATE auth_moderator_snapshots SET caller='other'",
		"DELETE FROM auth_moderator_snapshots",
		"TRUNCATE auth_moderator_snapshots",
		"SELECT auth_directory_minimize_expired(10)",
		"SET ROLE auth_directory_maintenance",
	} {
		if err := f.app.Exec(query).Error; err == nil {
			t.Fatal("private runtime privilege escaped")
		}
	}
	// Pin the forged setting and attempted call to the SAME runtime connection.
	forged := f.app.Begin()
	if forged.Error != nil {
		t.Fatal(forged.Error)
	}
	if err := forged.Exec("SELECT set_config('astracode.directory_maintenance','true',true)").Error; err != nil {
		forged.Rollback()
		t.Fatal(err)
	}
	if err := forged.Exec("SELECT auth_directory_minimize_expired(10)").Error; err == nil {
		forged.Rollback()
		t.Fatal("GUC granted maintenance authority")
	}
	forged.Rollback()
	// Only expired populations may be minimized; immutable request metadata survives.
	if err := f.owner.Exec("TRUNCATE auth_moderator_snapshots").Error; err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 1, 1, 2, 0, 0, 0, time.UTC)
	erasedSnapshotID := uuid.New()
	if err := f.owner.Exec(`INSERT INTO auth_moderator_snapshots(request_id,snapshot_id,caller,due_at,page_size,signing_key_id,observed_at,expires_at,member_ids,recipient_count) VALUES(?,?,?, ?,100,?, ?,?,ARRAY[md5('directory-fixture:1')::uuid],1)`, b.RequestID, erasedSnapshotID, b.Caller, old, b.SigningKeyID, old.Add(time.Minute), old.Add(15*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	maintenance := f.owner.Begin()
	if maintenance.Error != nil {
		t.Fatal(maintenance.Error)
	}
	if err := maintenance.Exec("SET LOCAL ROLE auth_directory_maintenance").Error; err != nil {
		maintenance.Rollback()
		t.Fatal(err)
	}
	var minimized int
	if err := maintenance.Raw("SELECT auth_directory_minimize_expired(1)").Scan(&minimized).Error; err != nil || minimized != 1 {
		maintenance.Rollback()
		t.Fatal("expired population not minimized")
	}
	if err := maintenance.Commit().Error; err != nil {
		t.Fatal("maintenance commit failed")
	}
	if f.count(t, "SELECT count(*) FROM auth_moderator_snapshots WHERE request_id=? AND cardinality(member_ids)=0 AND recipient_count=1 AND population_erased_at IS NOT NULL", b.RequestID) != 1 {
		t.Fatal("tombstone or count lost")
	}
	b.DueAt = old
	if _, err := f.store.Snapshot(context.Background(), b, true); !errors.Is(err, d.ErrBinding) {
		t.Fatal("expired identity reused", err)
	}
	// Regress the existing test-only SQL clock into the original recovery window.
	// Durable erasure must win over that clock for both initial and page recovery.
	f.store.nowExpr = "TIMESTAMPTZ '" + old.Add(time.Minute).Format(time.RFC3339Nano) + "'"
	for _, create := range []bool{false, true} {
		result, err := f.store.Snapshot(context.Background(), b, create)
		if !errors.Is(err, d.ErrBinding) || result.ID != uuid.Nil || result.Members != nil {
			t.Fatal("clock regression resurrected erased population", err)
		}
	}
	if f.count(t, "SELECT count(*) FROM auth_moderator_snapshots") != 1 || f.count(t, "SELECT count(*) FROM auth_moderator_snapshots WHERE request_id=? AND snapshot_id=? AND recipient_count=1 AND cardinality(member_ids)=0 AND population_erased_at IS NOT NULL", b.RequestID, erasedSnapshotID) != 1 {
		t.Fatal("erased identity replaced or repopulated")
	}
	// An intact, genuinely empty population remains authoritative and replayable.
	if err := f.owner.Exec("UPDATE users SET is_active=false").Error; err != nil {
		t.Fatal(err)
	}
	f.store.nowExpr = "TIMESTAMPTZ '" + f.due.Add(time.Minute).Format(time.RFC3339Nano) + "'"
	emptyBinding := f.binding()
	empty, err := f.store.Snapshot(context.Background(), emptyBinding, true)
	if err != nil || empty.ID == uuid.Nil || len(empty.Members) != 0 {
		t.Fatal("legitimate authoritative empty population rejected", err)
	}
	for _, create := range []bool{false, true} {
		replay, err := f.store.Snapshot(context.Background(), emptyBinding, create)
		if err != nil || replay.ID != empty.ID || len(replay.Members) != 0 || !replay.ObservedAt.Equal(empty.ObservedAt) {
			t.Fatal("authoritative empty snapshot changed on replay", err)
		}
	}
	if f.count(t, "SELECT count(*) FROM auth_moderator_snapshots WHERE request_id=? AND recipient_count=0 AND cardinality(member_ids)=0 AND population_erased_at IS NULL", emptyBinding.RequestID) != 1 {
		t.Fatal("empty population confused with erased evidence")
	}
}

func TestAuthDirectoryCandidateSQLExpiryCapacityAndSigning(t *testing.T) {
	f := openDirectorySQLFixture(t)
	f.seed(t, 2)
	s := f.newStore(t, 1, 1)
	b := f.binding()
	first, err := s.Snapshot(context.Background(), b, true)
	if err != nil {
		t.Fatal(err)
	}
	b.SigningKeyID = fmt.Sprintf("%064x", 1)
	if _, err := s.Snapshot(context.Background(), b, true); !errors.Is(err, d.ErrBinding) {
		t.Fatal("changed signing authority accepted")
	}
	b = f.binding()
	if _, err := s.Snapshot(context.Background(), b, true); !errors.Is(err, d.ErrCapacity) {
		t.Fatal("capacity exhaustion changed into empty population")
	}
	b.RequestID = first.Binding.RequestID
	s.nowExpr = "TIMESTAMPTZ '2026-12-09T02:15:00Z'"
	if _, err := s.Snapshot(context.Background(), b, true); !errors.Is(err, d.ErrBinding) {
		t.Fatal("exclusive expiry admitted replay")
	}
	if f.count(t, "SELECT count(*) FROM auth_moderator_snapshots") != 1 {
		t.Fatal("expiry recreated or deleted identity")
	}
}

func TestAuthDirectoryCandidateSQLCancellationAndCatalog(t *testing.T) {
	f := openDirectorySQLFixture(t)
	t.Run("postgresBackedPrivateMTLS", func(t *testing.T) {
		verifyDirectorySQLNative(t, f)
	})
	f.seed(t, 1)
	var tables []string
	if err := f.owner.Raw(`SELECT tablename FROM pg_tables
		WHERE schemaname='public' AND tablename<>'goose_db_version'
		ORDER BY tablename`).Scan(&tables).Error; err != nil {
		t.Fatal("owning catalog could not be read", err)
	}
	if !slices.Equal(tables, []string{"auth_moderator_snapshots", "membership_audit", "users"}) {
		t.Fatal("owning catalog differs")
	}
	var realNow time.Time
	if err := f.app.Raw("SELECT clock_timestamp()").Scan(&realNow).Error; err != nil || realNow.IsZero() {
		t.Fatal("real DB clock unavailable")
	}
	lock := f.owner.Begin()
	if lock.Error != nil {
		t.Fatal(lock.Error)
	}
	defer lock.Rollback()
	if err := lock.Exec("SELECT pg_advisory_xact_lock(795033,15)").Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := f.store.Snapshot(ctx, f.binding(), true); done <- err }()
	deadline := time.After(1500 * time.Millisecond)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	waiting := false
	for !waiting {
		select {
		case <-deadline:
			t.Fatal("query did not reach controlled lock")
		case <-tick.C:
			waiting = f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname='auth_db' AND usename='auth_directory_fixture' AND wait_event='advisory'") > 0
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("cancellation lost", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled query not drained")
	}
	if f.count(t, "SELECT count(*) FROM auth_moderator_snapshots") != 0 {
		t.Fatal("canceled request persisted")
	}
}

// This witness uses the fixture's controlled clock for the directory RPC and
// owning SQL. TLS trust and transport time are real, independent of that clock.
func verifyDirectorySQLNative(t *testing.T, f *directorySQLFixtureState) {
	t.Helper()
	f.seed(t, 2)
	identity := f.binding().Caller
	transport, clientConfig := directoryFixtureTLS(t, identity)
	signingKey := make([]byte, 32)
	start := func() (string, func()) {
		t.Helper()
		usecase, err := uc.NewListDigestRecipients(f.newStore(t, 4, 1024), func() time.Time { return f.due.Add(time.Minute) }, signingKey, 2, nil)
		if err != nil {
			t.Fatal(err)
		}
		directoryHandler, err := handler.NewModeratorDirectoryHandler(usecase, identity)
		if err != nil {
			t.Fatal(err)
		}
		// The real server reserves its own address. Select a loopback port for this
		// serial, isolated fixture without exposing a listener accessor in runtime.
		probe, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := probe.Addr().String()
		if err := probe.Close(); err != nil {
			t.Fatal(err)
		}
		server, err := authgrpc.NewPrivateServerWithObservability(addr, transport, nil, directoryHandler, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- server.Start() }()
		stop := sync.OnceFunc(func() {
			server.Stop()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(3 * time.Second):
				t.Error("private server did not stop")
			}
		})
		t.Cleanup(stop)
		select {
		case <-server.Ready():
		case <-time.After(time.Second):
			t.Fatal("private server did not become ready")
		}
		return addr, stop
	}
	call := func(addr, workload string, request *authv1.ListDigestRecipientsRequest) (*authv1.ListDigestRecipientsResponse, error) {
		t.Helper()
		connection, err := grpc.NewClient(addr, grpc.WithTransportCredentials(credentials.NewTLS(clientConfig(workload))))
		if err != nil {
			t.Fatal(err)
		}
		defer connection.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return authv1.NewModeratorDirectoryServiceClient(connection).ListDigestRecipients(ctx, request)
	}

	addr, stop := start()
	request := &authv1.ListDigestRecipientsRequest{RequestId: uuid.NewString(), DueAt: timestamppb.New(f.due), PageSize: 1}
	for _, tc := range []struct {
		identity string
		want     codes.Code
	}{{"spiffe://astracode/service/wrong", codes.PermissionDenied}, {"", codes.Unavailable}} {
		if _, err := call(addr, tc.identity, request); status.Code(err) != tc.want {
			t.Fatalf("unauthorized Directory RPC got %v, want %v", status.Code(err), tc.want)
		}
	}
	if f.count(t, "SELECT count(*) FROM auth_moderator_snapshots") != 0 {
		t.Fatal("an unauthorized request materialized evidence")
	}
	first, err := call(addr, identity, request)
	if err != nil || len(first.GetUserIds()) != 1 || first.GetNextPageToken() == "" {
		t.Fatalf("first owning Directory page unavailable: %v", err)
	}
	if err := f.owner.Exec("UPDATE users SET role='user' WHERE role IN ('moderator','admin')").Error; err != nil {
		t.Fatal("synthetic role change failed")
	}
	stop()
	addr, _ = start()
	replay, err := call(addr, identity, request)
	if err != nil || !proto.Equal(replay, first) {
		t.Fatalf("first page changed across restart and role changes: %v", err)
	}
	request.SnapshotId, request.PageToken = &first.SnapshotId, first.NextPageToken
	last, err := call(addr, identity, request)
	if err != nil || len(last.GetUserIds()) != 1 || last.GetUserIds()[0] <= first.GetUserIds()[0] ||
		last.GetSnapshotId() != first.GetSnapshotId() || !proto.Equal(last.GetObservedAt(), first.GetObservedAt()) ||
		!proto.Equal(last.GetExpiresAt(), first.GetExpiresAt()) || last.GetNextPageToken() != "" {
		t.Fatalf("owning snapshot continuation failed: %v", err)
	}
	fresh, err := call(addr, identity, &authv1.ListDigestRecipientsRequest{RequestId: uuid.NewString(), DueAt: request.DueAt, PageSize: 1})
	if err != nil || fresh.GetSnapshotId() == first.GetSnapshotId() || len(fresh.GetUserIds()) != 0 || fresh.GetNextPageToken() != "" {
		t.Fatalf("fresh complete Directory did not reflect role changes: %v", err)
	}
	if f.count(t, "SELECT count(*) FROM auth_moderator_snapshots") != 2 {
		t.Fatal("Directory replay created extra SQL evidence")
	}
}

func directoryFixtureTLS(t *testing.T, allowedIdentity string) (*tls.Config, func(string) *tls.Config) {
	t.Helper()
	now := time.Now()
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, public, key)
	if err != nil {
		t.Fatal(err)
	}
	root, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	issue := func(number int64, usage x509.ExtKeyUsage, identity string) tls.Certificate {
		t.Helper()
		public, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		leaf := &x509.Certificate{
			SerialNumber: big.NewInt(number), NotBefore: ca.NotBefore, NotAfter: ca.NotAfter,
			KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage},
		}
		if identity == "" {
			leaf.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
		} else {
			uri, err := url.Parse(identity)
			if err != nil {
				t.Fatal(err)
			}
			leaf.URIs = []*url.URL{uri}
		}
		der, err := x509.CreateCertificate(rand.Reader, leaf, root, public, key)
		if err != nil {
			t.Fatal(err)
		}
		return tls.Certificate{Certificate: [][]byte{der, caDER}, PrivateKey: private}
	}
	server := &tls.Config{
		MinVersion: tls.VersionTLS12, ClientAuth: tls.RequireAndVerifyClientCert,
		ClientCAs: roots, Certificates: []tls.Certificate{issue(2, x509.ExtKeyUsageServerAuth, "")},
	}
	return server, func(identity string) *tls.Config {
		cfg := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "127.0.0.1"}
		if identity != "" {
			serial := int64(3)
			if identity != allowedIdentity {
				serial = 4
			}
			cfg.Certificates = []tls.Certificate{issue(serial, x509.ExtKeyUsageClientAuth, identity)}
		}
		return cfg
	}
}
