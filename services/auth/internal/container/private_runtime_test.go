package container

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/pkg/schema"
)

func TestPrivateRuntimeDisabledNeedsNoCredentials(t *testing.T) {
	server, close, err := NewPrivateRuntime(context.Background(), "", func(key string) string {
		if key != "AUTH_PRIVATE_ENABLE_FEATURES" {
			t.Fatalf("disabled runtime read %s", key)
		}
		return ""
	})
	if err != nil || server != nil || close == nil {
		t.Fatalf("disabled runtime: %v", err)
	}
	close()
}

func privateEnvironment(t *testing.T) map[string]string {
	t.Helper()
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	pair := server.TLS.Certificates[0]
	key, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0600); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"AUTH_PRIVATE_ENABLE_FEATURES":  "email-recipient",
		"AUTH_PRIVATE_LISTEN_ADDRESS":   ":9092",
		"AUTH_PRIVATE_DATABASE_URL":     "postgres://private@localhost/auth_db",
		"AUTH_PRIVATE_NOTIFICATION_URI": "spiffe://astracode/notification-service",
		"AUTH_PRIVATE_TLS_CERT_FILE":    certPath, "AUTH_PRIVATE_TLS_KEY_FILE": keyPath, "AUTH_PRIVATE_CLIENT_CA_FILE": certPath,
	}
}
func TestPrivateRuntimeConfiguration(t *testing.T) {
	env := privateEnvironment(t)
	if _, err := loadPrivateConfig(func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}
	for key := range env {
		t.Run("missing-"+key, func(t *testing.T) {
			_, err := loadPrivateConfig(func(k string) string {
				if k == key {
					return ""
				}
				return env[k]
			})
			if key == "AUTH_PRIVATE_ENABLE_FEATURES" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, errPrivateRuntime) {
				t.Fatalf("missing config accepted: %v", err)
			}
		})
	}
	for _, tc := range []struct{ key, value string }{
		{"AUTH_PRIVATE_ENABLE_FEATURES", "email-recipient,moderator-directory"},
		{"AUTH_PRIVATE_ENABLE_FEATURES", "all"}, {"AUTH_PRIVATE_LISTEN_ADDRESS", ":0"}, {"AUTH_PRIVATE_LISTEN_ADDRESS", ":foo"},
		{"AUTH_PRIVATE_NOTIFICATION_URI", "spiffe://user@astracode/notification"},
		{"AUTH_PRIVATE_NOTIFICATION_URI", "spiffe://astracode"}, {"AUTH_PRIVATE_NOTIFICATION_URI", "http://astracode/notification"},
		{"AUTH_PRIVATE_TLS_CERT_FILE", "missing"}, {"AUTH_PRIVATE_TLS_KEY_FILE", "missing"}, {"AUTH_PRIVATE_CLIENT_CA_FILE", "missing"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			_, err := loadPrivateConfig(func(k string) string {
				if k == tc.key {
					return tc.value
				}
				return env[k]
			})
			if !errors.Is(err, errPrivateRuntime) {
				t.Fatal("bad config accepted")
			}
		})
	}
}

func TestPrivateDatabaseRequiresOwningSchemaAndSeparateRole(t *testing.T) {
	for _, tc := range []struct {
		name, user            string
		super, bypass, member bool
		version               int
		queryFail             bool
		wantErr               bool
	}{
		{name: "valid", user: "auth_notification", version: schema.AuthVersion},
		{name: "public-role", user: "auth_runtime", version: schema.AuthVersion, wantErr: true},
		{name: "superuser", user: "private", version: schema.AuthVersion, super: true, wantErr: true},
		{name: "bypass", user: "private", version: schema.AuthVersion, bypass: true, wantErr: true},
		{name: "public-member", user: "private", version: schema.AuthVersion, member: true, wantErr: true},
		{name: "wrong-schema", version: schema.AuthVersion + 1, wantErr: true},
		{name: "missing-grant", user: "auth_notification", version: schema.AuthVersion, queryFail: true, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectQuery("SELECT current_database").WillReturnRows(sqlmock.NewRows([]string{"database", "version", "applied"}).AddRow("auth_db", tc.version, true))
			if tc.version == schema.AuthVersion {
				mock.ExpectQuery("SELECT current_user,rolsuper").WithArgs("auth_runtime").WillReturnRows(sqlmock.NewRows([]string{"user", "super", "bypass", "member"}).AddRow(tc.user, tc.super, tc.bypass, tc.member))
				if tc.user != "auth_runtime" && !tc.super && !tc.bypass && !tc.member {
					expected := mock.ExpectQuery(regexp.QuoteMeta("SELECT id,email,is_active,is_suspended FROM public.users WHERE false"))
					if tc.queryFail {
						expected.WillReturnError(errors.New("private database diagnostic must not escape"))
					} else {
						expected.WillReturnRows(sqlmock.NewRows([]string{"id", "email", "is_active", "is_suspended"})).RowsWillBeClosed()
					}
				}
			}
			err = verifyPrivateDatabase(context.Background(), db, "auth_runtime", schema.AuthVersion)
			if (err != nil) != tc.wantErr {
				t.Fatalf("result: %v", err)
			}
			if err != nil && err != errPrivateRuntime {
				t.Fatal("raw private error escaped")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPrivateConnectionOverridesConflictingSessionDefaults(t *testing.T) {
	for _, dsn := range []string{
		"postgres://private@localhost/auth_db?search_path=attacker,public&statement_timeout=0&default_transaction_read_only=off",
		"host=localhost dbname=auth_db user=private search_path=other options='-c search_path=attacker -c statement_timeout=0'",
	} {
		cfg, err := privateConnectionConfig(dsn, false)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.RuntimeParams["search_path"] != "pg_catalog,public" || cfg.RuntimeParams["statement_timeout"] != "2000" || cfg.RuntimeParams["lock_timeout"] != "1000" || cfg.RuntimeParams["default_transaction_read_only"] != "on" || cfg.RuntimeParams["options"] != "" {
			t.Fatal("DSN overrode private session controls")
		}
	}
}

func TestPrivateRuntimeAuthFeatureSelection(t *testing.T) {
	const emailDSN = "AUTH_PRIVATE_DATABASE_URL"
	const directoryDSN = "AUTH_PRIVATE_DIRECTORY_DATABASE_URL"
	const signingKey = "AUTH_PRIVATE_DIRECTORY_SIGNING_KEY_FILE"
	env := privateEnvironment(t)
	env[directoryDSN] = "postgres://auth_directory@localhost/auth_db"
	path := filepath.Join(t.TempDir(), "directory.key")
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	env[signingKey] = path
	for _, tc := range []struct {
		selection        string
		email, directory bool
	}{
		{"email-recipient", true, false},
		{"moderator-directory", false, true},
		{"email-recipient,moderator-directory", true, true},
		{"moderator-directory,email-recipient", true, true},
	} {
		t.Run(tc.selection, func(t *testing.T) {
			env["AUTH_PRIVATE_ENABLE_FEATURES"] = tc.selection
			cfg, err := loadPrivateConfig(func(key string) string {
				if (key == emailDSN && !tc.email) || ((key == directoryDSN || key == signingKey) && !tc.directory) {
					t.Fatalf("unselected feature read %s", key)
				}
				return env[key]
			})
			if err != nil || (cfg.databaseURL != "") != tc.email ||
				(cfg.directoryDatabaseURL != "") != tc.directory || (len(cfg.directorySigningKey) == 32) != tc.directory {
				t.Fatalf("unexpected feature configuration: %v", err)
			}
		})
	}
	for _, invalid := range []string{"moderator-directory,moderator-directory", "email-recipient,email-recipient", "moderator-directory,other"} {
		env["AUTH_PRIVATE_ENABLE_FEATURES"] = invalid
		if _, err := loadPrivateConfig(func(key string) string { return env[key] }); err != errPrivateRuntime {
			t.Fatal("invalid feature list accepted")
		}
	}
	env["AUTH_PRIVATE_ENABLE_FEATURES"] = "moderator-directory"
	for _, key := range []string{directoryDSN, signingKey} {
		if _, err := loadPrivateConfig(func(candidate string) string {
			if candidate == key {
				return ""
			}
			return env[candidate]
		}); err != errPrivateRuntime {
			t.Fatalf("missing Directory dependency accepted: %s", key)
		}
	}
	for _, invalid := range []string{"invalid", base64.StdEncoding.EncodeToString(make([]byte, 31)), strings.Repeat("X", 129)} {
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadPrivateConfig(func(key string) string { return env[key] }); err != errPrivateRuntime {
			t.Fatal("invalid signing key accepted")
		}
	}
}

func TestDirectoryConnectionOverridesConflictingSessionDefaults(t *testing.T) {
	cfg, err := privateConnectionConfig("postgres://directory@localhost/auth_db?default_transaction_read_only=on&role=auth_owner&session_authorization=auth_owner&statement_timeout=0", true)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.User != "directory" || cfg.RuntimeParams["default_transaction_read_only"] != "off" ||
		cfg.RuntimeParams["role"] != "" || cfg.RuntimeParams["session_authorization"] != "" ||
		cfg.RuntimeParams["search_path"] != "pg_catalog,public" ||
		cfg.RuntimeParams["statement_timeout"] != "2000" || cfg.RuntimeParams["lock_timeout"] != "1000" {
		t.Fatal("Directory connection did not enforce dedicated identity and session controls")
	}
}

func TestPrivateDirectoryDatabaseReadiness(t *testing.T) {
	for _, tc := range []struct {
		name            string
		expectedVersion int
		actualVersion   int
		privileges      bool
		aclQueryFails   bool
	}{
		{name: "not promoted", expectedVersion: 2},
		{name: "wrong schema", expectedVersion: 3, actualVersion: 2},
		{name: "permission mismatch", expectedVersion: 3, actualVersion: 3},
		{name: "permission check unavailable", expectedVersion: 3, actualVersion: 3, aclQueryFails: true},
		{name: "eligible private role", expectedVersion: 3, actualVersion: 3, privileges: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if tc.expectedVersion >= 3 {
				mock.ExpectQuery("SELECT current_database").WillReturnRows(sqlmock.NewRows([]string{"database", "version", "applied"}).AddRow("auth_db", tc.actualVersion, true))
			}
			if tc.actualVersion == 3 {
				query := mock.ExpectQuery(regexp.QuoteMeta(directoryPrivilegesSQL)).WithArgs("auth_runtime", "auth_email")
				if tc.aclQueryFails {
					query.WillReturnError(errors.New("private SQL diagnostic"))
				} else {
					query.WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(tc.privileges))
				}
			}
			err = verifyDirectoryDatabase(context.Background(), db, "auth_runtime", "auth_email", tc.expectedVersion)
			if (tc.privileges && err != nil) || (!tc.privileges && err != errPrivateRuntime) {
				t.Fatalf("unexpected readiness outcome: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPrivateRuntimeClosesOwnedPools(t *testing.T) {
	for _, tc := range []struct {
		name           string
		directoryFails bool
		listenerFails  bool
	}{{name: "normal stop"}, {name: "second pool fails", directoryFails: true}, {name: "listener bind fails", listenerFails: true}} {
		t.Run(tc.name, func(t *testing.T) {
			env := privateEnvironment(t)
			cfg, err := loadPrivateConfig(func(k string) string { return env[k] })
			if err != nil {
				t.Fatal(err)
			}
			cfg.directoryDatabaseURL = "directory-pool"
			cfg.directorySigningKey = make([]byte, 32)
			cfg.address = "127.0.0.1:0"
			if tc.listenerFails {
				listener, err := net.Listen("tcp", cfg.address)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = listener.Close() })
				cfg.address = listener.Addr().String()
			}
			email, emailMock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = email.Close() })
			emailMock.ExpectQuery("SELECT current_database").WillReturnRows(sqlmock.NewRows([]string{"db", "version", "applied"}).AddRow("auth_db", 3, true))
			emailMock.ExpectQuery("SELECT current_user,rolsuper").WithArgs("auth_runtime").WillReturnRows(sqlmock.NewRows([]string{"user", "super", "bypass", "member"}).AddRow("auth_email", false, false, false))
			emailMock.ExpectQuery("SELECT id,email,is_active,is_suspended").WillReturnRows(sqlmock.NewRows([]string{"id", "email", "is_active", "is_suspended"})).RowsWillBeClosed()
			emailMock.ExpectQuery("^SELECT current_user$").WillReturnRows(sqlmock.NewRows([]string{"user"}).AddRow("auth_email"))
			emailMock.ExpectClose()

			var directory *sql.DB
			var dirMock sqlmock.Sqlmock
			if !tc.directoryFails {
				directory, dirMock, err = sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = directory.Close() })
				dirMock.ExpectQuery("SELECT current_database").WillReturnRows(sqlmock.NewRows([]string{"db", "version", "applied"}).AddRow("auth_db", 3, true))
				dirMock.ExpectQuery(regexp.QuoteMeta(directoryPrivilegesSQL)).WithArgs("auth_runtime", "auth_email").WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(true))
				dirMock.ExpectClose()
			}

			server, stop, err := composePrivateRuntime(context.Background(), cfg, "auth_runtime", 3, func(_ context.Context, dsn string, writable bool) (*sql.DB, error) {
				switch dsn {
				case cfg.databaseURL:
					if writable {
						t.Fatal("Email pool should be read-only")
					}
					return email, nil
				case cfg.directoryDatabaseURL:
					if !writable {
						t.Fatal("Directory pool should allow writes")
					}
					if tc.directoryFails {
						return nil, errors.New("simulated connection failure")
					}
					return directory, nil
				default:
					t.Fatal("unexpected pool URL")
					return nil, errPrivateRuntime
				}
			})
			if tc.directoryFails || tc.listenerFails {
				if err != errPrivateRuntime || server != nil || stop != nil {
					t.Fatal("partial startup returned an active runtime")
				}
			} else {
				if err != nil || server == nil || stop == nil {
					t.Fatalf("failed to compose both handlers: %v", err)
				}
				stop()
			}
			if err := emailMock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
			if directory != nil {
				if err := dirMock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestPrivateRuntimeCanceledStartupFailsWithoutServing(t *testing.T) {
	env := privateEnvironment(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	server, cleanup, err := NewPrivateRuntime(ctx, "auth_runtime", func(k string) string { return env[k] })
	if cleanup != nil {
		defer cleanup()
	}
	if server != nil || err != errPrivateRuntime {
		t.Fatalf("canceled startup accepted: %v", err)
	}
}
