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
	"go-judge-system/pkg/schema"
	authgrpc "go-judge-system/services/auth/internal/adapter/inbound/grpc"
	"go-judge-system/services/auth/internal/adapter/inbound/grpc/handler"
	persistence "go-judge-system/services/auth/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/auth/internal/application/usecase/recipient"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var errPrivateRuntime = errors.New("private Auth runtime configuration or dependency unavailable")

type privateConfig struct {
	address, databaseURL, identity string
	transport                      *tls.Config
}

// Empty selection preserves the public Auth startup without reading private
// credentials. Directory remains off until owning migration00003 is accepted.
func loadPrivateConfig(getenv func(string) string) (*privateConfig, error) {
	switch getenv("AUTH_PRIVATE_ENABLE_FEATURES") {
	case "":
		return nil, nil
	case "email-recipient":
	default:
		return nil, errPrivateRuntime
	}
	c := &privateConfig{address: getenv("AUTH_PRIVATE_LISTEN_ADDRESS"), databaseURL: getenv("AUTH_PRIVATE_DATABASE_URL"), identity: getenv("AUTH_PRIVATE_NOTIFICATION_URI")}
	_, port, err := net.SplitHostPort(c.address)
	number, portErr := strconv.Atoi(port)
	if err != nil || portErr != nil || number < 1 || number > 65535 || c.databaseURL == "" {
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

// NewPrivateRuntime owns a separate two-connection pool, never the public Auth
// pool. Raw SQL/configuration errors cannot escape this composition boundary.
// No DDL, workers, public registration or cross-service queries are performed.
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
	connection, err := privateConnectionConfig(c.databaseURL)
	if err != nil {
		return nil, nil, errPrivateRuntime
	}

	db := stdlib.OpenDB(*connection)
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(5 * time.Minute)
	cleanup := func() { _ = db.Close() }
	fail := func() (*authgrpc.PrivateServer, func(), error) { cleanup(); return nil, nil, errPrivateRuntime }
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if db.PingContext(startup) != nil || verifyPrivateDatabase(startup, db, publicDatabaseUser) != nil {
		return fail()
	}
	orm, err := gorm.Open(postgres.New(postgres.Config{Conn: db}), &gorm.Config{DisableAutomaticPing: true, SkipDefaultTransaction: true, Logger: logger.Discard})
	if err != nil {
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
	email, err := handler.NewEmailRecipientHandler(usecase, c.identity)
	if err != nil {
		return fail()
	}
	server, err := authgrpc.NewPrivateServer(c.address, c.transport, email, nil)
	if err != nil {
		return fail()
	}
	return server, func() { server.Stop(); cleanup() }, nil
}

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
