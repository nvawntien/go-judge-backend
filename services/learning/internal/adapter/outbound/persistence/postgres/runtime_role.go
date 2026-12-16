package postgres

import (
	"context"
	"database/sql"
	"errors"
)

// VerifyRuntimeRole checks effective grants; provisioning stays owner-controlled.
func VerifyRuntimeRole(ctx context.Context, db *sql.DB) error {
	var safe bool
	err := db.QueryRowContext(ctx, `SELECT NOT r.rolsuper AND NOT r.rolcreatedb AND NOT r.rolcreaterole AND NOT r.rolreplication AND NOT r.rolbypassrls
 AND NOT has_database_privilege(current_user,current_database(),'CREATE')
 AND NOT has_schema_privilege(current_user,'public','CREATE')
 AND NOT pg_has_role(current_user,d.datdba,'MEMBER')
 AND NOT EXISTS(SELECT FROM pg_class c WHERE c.relnamespace='public'::regnamespace AND pg_has_role(current_user,c.relowner,'MEMBER'))
 AND NOT EXISTS(SELECT FROM pg_roles p WHERE pg_has_role(current_user,p.oid,'MEMBER') AND (p.rolsuper OR p.rolcreatedb OR p.rolcreaterole OR p.rolreplication OR p.rolbypassrls OR left(p.rolname,3)='pg_'))
 AND has_table_privilege(current_user,'public.goose_db_version','SELECT')
 AND NOT has_table_privilege(current_user,'public.goose_db_version','INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
 AND NOT has_any_column_privilege(current_user,'public.goose_db_version','INSERT,UPDATE,REFERENCES')
 FROM pg_roles r CROSS JOIN pg_database d WHERE r.rolname=current_user AND d.datname=current_database()`).Scan(&safe)
	if err != nil || !safe {
		return errors.New("Learning requires a non-owning DML-only runtime role and read-only Goose history")
	}
	for _, table := range []string{"learning_roadmaps", "learning_progress", "learning_solved_items"} {
		err = db.QueryRowContext(ctx, `SELECT has_table_privilege(current_user,$1,'SELECT') AND has_table_privilege(current_user,$1,'INSERT')
   AND ($1='public.learning_solved_items' OR has_table_privilege(current_user,$1,'UPDATE'))
   AND (current_user<>'learning_service' OR (
     NOT has_table_privilege(current_user,$1,'DELETE')
     AND ($1<>'public.learning_solved_items' OR NOT has_any_column_privilege(current_user,$1,'UPDATE'))))
   AND NOT has_table_privilege(current_user,$1,'TRUNCATE,REFERENCES,TRIGGER')
   AND NOT has_any_column_privilege(current_user,$1,'REFERENCES')`, "public."+table).Scan(&safe)
		if err != nil || !safe {
			return errors.New("Learning runtime table grants unavailable or excessive")
		}
	}
	return nil
}

// VerifyActivityRole admits append-only evidence. Late events may change
// only the owner receipt referenced by a first award.
func VerifyActivityRole(ctx context.Context, db *sql.DB) error {
	var safe bool
	err := db.QueryRowContext(ctx, `WITH required(rel) AS (VALUES
 ('public.learning_activity_receipts'::regclass),('public.learning_first_awards'::regclass),('public.learning_active_days'::regclass))
 SELECT bool_and(has_table_privilege(current_user,rel,'SELECT') AND has_table_privilege(current_user,rel,'INSERT')
 AND NOT has_table_privilege(current_user,rel,'DELETE,UPDATE,REFERENCES,TRIGGER,TRUNCATE')
 AND NOT has_any_column_privilege(current_user,rel,'REFERENCES')
 AND NOT EXISTS (SELECT FROM pg_attribute a WHERE a.attrelid=rel AND a.attnum>0 AND NOT a.attisdropped
 AND has_column_privilege(current_user,rel,a.attnum,'UPDATE') IS DISTINCT FROM
 (rel='public.learning_first_awards'::regclass AND a.attname IN ('owner','event_id'))))
 FROM required`).Scan(&safe)
	if err != nil || !safe {
		return errors.New("Learning activity grants unavailable or excessive")
	}
	return nil
}

// VerifyDesignRole keeps the identity, author and drawing immutable after submission.
func VerifyDesignRole(ctx context.Context, db *sql.DB) error {
	var safe bool
	err := db.QueryRowContext(ctx, `WITH required(rel,editable) AS (VALUES
 ('public.design_challenges'::regclass, ARRAY['brief','status','reviewer_id','reason']),
 ('public.design_answers'::regclass, ARRAY['reviewer_id','grade','score','graded_at']))
 SELECT bool_and(has_table_privilege(current_user,rel,'SELECT') AND has_table_privilege(current_user,rel,'INSERT')
 AND NOT has_table_privilege(current_user,rel,'DELETE,UPDATE,REFERENCES,TRIGGER,TRUNCATE')
 AND NOT has_any_column_privilege(current_user,rel,'REFERENCES')
 AND NOT EXISTS (SELECT FROM pg_attribute a WHERE a.attrelid=rel AND a.attnum>0 AND NOT a.attisdropped
 AND has_column_privilege(current_user,rel,a.attnum,'UPDATE') IS DISTINCT FROM (a.attname::text=ANY(editable)))
 AND NOT EXISTS (SELECT FROM unnest(editable) col WHERE NOT has_column_privilege(current_user,rel,col,'UPDATE')))
 FROM required`).Scan(&safe)
	if err != nil || !safe {
		return errors.New("Learning design grants unavailable or excessive")
	}
	return nil
}
