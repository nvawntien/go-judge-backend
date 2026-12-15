package container

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"go-judge-system/pkg/schema"
	submissiongrpc "go-judge-system/services/submission/internal/adapter/inbound/grpc"
	"go-judge-system/services/submission/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/submission/internal/application/usecase/revieweligibility"
)

var errReviewSolveRuntime = errors.New("private Submission review solve runtime unavailable")

type reviewSolveRuntime struct {
	server *submissiongrpc.ReviewSolveServer
	pool   *sql.DB
	socket net.Listener
}

// ConfigureReviewSolves binds only the dedicated private observation listener.
// The owning application starts it alongside its existing workers.
func (a *App) ConfigureReviewSolves(ctx context.Context, getenv func(string) string) error {
	switch getenv("SUBMISSION_PRIVATE_ENABLE_REVIEW_SOLVES") {
	case "", "false":
		return nil
	case "true":
	default:
		return errReviewSolveRuntime
	}
	if a.Config == nil || a.Config.Database.User == "" || a.registry == nil || a.Logger == nil || a.reviewSolves != nil {
		return errReviewSolveRuntime
	}
	address := getenv("SUBMISSION_PRIVATE_LISTEN_ADDRESS")
	_, port, err := net.SplitHostPort(address)
	number, portErr := strconv.Atoi(port)
	if err != nil || portErr != nil || number < 1 || number > 65535 || number == a.Config.Server.Port || number == a.Config.Metrics.Port {
		return errReviewSolveRuntime
	}
	pair, err := tls.LoadX509KeyPair(getenv("SUBMISSION_PRIVATE_TLS_CERT_FILE"), getenv("SUBMISSION_PRIVATE_TLS_KEY_FILE"))
	if err != nil {
		return errReviewSolveRuntime
	}
	pem, err := os.ReadFile(getenv("SUBMISSION_PRIVATE_CLIENT_CA_FILE"))
	if err != nil {
		return errReviewSolveRuntime
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return errReviewSolveRuntime
	}

	dsn := getenv("SUBMISSION_PRIVATE_REVIEW_DATABASE_URL")
	if dsn == "" {
		return errReviewSolveRuntime
	}
	conn, err := pgx.ParseConfig(dsn)
	if err != nil || conn.User == a.Config.Database.User || conn.Database != "submission_db" {
		return errReviewSolveRuntime
	}
	conn.ConnectTimeout = 2 * time.Second
	delete(conn.RuntimeParams, "options")
	conn.RuntimeParams["search_path"] = "pg_catalog,public"
	conn.RuntimeParams["default_transaction_read_only"] = "on"
	conn.RuntimeParams["statement_timeout"] = "2000"
	conn.RuntimeParams["lock_timeout"] = "2000"
	pool := stdlib.OpenDB(*conn)
	pool.SetMaxOpenConns(2)
	pool.SetMaxIdleConns(2)
	pool.SetConnMaxLifetime(5 * time.Minute)
	ready := false
	defer func() {
		if !ready {
			_ = pool.Close()
		}
	}()

	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := verifyReviewSolveDatabase(startup, pool, a.Config.Database.User); err != nil {
		return err
	}
	transport := &tls.Config{
		MinVersion: tls.VersionTLS12, ClientAuth: tls.RequireAndVerifyClientCert,
		ClientCAs: roots, Certificates: []tls.Certificate{pair},
	}
	service := revieweligibility.New(postgres.NewReviewSolveObserver(pool))
	server, err := submissiongrpc.NewReviewSolveServer(transport, service, getenv("SUBMISSION_PRIVATE_PROBLEM_URI"), a.Logger, a.registry)
	if err != nil || startup.Err() != nil {
		return errReviewSolveRuntime
	}
	socket, err := (&net.ListenConfig{}).Listen(startup, "tcp", address)
	if err != nil {
		return errReviewSolveRuntime
	}
	a.reviewSolves = &reviewSolveRuntime{server: server, pool: pool, socket: socket}
	ready = true
	return nil
}

func (r *reviewSolveRuntime) close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = r.socket.Close()
	return errors.Join(r.server.Stop(ctx), r.pool.Close())
}

func verifyReviewSolveDatabase(ctx context.Context, db *sql.DB, publicRole string) error {
	if schema.VerifyVersion(ctx, db, "submission_db", schema.SubmissionRuntimeVersion()) != nil {
		return errReviewSolveRuntime
	}
	var safe bool
	if err := db.QueryRowContext(ctx, reviewSolveRoleQuery, publicRole).Scan(&safe); err != nil || !safe {
		return errReviewSolveRuntime
	}
	if err := db.QueryRowContext(ctx, reviewSolveGrantsQuery).Scan(&safe); err != nil || !safe {
		return errReviewSolveRuntime
	}
	return nil
}

const reviewSolveRoleQuery = `SELECT current_user = session_user
 AND NOT r.rolsuper AND NOT r.rolcreatedb AND NOT r.rolcreaterole AND NOT r.rolreplication AND NOT r.rolbypassrls
 AND NOT pg_has_role(current_user,$1,'MEMBER')
 AND NOT has_database_privilege(current_user,current_database(),'CREATE,TEMP')
 AND has_schema_privilege(current_user,'public','USAGE')
 AND NOT EXISTS(SELECT FROM pg_namespace n WHERE n.nspname NOT IN ('pg_catalog','information_schema') AND n.nspname NOT LIKE 'pg_toast%' AND n.nspname NOT LIKE 'pg_temp_%' AND has_schema_privilege(current_user,n.oid,'CREATE'))
 AND NOT pg_has_role(current_user,d.datdba,'MEMBER')
 AND NOT EXISTS(SELECT FROM pg_namespace n WHERE n.nspname NOT IN ('pg_catalog','information_schema') AND n.nspname NOT LIKE 'pg_%' AND pg_has_role(current_user,n.nspowner,'MEMBER'))
 AND NOT EXISTS(SELECT FROM pg_class c WHERE c.relnamespace='public'::regnamespace AND pg_has_role(current_user,c.relowner,'MEMBER'))
 AND NOT EXISTS(SELECT FROM pg_roles p WHERE pg_has_role(current_user,p.oid,'MEMBER') AND
 (p.rolsuper OR p.rolcreatedb OR p.rolcreaterole OR p.rolreplication OR p.rolbypassrls OR left(p.rolname,3)='pg_'))
 FROM pg_roles r CROSS JOIN pg_database d WHERE r.rolname=current_user AND d.datname=current_database()`

const reviewSolveGrantsQuery = `SELECT
 has_column_privilege(current_user,'public.submissions','problem_id','SELECT')
 AND has_column_privilege(current_user,'public.submissions','user_id','SELECT')
 AND has_column_privilege(current_user,'public.submissions','status','SELECT')
 AND has_table_privilege(current_user,'public.goose_db_version','SELECT')
 AND NOT EXISTS(SELECT FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname NOT IN ('pg_catalog','information_schema') AND n.nspname NOT LIKE 'pg_toast%'
 AND c.relkind IN ('r','p','v','m','f') AND
 (has_table_privilege(current_user,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
 OR has_any_column_privilege(current_user,c.oid,'INSERT,UPDATE,REFERENCES')
 OR (c.oid NOT IN ('public.submissions'::regclass,'public.goose_db_version'::regclass) AND
 (has_table_privilege(current_user,c.oid,'SELECT') OR has_any_column_privilege(current_user,c.oid,'SELECT')))))
 AND NOT EXISTS(SELECT FROM pg_attribute a WHERE a.attrelid='public.submissions'::regclass
 AND a.attnum>0 AND NOT a.attisdropped AND a.attname NOT IN ('problem_id','user_id','status')
 AND has_column_privilege(current_user,a.attrelid,a.attnum,'SELECT'))
 AND NOT EXISTS(SELECT FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE c.relkind='S' AND n.nspname NOT IN ('pg_catalog','information_schema')
 AND has_sequence_privilege(current_user,c.oid,'SELECT,USAGE,UPDATE'))`
