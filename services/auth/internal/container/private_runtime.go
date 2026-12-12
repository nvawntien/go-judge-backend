package container

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"go-judge-system/pkg/schema"
	authgrpc "go-judge-system/services/auth/internal/adapter/inbound/grpc"
	"go-judge-system/services/auth/internal/adapter/inbound/grpc/handler"
	persistence "go-judge-system/services/auth/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/auth/internal/application/usecase/directory"
	"go-judge-system/services/auth/internal/application/usecase/recipient"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var errPrivateRuntime = errors.New("private Auth runtime configuration or dependency unavailable")

type privateConfig struct {
	address, databaseURL, directoryDatabaseURL, identity string
	directorySigningKey                                  []byte
	transport                                            *tls.Config
}

// Empty selection preserves the public Auth startup without reading private credentials.
func loadPrivateConfig(getenv func(string) string) (*privateConfig, error) {
	features := getenv("AUTH_PRIVATE_ENABLE_FEATURES")
	switch features {
	case "":
		return nil, nil
	case "email-recipient", "moderator-directory", "email-recipient,moderator-directory", "moderator-directory,email-recipient":
	default:
		return nil, errPrivateRuntime
	}
	c := &privateConfig{address: getenv("AUTH_PRIVATE_LISTEN_ADDRESS"), identity: getenv("AUTH_PRIVATE_NOTIFICATION_URI")}
	if features != "moderator-directory" {
		c.databaseURL = getenv("AUTH_PRIVATE_DATABASE_URL")
		if c.databaseURL == "" {
			return nil, errPrivateRuntime
		}
	}
	if features != "email-recipient" {
		c.directoryDatabaseURL = getenv("AUTH_PRIVATE_DIRECTORY_DATABASE_URL")
		if c.directoryDatabaseURL == "" {
			return nil, errPrivateRuntime
		}
		key, err := readDirectorySigningKey(getenv("AUTH_PRIVATE_DIRECTORY_SIGNING_KEY_FILE"))
		if err != nil {
			return nil, errPrivateRuntime
		}
		c.directorySigningKey = key
	}
	_, port, err := net.SplitHostPort(c.address)
	number, portErr := strconv.Atoi(port)
	if err != nil || portErr != nil || number < 1 || number > 65535 {
		return nil, errPrivateRuntime
	}
	uri, err := url.Parse(c.identity)
	if err != nil || uri.Scheme != "spiffe" || uri.Host == "" || uri.Path == "" || uri.User != nil || uri.Port() != "" || uri.RawQuery != "" || uri.Fragment != "" || len(c.identity) > 256 {
		return nil, errPrivateRuntime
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

func readDirectorySigningKey(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errPrivateRuntime
	}
	defer file.Close()
	const maxFileBytes = 128
	encoded, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil || len(encoded) > maxFileBytes {
		return nil, errPrivateRuntime
	}
	key, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil || len(key) != 32 {
		return nil, errPrivateRuntime
	}
	return key, nil
}

// NewPrivateRuntime owns a separate two-connection pool for each enabled method.
// SQL and configuration diagnostics stay inside this composition boundary.
func NewPrivateRuntime(ctx context.Context, publicDatabaseUser string, getenv func(string) string) (*authgrpc.PrivateServer, func(), error) {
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
	return composePrivateRuntime(ctx, c, publicDatabaseUser, schema.AuthVersion, openPrivatePool)
}

func composePrivateRuntime(
	ctx context.Context, c *privateConfig, publicDatabaseUser string, expectedVersion int,
	openPool func(context.Context, string, bool) (*sql.DB, error),
) (*authgrpc.PrivateServer, func(), error) {
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var pools []*sql.DB
	cleanup := func() {
		for _, db := range pools {
			_ = db.Close()
		}
	}
	fail := func() (*authgrpc.PrivateServer, func(), error) { cleanup(); return nil, nil, errPrivateRuntime }
	var email *handler.EmailRecipientHandler
	var emailUser string
	if c.databaseURL != "" {
		db, err := openPool(startup, c.databaseURL, false)
		if err != nil {
			return fail()
		}
		pools = append(pools, db)
		if verifyPrivateDatabase(startup, db, publicDatabaseUser, expectedVersion) != nil {
			return fail()
		}
		if c.directoryDatabaseURL != "" {
			if err := db.QueryRowContext(startup, "SELECT current_user").Scan(&emailUser); err != nil {
				return fail()
			}
		}
		email, err = newEmailRecipientHandler(db, c.identity)
		if err != nil {
			return fail()
		}
	}
	var moderators *handler.ModeratorDirectoryHandler
	if c.directoryDatabaseURL != "" {
		db, err := openPool(startup, c.directoryDatabaseURL, true)
		if err != nil {
			return fail()
		}
		pools = append(pools, db)
		if verifyDirectoryDatabase(startup, db, publicDatabaseUser, emailUser, expectedVersion) != nil {
			return fail()
		}
		moderators, err = newModeratorDirectoryHandler(db, c.identity, c.directorySigningKey)
		if err != nil {
			return fail()
		}
	}
	if startup.Err() != nil {
		return fail()
	}
	server, err := authgrpc.NewPrivateServer(c.address, c.transport, email, moderators)
	if err != nil {
		return fail()
	}
	if startup.Err() != nil {
		server.Stop()
		return fail()
	}
	return server, func() { server.Stop(); cleanup() }, nil
}

func openPrivatePool(ctx context.Context, databaseURL string, writeCapable bool) (*sql.DB, error) {
	connection, err := privateConnectionConfig(databaseURL, writeCapable)
	if err != nil {
		return nil, err
	}
	db := stdlib.OpenDB(*connection)
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(5 * time.Minute)
	if db.PingContext(ctx) != nil {
		_ = db.Close()
		return nil, errPrivateRuntime
	}
	return db, nil
}

func privateORM(db *sql.DB) (*gorm.DB, error) {
	return gorm.Open(postgres.New(postgres.Config{Conn: db}), &gorm.Config{DisableAutomaticPing: true, SkipDefaultTransaction: true, Logger: logger.Discard})
}

func newEmailRecipientHandler(db *sql.DB, identity string) (*handler.EmailRecipientHandler, error) {
	orm, err := privateORM(db)
	if err != nil {
		return nil, err
	}
	reader, err := persistence.NewEmailRecipientReader(orm)
	if err != nil {
		return nil, err
	}
	usecase, err := recipient.NewGetEmailRecipient(reader)
	if err != nil {
		return nil, err
	}
	return handler.NewEmailRecipientHandler(usecase, identity)
}

func newModeratorDirectoryHandler(db *sql.DB, identity string, signingKey []byte) (*handler.ModeratorDirectoryHandler, error) {
	orm, err := privateORM(db)
	if err != nil {
		return nil, err
	}
	const dailySnapshots, retainedSnapshots, concurrentRequests = 4, 1024, 2
	store, err := persistence.NewModeratorDirectoryStore(orm, dailySnapshots, retainedSnapshots)
	if err != nil {
		return nil, err
	}
	usecase, err := directory.NewListDigestRecipients(store, time.Now, signingKey, concurrentRequests, nil)
	if err != nil {
		return nil, err
	}
	return handler.NewModeratorDirectoryHandler(usecase, identity)
}

func verifyPrivateDatabase(ctx context.Context, db *sql.DB, publicUser string, expectedVersion int) error {
	if err := schema.VerifyVersion(ctx, db, "auth_db", expectedVersion); err != nil {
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

// The Directory role can read only eligibility columns and insert immutable
// snapshot evidence. Verify effective privileges, including inherited grants.
const directoryPrivilegesSQL = `
SELECT current_user = session_user
 AND NOT (rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb OR rolreplication)
 AND NOT pg_has_role(current_user, $1::text, 'MEMBER')
 AND NOT coalesce(pg_has_role(current_user, nullif($2::text, ''), 'MEMBER'), false)
 AND NOT coalesce(pg_has_role(nullif($2::name, ''::name), current_user, 'MEMBER'), false)
 AND NOT has_schema_privilege('public', 'CREATE')
 AND NOT row_security_active('public.users')
 AND NOT row_security_active('public.auth_moderator_snapshots')
 AND NOT EXISTS (
   SELECT 1 FROM pg_class WHERE oid IN ('public.users'::regclass, 'public.auth_moderator_snapshots'::regclass,
     'public.membership_audit'::regclass, 'public.goose_db_version'::regclass)
   AND pg_has_role(current_user, relowner, 'MEMBER')
 )
 AND has_column_privilege('public.users', 'id', 'SELECT')
 AND has_column_privilege('public.users', 'role', 'SELECT')
 AND has_column_privilege('public.users', 'is_active', 'SELECT')
 AND has_column_privilege('public.users', 'is_suspended', 'SELECT')
 AND NOT EXISTS (
   SELECT 1 FROM pg_attribute WHERE attrelid = 'public.users'::regclass AND attnum > 0 AND NOT attisdropped
   AND attname NOT IN ('id', 'role', 'is_active', 'is_suspended')
   AND has_column_privilege(attrelid, attnum, 'SELECT')
 )
 AND NOT has_any_column_privilege('public.users', 'SELECT WITH GRANT OPTION, INSERT, UPDATE, REFERENCES')
 AND NOT has_table_privilege('public.users', 'DELETE, TRUNCATE, TRIGGER')
 AND NOT has_any_column_privilege('public.membership_audit', 'SELECT, INSERT, UPDATE, REFERENCES')
 AND NOT has_table_privilege('public.membership_audit', 'DELETE, TRUNCATE, TRIGGER')
 AND has_table_privilege('public.auth_moderator_snapshots', 'SELECT')
 AND has_table_privilege('public.auth_moderator_snapshots', 'INSERT')
 AND NOT has_any_column_privilege('public.auth_moderator_snapshots', 'SELECT WITH GRANT OPTION, INSERT WITH GRANT OPTION, UPDATE, REFERENCES')
 AND NOT has_table_privilege('public.auth_moderator_snapshots', 'DELETE, TRUNCATE, TRIGGER')
 AND NOT has_function_privilege('public.auth_directory_minimize_expired(integer)', 'EXECUTE')
FROM pg_roles WHERE rolname = current_user`

func verifyDirectoryDatabase(ctx context.Context, db *sql.DB, publicUser, emailUser string, expectedVersion int) error {
	const directoryVersion = 3
	if expectedVersion < directoryVersion || schema.VerifyVersion(ctx, db, "auth_db", expectedVersion) != nil {
		return errPrivateRuntime
	}
	var allowed bool
	if err := db.QueryRowContext(ctx, directoryPrivilegesSQL, publicUser, emailUser).Scan(&allowed); err != nil || !allowed {
		return errPrivateRuntime
	}
	return nil
}

// Runtime controls apply to every physical connection, overriding DSN/role defaults.
func privateConnectionConfig(databaseURL string, writeCapable bool) (*pgx.ConnConfig, error) {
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
	if writeCapable {
		connection.RuntimeParams["default_transaction_read_only"] = "off"
		delete(connection.RuntimeParams, "role")
		delete(connection.RuntimeParams, "session_authorization")
	}
	return connection, nil
}
