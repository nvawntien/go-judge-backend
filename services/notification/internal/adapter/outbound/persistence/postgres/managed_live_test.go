package postgres

import (
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"testing"
)

// Separately authorized owning fixture only; this test does not connect to a managed environment.
func TestManagedRuntimeRoleSQL(t *testing.T) {
	if testing.Short() {
		t.Skip("separate owning fixture window required")
	}
	ctx, pool := invariantPool(t, true)
	// Model the owning migrator's object identity; astra_control remains protected bootstrap-owned.
	_, err := pool.Exec(ctx, `DO $$ DECLARE item record; BEGIN
 FOR item IN SELECT oid::regclass AS name FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind='r' LOOP EXECUTE format('ALTER TABLE %s OWNER TO notification_owner',item.name); END LOOP;
 FOR item IN SELECT oid::regprocedure AS name FROM pg_proc WHERE pronamespace='public'::regnamespace LOOP EXECUTE format('ALTER FUNCTION %s OWNER TO notification_owner',item.name); END LOOP;
 END $$;`)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, change string
		valid        bool
	}{
		{"reviewed_grants", "", true},
		{"missing_connect", "REVOKE CONNECT ON DATABASE notification_db FROM notification_runtime", false},
		{"extra_table_delete", "GRANT DELETE ON inbox_items TO notification_service", false},
		{"extra_table_update", "GRANT UPDATE ON event_receipts TO notification_runtime", false},
		{"extra_column_update", "GRANT UPDATE(effect_key) ON inbox_items TO notification_runtime", false},
		{"grant_option", "GRANT UPDATE(read_at) ON inbox_items TO notification_service WITH GRANT OPTION", false},
		{"extra_membership", "GRANT pg_read_all_data TO notification_service", false},
		{"runtime_role_admin_option", "GRANT notification_runtime TO notification_service WITH ADMIN OPTION", false},
		{"group_inherits_extra_role", "GRANT pg_read_all_data TO notification_runtime", false},
		{"database_temp_ddl", "GRANT TEMP ON DATABASE notification_db TO notification_service", false},
		{"owner_membership", "GRANT notification_owner TO notification_service", false},
		{"schema_ddl", "GRANT CREATE ON SCHEMA public TO notification_runtime", false},
		{"goose_mutation", "GRANT UPDATE ON goose_db_version TO notification_runtime", false},
		{"coordination_guard_read", "GRANT SELECT ON notification_position_guards TO notification_runtime", false},
		{"coordination_guard_mutation", "GRANT UPDATE(offset_value) ON notification_position_guards TO notification_service", false},
		{"coordination_recovery_mutation", "GRANT INSERT ON event_conflict_recoveries TO notification_runtime", false},
		{"digest_directory_mutation", "GRANT UPDATE(recipient_id) ON digest_directory_members TO notification_runtime", false},
		{"coordination_public_execute", "GRANT EXECUTE ON FUNCTION notification_lock_position(text,integer,bigint) TO PUBLIC", false},
		{"coordination_missing_execute", "REVOKE EXECUTE ON FUNCTION notification_lock_position(text,integer,bigint) FROM notification_runtime", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			// The fixture also has a separate loopback login. Managed startup
			// accepts only the owning runtime group's execute grant.
			if _, err = tx.Exec(ctx, "REVOKE EXECUTE ON FUNCTION notification_lock_position(text,integer,bigint) FROM notification_app"); err != nil {
				t.Fatal(err)
			}
			if test.change != "" {
				if _, err = tx.Exec(ctx, test.change); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = tx.Exec(ctx, `SET LOCAL ROLE notification_service`); err != nil {
				t.Fatal(err)
			}
			err = verifySchema(ctx, tx)
			var unavailable schemaEvidenceUnavailable
			if errors.As(err, &unavailable) {
				var pg *pgconn.PgError
				if errors.As(err, &pg) {
					t.Fatalf("role SQL evidence unavailable, SQLSTATE=%s", pg.Code)
				}
				t.Fatal("role SQL evidence unavailable; cannot accept a negative case")
			}
			if (err == nil) != test.valid {
				t.Fatalf("unexpected managed privilege acceptance: %v", err)
			}
		})
	}
}
