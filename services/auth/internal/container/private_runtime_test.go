package container

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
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
			err = verifyPrivateDatabase(context.Background(), db, "auth_runtime")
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
		cfg, err := privateConnectionConfig(dsn)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.RuntimeParams["search_path"] != "pg_catalog,public" || cfg.RuntimeParams["statement_timeout"] != "2000" || cfg.RuntimeParams["lock_timeout"] != "1000" || cfg.RuntimeParams["default_transaction_read_only"] != "on" || cfg.RuntimeParams["options"] != "" {
			t.Fatal("DSN overrode private session controls")
		}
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

func TestPrivateReviewOnlyConfigurationDoesNotReadEmail(t *testing.T) {
	env := privateEnvironment(t)
	env["AUTH_PRIVATE_ENABLE_FEATURES"] = "review-account"
	env["AUTH_PRIVATE_REVIEW_DATABASE_URL"] = "postgres://auth_review@localhost/auth_db"
	env["AUTH_PRIVATE_PROBLEM_URI"] = "spiffe://astracode/problem-service"
	get := func(k string) string {
		if k == "AUTH_PRIVATE_DATABASE_URL" || k == "AUTH_PRIVATE_NOTIFICATION_URI" {
			t.Fatalf("review-only read Email config %s", k)
		}
		return env[k]
	}
	c, err := loadPrivateConfig(get)
	if err != nil || c == nil || c.emailEnabled || !c.reviewEnabled || c.databaseURL != "" || c.identity != "" {
		t.Fatal("review-only selection failed")
	}
	for _, key := range []string{"AUTH_PRIVATE_REVIEW_DATABASE_URL", "AUTH_PRIVATE_PROBLEM_URI"} {
		if _, err := loadPrivateConfig(func(k string) string {
			if k == key {
				return ""
			}
			return get(k)
		}); err != errPrivateRuntime {
			t.Fatal("missing review config accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	server, cleanup, err := NewPrivateRuntime(ctx, "auth_runtime", get)
	if cleanup != nil {
		cleanup()
	}
	if server != nil || err != errPrivateRuntime {
		t.Fatal("canceled review startup accepted")
	}
}
func TestPrivateFeatureSelectionsRequireIndependentConfig(t *testing.T) {
	env := privateEnvironment(t)
	env["AUTH_PRIVATE_REVIEW_DATABASE_URL"] = "postgres://auth_review@localhost/auth_db"
	env["AUTH_PRIVATE_PROBLEM_URI"] = "spiffe://astracode/problem-service"
	for _, selection := range []string{"email-recipient", "review-account", "email-recipient,review-account"} {
		env["AUTH_PRIVATE_ENABLE_FEATURES"] = selection
		if _, err := loadPrivateConfig(func(k string) string { return env[k] }); err != nil {
			t.Fatalf("valid %s rejected", selection)
		}
	}
	for _, selection := range []string{"review-account,email-recipient", "review-account,review-account", "email-recipient,review-account,moderator-directory", "moderator-directory", "review-account,"} {
		env["AUTH_PRIVATE_ENABLE_FEATURES"] = selection
		if _, err := loadPrivateConfig(func(k string) string { return env[k] }); err != errPrivateRuntime {
			t.Fatal("unsupported feature combination accepted")
		}
	}
	env["AUTH_PRIVATE_ENABLE_FEATURES"] = "email-recipient,review-account"
	for _, key := range []string{"AUTH_PRIVATE_DATABASE_URL", "AUTH_PRIVATE_NOTIFICATION_URI", "AUTH_PRIVATE_REVIEW_DATABASE_URL", "AUTH_PRIVATE_PROBLEM_URI"} {
		if _, err := loadPrivateConfig(func(k string) string {
			if k == key {
				return ""
			}
			return env[k]
		}); err != errPrivateRuntime {
			t.Fatal("partial combined configuration accepted")
		}
	}
	for _, bad := range []string{env["AUTH_PRIVATE_DATABASE_URL"], "postgres://private@localhost/auth_db?search_path=other"} {
		if _, err := loadPrivateConfig(func(k string) string {
			if k == "AUTH_PRIVATE_REVIEW_DATABASE_URL" {
				return bad
			}
			return env[k]
		}); err != errPrivateRuntime {
			t.Fatal("duplicate pool roles accepted")
		}
	}
	for _, bad := range []string{"https://astracode/problem", "spiffe://astracode", "spiffe://user@astracode/problem", "spiffe://astracode:443/problem", "spiffe://astracode/problem?x=y"} {
		if _, err := loadPrivateConfig(func(k string) string {
			if k == "AUTH_PRIVATE_PROBLEM_URI" {
				return bad
			}
			return env[k]
		}); err != errPrivateRuntime {
			t.Fatal("bad Problem identity accepted")
		}
	}
	// Email-only must not consume credentials reserved for Review.
	env["AUTH_PRIVATE_ENABLE_FEATURES"] = "email-recipient"
	if _, err := loadPrivateConfig(func(k string) string {
		if k == "AUTH_PRIVATE_REVIEW_DATABASE_URL" || k == "AUTH_PRIVATE_PROBLEM_URI" {
			t.Fatalf("Email read Review config %s", k)
		}
		return env[k]
	}); err != nil {
		t.Fatal(err)
	}
}
func TestPrivateReviewDatabaseStartupChecks(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stage string
	}{
		{"valid independent reader", ""}, {"schema unavailable", "schema"}, {"unsafe effective role", "role"}, {"role query failure", "role-error"}, {"excess or missing effective grant", "grants"}, {"grant query failure", "grants-error"}, {"columns unavailable", "columns"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			schemaQuery := mock.ExpectQuery("SELECT current_database")
			if tc.stage == "schema" {
				schemaQuery.WillReturnError(errors.New("private diagnostic"))
			} else {
				schemaQuery.WillReturnRows(sqlmock.NewRows([]string{"database", "version", "applied"}).AddRow("auth_db", schema.AuthVersion, true))
				role := mock.ExpectQuery(regexp.QuoteMeta(reviewRoleQuery)).WithArgs("auth_runtime", "auth_notification")
				if tc.stage == "role-error" {
					role.WillReturnError(errors.New("private diagnostic"))
				} else {
					role.WillReturnRows(sqlmock.NewRows([]string{"safe"}).AddRow(tc.stage != "role"))
					if tc.stage != "role" {
						grants := mock.ExpectQuery(regexp.QuoteMeta(reviewGrantsQuery))
						if tc.stage == "grants-error" {
							grants.WillReturnError(errors.New("private diagnostic"))
						} else {
							grants.WillReturnRows(sqlmock.NewRows([]string{"safe"}).AddRow(tc.stage != "grants"))
							if tc.stage != "grants" {
								columns := mock.ExpectQuery(regexp.QuoteMeta("SELECT id,is_active,is_suspended FROM public.users WHERE false"))
								if tc.stage == "columns" {
									columns.WillReturnError(errors.New("private diagnostic"))
								} else {
									columns.WillReturnRows(sqlmock.NewRows([]string{"id", "is_active", "is_suspended"})).RowsWillBeClosed()
								}
							}
						}
					}
				}
			}
			err = verifyReviewDatabase(context.Background(), db, "auth_runtime", "auth_notification")
			if (tc.stage == "" && err != nil) || (tc.stage != "" && err != errPrivateRuntime) {
				t.Fatalf("unexpected result %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPrivateRuntimeObservabilityPreservesDisabledIsolation(t *testing.T) {
	server, close, err := NewPrivateRuntimeWithObservability(t.Context(), "", func(key string) string {
		if key != "AUTH_PRIVATE_ENABLE_FEATURES" {
			t.Fatal("disabled runtime read a private credential")
		}
		return ""
	}, nil, nil)
	if err != nil || server != nil || close == nil {
		t.Fatal("observer injection activated disabled runtime")
	}
	close()
}
