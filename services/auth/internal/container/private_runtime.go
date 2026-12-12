package container

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/schema"
	authgrpc "go-judge-system/services/auth/internal/adapter/inbound/grpc"
	"go-judge-system/services/auth/internal/adapter/inbound/grpc/handler"
	persistence "go-judge-system/services/auth/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/auth/internal/application/usecase/recipient"
	"go-judge-system/services/auth/internal/application/usecase/user"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var errPrivateRuntime = errors.New("private Auth runtime configuration or dependency unavailable")

type privateConfig struct {
	address, databaseURL, identity     string
	reviewDatabaseURL, problemIdentity string
	emailEnabled, reviewEnabled        bool
	transport                          *tls.Config
}

// Empty selection preserves the public Auth startup without reading private
// credentials. Directory remains off until owning migration00003 is accepted.
func loadPrivateConfig(getenv func(string) string) (*privateConfig, error) {
	c := &privateConfig{}
	switch getenv("AUTH_PRIVATE_ENABLE_FEATURES") {
	case "":
		return nil, nil
	case "email-recipient":
		c.emailEnabled = true
	case "review-account":
		c.reviewEnabled = true
	case "email-recipient,review-account":
		c.emailEnabled, c.reviewEnabled = true, true
	default:
		return nil, errPrivateRuntime
	}
	c.address = getenv("AUTH_PRIVATE_LISTEN_ADDRESS")
	_, port, err := net.SplitHostPort(c.address)
	number, portErr := strconv.Atoi(port)
	if err != nil || portErr != nil || number < 1 || number > 65535 {
		return nil, errPrivateRuntime
	}
	if c.emailEnabled {
		c.databaseURL, c.identity = getenv("AUTH_PRIVATE_DATABASE_URL"), getenv("AUTH_PRIVATE_NOTIFICATION_URI")
		if c.databaseURL == "" || !validPrivateIdentity(c.identity) {
			return nil, errPrivateRuntime
		}
	}
	if c.reviewEnabled {
		c.reviewDatabaseURL, c.problemIdentity = getenv("AUTH_PRIVATE_REVIEW_DATABASE_URL"), getenv("AUTH_PRIVATE_PROBLEM_URI")
		if c.reviewDatabaseURL == "" || !validPrivateIdentity(c.problemIdentity) {
			return nil, errPrivateRuntime
		}
	}
	if c.emailEnabled && c.reviewEnabled {
		email, err := privateConnectionConfig(c.databaseURL)
		if err != nil {
			return nil, errPrivateRuntime
		}
		review, err := privateConnectionConfig(c.reviewDatabaseURL)
		if err != nil || email.User == review.User {
			return nil, errPrivateRuntime
		}
	}
	pair, err := tls.LoadX509KeyPair(getenv("AUTH_PRIVATE_TLS_CERT_FILE"), getenv("AUTH_PRIVATE_TLS_KEY_FILE"))
	if err != nil {
		return nil, errPrivateRuntime
	}
	pem, err := os.ReadFile(getenv("AUTH_PRIVATE_CLIENT_CA_FILE"))
	if err != nil {
		return nil, errPrivateRuntime
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errPrivateRuntime
	}
	c.transport = &tls.Config{MinVersion: tls.VersionTLS12, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots, Certificates: []tls.Certificate{pair}}
	return c, nil
}

func validPrivateIdentity(identity string) bool {
	uri, err := url.Parse(identity)
	return err == nil && uri.Scheme == "spiffe" && uri.Host != "" && uri.Path != "" && uri.User == nil && uri.Port() == "" && uri.RawQuery == "" && uri.Fragment == "" && len(identity) <= 256
}

// NewPrivateRuntime owns separate two-connection pools for each selected feature,
// never the public Auth pool. No DDL or public registration is performed.
func NewPrivateRuntime(ctx context.Context, publicDatabaseUser string, getenv func(string) string) (*authgrpc.PrivateServer, func(), error) {
	return NewPrivateRuntimeWithObservability(ctx, publicDatabaseUser, getenv, nil, nil)
}

// NewPrivateRuntimeWithObservability injects the configured process logger and
// optional existing registry; disabled mode still reads no private credentials.
func NewPrivateRuntimeWithObservability(ctx context.Context, publicDatabaseUser string, getenv func(string) string, log *zap.Logger, registry *metrics.Registry) (*authgrpc.PrivateServer, func(), error) {

	c, err := loadPrivateConfig(getenv)
	if err != nil {
		return nil, nil, err
	}
	if c == nil {
		return nil, func() {}, nil
	}
	if publicDatabaseUser == "" {
		return nil, nil, errPrivateRuntime
	}
	var pools []*sql.DB
	cleanup := func() {
		for _, db := range pools {
			_ = db.Close()
		}
	}
	fail := func() (*authgrpc.PrivateServer, func(), error) { cleanup(); return nil, nil, errPrivateRuntime }
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	open := func(dsn string) (*sql.DB, *gorm.DB, error) {
		connection, err := privateConnectionConfig(dsn)
		if err != nil {
			return nil, nil, errPrivateRuntime
		}
		db := stdlib.OpenDB(*connection)
		db.SetMaxOpenConns(2)
		db.SetMaxIdleConns(2)
		db.SetConnMaxLifetime(5 * time.Minute)
		pools = append(pools, db)
		if db.PingContext(startup) != nil {
			return nil, nil, errPrivateRuntime
		}
		orm, err := gorm.Open(postgres.New(postgres.Config{Conn: db}), &gorm.Config{DisableAutomaticPing: true, SkipDefaultTransaction: true, Logger: logger.Discard})
		return db, orm, err
	}
	var email *handler.EmailRecipientHandler
	var review *handler.ReviewAccountHandler
	var emailRole string
	if c.emailEnabled {
		db, orm, err := open(c.databaseURL)
		if err != nil {
			return fail()
		}
		if verifyPrivateDatabase(startup, db, publicDatabaseUser) != nil {
			return fail()
		}
		if c.reviewEnabled && db.QueryRowContext(startup, "SELECT current_user").Scan(&emailRole) != nil {
			return fail()
		}
		reader, err := persistence.NewEmailRecipientReader(orm)
		if err != nil {
			return fail()
		}
		usecase, err := recipient.NewGetEmailRecipient(reader)
		if err != nil {
			return fail()
		}
		email, err = handler.NewEmailRecipientHandler(usecase, c.identity)
		if err != nil {
			return fail()
		}
	}
	if c.reviewEnabled {
		db, orm, err := open(c.reviewDatabaseURL)
		if err != nil {
			return fail()
		}
		if verifyReviewDatabase(startup, db, publicDatabaseUser, emailRole) != nil {
			return fail()
		}
		reader, err := persistence.NewCurrentAccountStateReader(orm)
		if err != nil {
			return fail()
		}
		review, err = handler.NewReviewAccountHandler(user.NewReviewAccountObservation(reader), c.problemIdentity)
		if err != nil {
			return fail()
		}
	}
	if startup.Err() != nil {
		return fail()
	}
	server, err := authgrpc.NewPrivateServerWithObservability(c.address, c.transport, email, nil, log, registry, review)
	if err != nil {
		return fail()
	}
	return server, func() { server.Stop(); cleanup() }, nil
}

// Review is a separate non-owning reader: effective inherited grants count too.
// No mailbox SELECT, writes, owner/elevated membership or database/schema CREATE.
func verifyReviewDatabase(ctx context.Context, db *sql.DB, publicUser, emailRole string) error {
	if schema.VerifyVersion(ctx, db, "auth_db", schema.AuthVersion) != nil {
		return errPrivateRuntime
	}
	var safe bool
	if err := db.QueryRowContext(ctx, reviewRoleQuery, publicUser, emailRole).Scan(&safe); err != nil || !safe {
		return errPrivateRuntime
	}
	if err := db.QueryRowContext(ctx, reviewGrantsQuery).Scan(&safe); err != nil || !safe {
		return errPrivateRuntime
	}
	rows, err := db.QueryContext(ctx, `SELECT id,is_active,is_suspended FROM public.users WHERE false`)
	if err != nil {
		return errPrivateRuntime
	}
	if rows.Close() != nil {
		return errPrivateRuntime
	}
	return nil
}

const reviewRoleQuery = `SELECT current_user = session_user
 AND NOT r.rolsuper AND NOT r.rolcreatedb AND NOT r.rolcreaterole AND NOT r.rolreplication AND NOT r.rolbypassrls
 AND NOT pg_has_role(current_user,$1,'MEMBER')
 AND NOT EXISTS(SELECT FROM pg_roles e WHERE e.rolname=$2 AND pg_has_role(current_user,e.oid,'MEMBER'))
 AND NOT has_database_privilege(current_user,current_database(),'CREATE,TEMP')
 AND NOT EXISTS(SELECT FROM pg_namespace n WHERE n.nspname NOT IN ('pg_catalog','information_schema') AND n.nspname NOT LIKE 'pg_toast%' AND n.nspname NOT LIKE 'pg_temp_%' AND has_schema_privilege(current_user,n.oid,'CREATE'))
 AND NOT pg_has_role(current_user,d.datdba,'MEMBER')
 AND NOT EXISTS(SELECT FROM pg_namespace n WHERE n.nspname NOT IN ('pg_catalog','information_schema') AND n.nspname NOT LIKE 'pg_%' AND pg_has_role(current_user,n.nspowner,'MEMBER'))
 AND NOT EXISTS(SELECT FROM pg_class c WHERE c.relnamespace='public'::regnamespace AND pg_has_role(current_user,c.relowner,'MEMBER'))
 AND NOT EXISTS(SELECT FROM pg_roles p WHERE pg_has_role(current_user,p.oid,'MEMBER') AND
 (p.rolsuper OR p.rolcreatedb OR p.rolcreaterole OR p.rolreplication OR p.rolbypassrls OR left(p.rolname,3)='pg_'))
 FROM pg_roles r CROSS JOIN pg_database d WHERE r.rolname=current_user AND d.datname=current_database()`

const reviewGrantsQuery = `SELECT
 has_column_privilege(current_user,'public.users','id','SELECT')
 AND has_column_privilege(current_user,'public.users','is_active','SELECT')
 AND has_column_privilege(current_user,'public.users','is_suspended','SELECT')
 AND has_table_privilege(current_user,'public.goose_db_version','SELECT')
 AND NOT EXISTS(SELECT FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname NOT IN ('pg_catalog','information_schema') AND n.nspname NOT LIKE 'pg_toast%'
 AND c.relkind IN ('r','p','v','m','f') AND
 (has_table_privilege(current_user,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
 OR has_any_column_privilege(current_user,c.oid,'INSERT,UPDATE,REFERENCES')
 OR (c.oid NOT IN ('public.users'::regclass,'public.goose_db_version'::regclass) AND
 (has_table_privilege(current_user,c.oid,'SELECT') OR has_any_column_privilege(current_user,c.oid,'SELECT')))))
 AND NOT EXISTS(SELECT FROM pg_attribute a WHERE a.attrelid='public.users'::regclass
 AND a.attnum>0 AND NOT a.attisdropped AND a.attname NOT IN ('id','is_active','is_suspended')
 AND has_column_privilege(current_user,a.attrelid,a.attnum,'SELECT'))
 AND NOT EXISTS(SELECT FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE c.relkind='S' AND n.nspname NOT IN ('pg_catalog','information_schema')
 AND has_sequence_privilege(current_user,c.oid,'SELECT,USAGE,UPDATE'))`

func verifyPrivateDatabase(ctx context.Context, db *sql.DB, publicUser string) error {
	if err := schema.VerifyVersion(ctx, db, "auth_db", schema.AuthVersion); err != nil {
		return errPrivateRuntime
	}
	var user string
	var super, bypass, publicMember bool
	if err := db.QueryRowContext(ctx, `SELECT current_user,rolsuper,rolbypassrls,pg_has_role(current_user,$1,'MEMBER') FROM pg_roles WHERE rolname=current_user`, publicUser).Scan(&user, &super, &bypass, &publicMember); err != nil || user == publicUser || super || bypass || publicMember {
		return errPrivateRuntime
	}
	// Require only the four existing columns consumed by the accepted reader.
	// A zero-row query checks grants/schema at startup without reading personal data.
	rows, err := db.QueryContext(ctx, `SELECT id,email,is_active,is_suspended FROM public.users WHERE false`)
	if err != nil {
		return errPrivateRuntime
	}
	return rows.Close()
}

// Runtime controls apply to every physical connection, overriding DSN/role defaults.
func privateConnectionConfig(databaseURL string) (*pgx.ConnConfig, error) {
	connection, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, errPrivateRuntime
	}
	connection.ConnectTimeout = 2 * time.Second
	// Disallow options=-c overrides of the owned session controls below.
	delete(connection.RuntimeParams, "options")
	connection.RuntimeParams["search_path"] = "pg_catalog,public"
	connection.RuntimeParams["statement_timeout"] = "2000"
	connection.RuntimeParams["lock_timeout"] = "1000"
	connection.RuntimeParams["default_transaction_read_only"] = "on"
	return connection, nil
}
