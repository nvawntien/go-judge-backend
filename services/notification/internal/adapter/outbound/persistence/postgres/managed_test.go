package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"reflect"
	"testing"
)

func TestManagedRuntimeTransport(t *testing.T) {
	for _, test := range []struct {
		dsn   string
		valid bool
	}{
		{"host=127.0.0.1 user=notification_app dbname=notification_db sslmode=disable", true},
		{"host=other.invalid user=notification_app dbname=notification_db sslmode=disable", false},
		{"host=postgres.astracode-app.svc user=notification_service dbname=notification_db sslmode=verify-full", true},
		{"host=postgres.astracode-app.svc user=notification_service dbname=notification_db sslmode=require", false},
		{"host=postgres.astracode-app.svc user=notification_service dbname=notification_db sslmode=verify-ca", false},
		{"host=postgres.astracode-app.svc user=notification_service dbname=notification_db sslmode=prefer", false},
		{"host=postgres.astracode-app.svc user=notification_owner dbname=notification_db sslmode=verify-full", false},
		{"host=other.invalid user=notification_service dbname=notification_db sslmode=verify-full", false},
		{"host=postgres.astracode-app.svc user=notification_service dbname=auth_db sslmode=verify-full", false},
		{"host=postgres.astracode-app.svc port=5444 user=notification_service dbname=notification_db sslmode=verify-full", false},
	} {
		cfg, err := pgxpool.ParseConfig(test.dsn)
		if err != nil {
			t.Fatal(err)
		}
		if (validateRuntimeConfig(cfg) == nil) != test.valid {
			t.Fatalf("wrong validation outcome for %s", test.dsn)
		}
	}
}

type schemaRow struct {
	values []any
	err    error
}

func (r schemaRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	for i, v := range r.values {
		reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(v))
	}
	return nil
}

type schemaFake struct {
	rows    []schemaRow
	queries []string
}

func (s *schemaFake) QueryRow(_ context.Context, q string, _ ...any) pgx.Row {
	s.queries = append(s.queries, q)
	r := s.rows[0]
	s.rows = s.rows[1:]
	return r
}
func TestManagedRuntimeRolePolicy(t *testing.T) {
	for _, name := range []string{"valid", "foreign_db", "wrong_version", "owner", "excess_privilege", "extra_membership", "unavailable_membership", "local_fixture"} {
		t.Run(name, func(t *testing.T) {
			db, role, version := "notification_db", "notification_service", SchemaVersion
			safe, membership := true, true
			var queryErr error
			switch name {
			case "foreign_db":
				db = "auth_db"
			case "wrong_version":
				version = 1
			case "owner":
				role = "notification_owner"
			case "excess_privilege":
				safe = false
			case "extra_membership":
				membership = false
			case "unavailable_membership":
				queryErr = errors.New("unavailable")
			case "local_fixture":
				role = "notification_app"
			}
			fake := &schemaFake{rows: []schemaRow{{values: []any{db, role, version, true}}, {values: []any{safe}}, {values: []any{true}}, {values: []any{true}}, {values: []any{membership}, err: queryErr}}}
			err := verifySchema(context.Background(), fake)
			if (err == nil) != (name == "valid" || name == "local_fixture") {
				t.Fatalf("unexpected role result %v", err)
			}
			if name == "local_fixture" && len(fake.queries) != 4 {
				t.Fatal("legacy local role verification changed")
			}
		})
	}
}

func TestEffectTargetGuardStartupPolicy(t *testing.T) {
	for _, role := range []string{"notification_app", "notification_service"} {
		for _, test := range []struct {
			name     string
			version  int
			private  bool
			queryErr error
			valid    bool
		}{
			{"current_schema_private", SchemaVersion, true, nil, true},
			{"schema2_rejected", 2, true, nil, false},
			{"schema3_rejected", 3, true, nil, false},
			{"future_schema_rejected", SchemaVersion + 1, true, nil, false},
			{"unsafe_guard", SchemaVersion, false, nil, false},
			{"unavailable_guard_evidence", SchemaVersion, true, errors.New("catalog unavailable"), false},
		} {
			t.Run(role+"/"+test.name, func(t *testing.T) {
				fake := &schemaFake{rows: []schemaRow{
					{values: []any{"notification_db", role, test.version, true}},
					{values: []any{true}},
					{values: []any{test.private}, err: test.queryErr},
					{values: []any{true}},
					{values: []any{true}},
				}}
				err := verifySchema(context.Background(), fake)
				if (err == nil) != test.valid {
					t.Fatalf("unexpected guard policy result: %v", err)
				}
				var unavailable schemaEvidenceUnavailable
				if test.version == SchemaVersion && errors.As(err, &unavailable) != (test.queryErr != nil) {
					t.Fatalf("wrong evidence error: %v", err)
				}
			})
		}
	}
}

// Reuses the owning fixture; ordinary unit runs never start PostgreSQL.
func TestEffectTargetGuardStartupACL(t *testing.T) {
	ctx, pool := invariantPool(t, true)
	expected := SchemaVersion
	if os.Getenv("NOTIFICATION_EFFECT_TARGET_CANDIDATE_ALLOW") == "1" {
		expected = 3 // The frozen effect-target selector installs only the original repair prefix.
	}
	for _, test := range []struct{ name, change string }{
		{"private_guard", ""},
		{"public_select", "GRANT SELECT ON notification_effect_target_guards TO PUBLIC"},
		{"runtime_select", "GRANT SELECT ON notification_effect_target_guards TO notification_app"},
		{"runtime_insert", "GRANT INSERT ON notification_effect_target_guards TO notification_app"},
		{"runtime_truncate", "GRANT TRUNCATE ON notification_effect_target_guards TO notification_app"},
		{"runtime_trigger", "GRANT TRIGGER ON notification_effect_target_guards TO notification_app"},
		{"group_select", "GRANT SELECT ON notification_effect_target_guards TO notification_guard_test"},
		{"runtime_column_select", "GRANT SELECT(target_id) ON notification_effect_target_guards TO notification_app"},
		{"runtime_column_update", "GRANT UPDATE(changed) ON notification_effect_target_guards TO notification_app"},
		{"public_column_insert", "GRANT INSERT(target_id) ON notification_effect_target_guards TO PUBLIC"},
		{"public_execute", "GRANT EXECUTE ON FUNCTION notification_serialize_effect_targets() TO PUBLIC"},
		{"runtime_execute", "GRANT EXECUTE ON FUNCTION notification_serialize_effect_targets() TO notification_app"},
		{"group_execute", "GRANT EXECUTE ON FUNCTION notification_serialize_effect_targets() TO notification_guard_test"},
		{"member_read_all", "GRANT pg_read_all_data TO notification_app"},
		{"owner_mismatch", "ALTER FUNCTION notification_serialize_effect_targets() OWNER TO notification_app"},
		{"invoker_helper", "ALTER FUNCTION notification_serialize_effect_targets() SECURITY INVOKER"},
		{"untrusted_path", "ALTER FUNCTION notification_serialize_effect_targets() SET search_path=public,pg_catalog,pg_temp"},
		{"missing_path", "ALTER FUNCTION notification_serialize_effect_targets() RESET search_path"},
	} {
		t.Run(test.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if _, err = tx.Exec(ctx, `CREATE ROLE notification_guard_test NOLOGIN; GRANT notification_guard_test TO notification_app`); err != nil {
				t.Fatal(err)
			}
			if test.change != "" {
				if _, err = tx.Exec(ctx, test.change); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = tx.Exec(ctx, `SET LOCAL ROLE notification_app`); err != nil {
				t.Fatal(err)
			}
			err = verifySchemaVersion(ctx, tx, expected)
			var unavailable schemaEvidenceUnavailable
			if errors.As(err, &unavailable) {
				t.Fatalf("catalog failure is not ACL rejection: %v", err)
			}
			if test.change == "" {
				if err != nil {
					t.Fatalf("private guard rejected: %v", err)
				}
			} else if err == nil || err.Error() != "Notification effect target guard is not owner-private" {
				t.Fatalf("expected specific guard ACL rejection: %v", err)
			}
		})
	}
}

func TestCoordinationStartupPolicy(t *testing.T) {
	for _, tc := range []struct {
		name string
		safe bool
		err  error
	}{
		{name: "scoped_privileges", safe: true},
		{name: "unsafe_privileges"},
		{name: "unavailable_evidence", err: errors.New("catalog unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &schemaFake{rows: []schemaRow{
				{values: []any{"notification_db", "notification_app", SchemaVersion, true}},
				{values: []any{true}},
				{values: []any{true}},
				{values: []any{tc.safe}, err: tc.err},
			}}
			err := verifySchema(context.Background(), fake)
			if (err == nil) != tc.safe {
				t.Fatalf("Coordination privilege check returned %v", err)
			}
			if tc.err != nil && !errors.Is(err, tc.err) {
				t.Fatalf("Coordination evidence error was lost: %v", err)
			}
		})
	}
}
