// Package postgres owns Notification SQL only. It never creates schema at runtime.
package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

const SchemaVersion = 4
const DeliverySchemaVersion = 5
const AdmissionSchemaVersion = 6
const SocialSchemaVersion = 7
const CommunitySchemaVersion = 8
const PremiumSchemaVersion = 9
const SyntheticMailVersion = 10
const DesignSchemaVersion = 11

func SupportsPremium(v int) bool {
	return v == PremiumSchemaVersion || v == SyntheticMailVersion || v == DesignSchemaVersion
}

func SupportsCommunity(v int) bool { return v == CommunitySchemaVersion || SupportsPremium(v) }

// ExpectedSchemaVersion binds the executable to an explicit managed migration version.
func ExpectedSchemaVersion(value string) (int, error) {
	switch value {
	case "11":
		return DesignSchemaVersion, nil
	case "10":
		return SyntheticMailVersion, nil
	case "9":
		return PremiumSchemaVersion, nil
	case "8":
		return CommunitySchemaVersion, nil
	case "7":
		return SocialSchemaVersion, nil
	case "6":
		return AdmissionSchemaVersion, nil
	case "4":
		return SchemaVersion, nil
	case "", "5":
		return DeliverySchemaVersion, nil
	default:
		return 0, errors.New("unsupported Notification schema version")
	}
}

func OpenRuntime(ctx context.Context, dsn string, version int) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("invalid Notification database configuration")
	}
	if err = validateRuntimeConfig(cfg); err != nil {
		return nil, err
	}
	cfg.MaxConns = 4
	cfg.MinConns = 0
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.ConnConfig.ConnectTimeout = 2 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("Notification database unavailable")
	}
	if err = VerifySchemaVersion(ctx, pool, version); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}
func VerifySchema(ctx context.Context, pool *pgxpool.Pool) error { return verifySchema(ctx, pool) }

func VerifySchemaVersion(ctx context.Context, pool *pgxpool.Pool, version int) error {
	if version != SchemaVersion && version != DeliverySchemaVersion && version != AdmissionSchemaVersion && version != SocialSchemaVersion && !SupportsCommunity(version) {
		return errors.New("unsupported Notification schema version")
	}
	return verifySchemaVersion(ctx, pool, version)
}

type schemaEvidenceUnavailable struct{ cause error }

func (e schemaEvidenceUnavailable) Error() string { return "Notification runtime evidence unavailable" }
func (e schemaEvidenceUnavailable) Unwrap() error { return e.cause }

type schemaReader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func validateRuntimeConfig(cfg *pgxpool.Config) error {
	c := cfg.ConnConfig
	if c.Database != "notification_db" {
		return errors.New("Notification owning database required")
	}
	if c.User == "notification_app" {
		if c.Host != "127.0.0.1" && c.Host != "localhost" && c.Host != "::1" {
			return errors.New("fixture identity is local only")
		}
		return nil
	}
	if c.User != "notification_service" || c.Host != "postgres.astracode-app.svc" || c.Port != 5432 || c.TLSConfig == nil || c.TLSConfig.InsecureSkipVerify || c.TLSConfig.ServerName == "" {
		return errors.New("managed Notification requires exact runtime identity and verified TLS")
	}
	for _, fallback := range c.Fallbacks {
		if fallback.Host != "postgres.astracode-app.svc" || fallback.Port != 5432 || fallback.TLSConfig == nil || fallback.TLSConfig.InsecureSkipVerify || fallback.TLSConfig.ServerName == "" {
			return errors.New("unverified managed database fallback")
		}
	}
	return nil
}
func verifySchema(ctx context.Context, pool schemaReader) error {
	return verifySchemaVersion(ctx, pool, SchemaVersion)
}

func verifySchemaVersion(ctx context.Context, pool schemaReader, expected int) error {
	var database, role string
	var version int
	var applied, safe bool
	err := pool.QueryRow(ctx, `SELECT current_database(), current_user, version_id, is_applied FROM public.goose_db_version ORDER BY id DESC LIMIT 1`).Scan(&database, &role, &version, &applied)
	if err != nil || database != "notification_db" || (role != "notification_app" && role != "notification_service") || version != expected || !applied {
		return errors.New("Notification owning schema/version/runtime role not ready")
	}
	err = pool.QueryRow(ctx, `SELECT NOT r.rolsuper AND NOT r.rolcreatedb AND NOT r.rolcreaterole AND NOT r.rolreplication AND NOT r.rolbypassrls
 AND NOT has_schema_privilege(current_user,'public','CREATE') AND NOT has_database_privilege(current_user,current_database(),'CREATE')
 AND NOT pg_has_role(current_user,d.datdba,'MEMBER')
 AND NOT has_table_privilege(current_user,'public.goose_db_version','INSERT')
 AND NOT has_table_privilege(current_user,'public.goose_db_version','UPDATE')
 AND NOT has_table_privilege(current_user,'public.goose_db_version','DELETE')
 FROM pg_roles r CROSS JOIN pg_database d WHERE r.rolname=current_user AND d.datname=current_database()`).Scan(&safe)
	if err != nil {
		return schemaEvidenceUnavailable{err}
	}
	if !safe {
		return errors.New("Notification runtime role exceeds owning least privilege")
	}
	// The SECURITY DEFINER write fence must stay private even when a runtime
	// identity inherits privileges or can SET ROLE to another identity.
	err = pool.QueryRow(ctx, `SELECT EXISTS (
 SELECT FROM pg_class c JOIN pg_proc p ON p.oid=to_regprocedure('public.notification_serialize_effect_targets()')
 WHERE c.oid=to_regclass('public.notification_effect_target_guards') AND c.relkind='r'
 AND p.proowner=c.relowner AND p.prosecdef
 AND p.proconfig=ARRAY['search_path=pg_catalog, pg_temp']::text[]
 AND NOT pg_has_role(current_user,c.relowner,'MEMBER')
 AND NOT EXISTS(SELECT FROM aclexplode(coalesce(c.relacl,acldefault('r',c.relowner))) a WHERE a.grantee<>c.relowner)
 AND NOT EXISTS(SELECT FROM pg_attribute col CROSS JOIN LATERAL aclexplode(col.attacl) a
 WHERE col.attrelid=c.oid AND a.grantee<>c.relowner)
 AND NOT EXISTS(SELECT FROM aclexplode(coalesce(p.proacl,acldefault('f',p.proowner))) a WHERE a.grantee<>p.proowner)
 AND NOT EXISTS(SELECT FROM pg_roles r WHERE (r.rolname=current_user OR pg_has_role(current_user,r.oid,'MEMBER'))
 AND (has_table_privilege(r.oid,c.oid,'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
 OR has_any_column_privilege(r.oid,c.oid,'SELECT,INSERT,UPDATE,REFERENCES')
 OR has_function_privilege(r.oid,p.oid,'EXECUTE')))
)`).Scan(&safe)
	if err != nil {
		return schemaEvidenceUnavailable{err}
	}
	if !safe {
		return errors.New("Notification effect target guard is not owner-private")
	}
	if expected >= 4 {
		err = pool.QueryRow(ctx, `SELECT EXISTS (
 SELECT FROM pg_class c JOIN pg_proc p ON p.oid=to_regprocedure('public.notification_lock_position(text,integer,bigint)')
 WHERE c.oid=to_regclass('public.notification_position_guards') AND c.relkind='r'
 AND p.proowner=c.relowner AND p.prosecdef
 AND p.proconfig=ARRAY['search_path=pg_catalog, pg_temp']::text[]
 AND NOT pg_has_role(current_user,c.relowner,'MEMBER')
 AND NOT EXISTS(SELECT FROM aclexplode(coalesce(c.relacl,acldefault('r',c.relowner))) a WHERE a.grantee<>c.relowner)
 AND NOT EXISTS(SELECT FROM pg_attribute col CROSS JOIN LATERAL aclexplode(col.attacl) a
 WHERE col.attrelid=c.oid AND a.grantee<>c.relowner)
 AND NOT EXISTS(SELECT FROM pg_roles r WHERE (r.rolname=current_user OR pg_has_role(current_user,r.oid,'MEMBER'))
 AND (has_table_privilege(r.oid,c.oid,'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
 OR has_any_column_privilege(r.oid,c.oid,'SELECT,INSERT,UPDATE,REFERENCES')))
 AND NOT EXISTS(SELECT FROM aclexplode(coalesce(p.proacl,acldefault('f',p.proowner))) a
 WHERE a.grantee<>p.proowner AND (a.is_grantable OR a.grantee IS DISTINCT FROM
 CASE WHEN current_user='notification_service' THEN to_regrole('notification_runtime')::oid ELSE current_user::regrole::oid END))
 AND has_function_privilege(current_user,p.oid,'EXECUTE')
 AND has_table_privilege(current_user,'public.event_conflict_recoveries','SELECT')
 AND NOT has_table_privilege(current_user,'public.event_conflict_recoveries','INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
 AND NOT has_any_column_privilege(current_user,'public.event_conflict_recoveries','INSERT,UPDATE,REFERENCES')
)`).Scan(&safe)
		if err != nil {
			return schemaEvidenceUnavailable{err}
		}
		if !safe {
			return errors.New("Notification Coordination privileges are invalid")
		}
	}
	if expected == SyntheticMailVersion {
		if role != "notification_app" {
			return errors.New("synthetic mail requires the local fixture")
		}
		err = pool.QueryRow(ctx, `SELECT has_table_privilege(current_user,'public.premium_mail','SELECT')
 AND has_table_privilege(current_user,'public.premium_mail','INSERT')
 AND has_column_privilege(current_user,'public.premium_mail','owner_id','UPDATE')
 AND has_column_privilege(current_user,'public.premium_mail','attempt_id','UPDATE')
 AND has_column_privilege(current_user,'public.premium_mail','outcome','UPDATE')
 AND NOT has_table_privilege(current_user,'public.premium_mail','UPDATE')
 AND NOT has_table_privilege(current_user,'public.premium_mail','DELETE')
 AND NOT has_table_privilege(current_user,'public.premium_mail','TRUNCATE')
 AND NOT has_column_privilege(current_user,'public.premium_mail','recipient_id','UPDATE')`).Scan(&safe)
		if err != nil || !safe {
			return errors.New("invalid synthetic mail permissions")
		}
	}
	if role == "notification_service" {
		err = pool.QueryRow(ctx, `SELECT r.rolcanlogin AND r.rolinherit
 AND (SELECT array_agg(g.rolname::text ORDER BY g.rolname) FROM pg_auth_members m JOIN pg_roles g ON g.oid=m.roleid WHERE m.member=r.oid)=ARRAY['notification_runtime']::text[]
 AND NOT pg_has_role(current_user,'notification_owner','MEMBER')
 AND NOT EXISTS(SELECT FROM pg_class WHERE relnamespace='public'::regnamespace AND relowner IN(r.oid,(SELECT oid FROM pg_roles WHERE rolname='notification_runtime')))
 AND NOT EXISTS(SELECT FROM pg_auth_members WHERE member=(SELECT oid FROM pg_roles WHERE rolname='notification_runtime'))
 AND NOT EXISTS(SELECT FROM pg_auth_members WHERE member=r.oid AND admin_option)
 AND NOT EXISTS(SELECT FROM pg_roles WHERE rolname='notification_runtime' AND (rolcanlogin OR rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls))
 AND has_database_privilege(current_user,current_database(),'CONNECT')
 AND NOT has_database_privilege(current_user,current_database(),'TEMP')
 AND NOT EXISTS(SELECT FROM pg_class c CROSS JOIN LATERAL aclexplode(coalesce(c.relacl,acldefault('r',c.relowner))) a
 WHERE c.relnamespace='public'::regnamespace AND c.relkind IN('r','p') AND a.grantee IN(0,r.oid,(SELECT oid FROM pg_roles WHERE rolname='notification_runtime'))
 AND (a.is_grantable OR NOT(a.privilege_type='SELECT'
 OR (a.privilege_type='INSERT' AND c.relname IN('event_receipts','effect_receipts','recipient_state','inbox_items','channel_deliveries','reminder_fact_aliases','delivery_attempts','attempt_evidence','digest_batches','digest_recipients','transport_dispositions',
 'event_conflict_incidents','digest_run_state','digest_requests','digest_rpc_operations','digest_directory_members','digest_effect_attempts'))
 OR (a.privilege_type='UPDATE' AND c.relname IN('channel_deliveries','delivery_attempts','digest_batches','digest_recipients')))))
 AND NOT EXISTS(SELECT FROM pg_attribute col JOIN pg_class c ON c.oid=col.attrelid CROSS JOIN LATERAL aclexplode(col.attacl) a
 WHERE c.relnamespace='public'::regnamespace AND a.grantee IN(0,r.oid,(SELECT oid FROM pg_roles WHERE rolname='notification_runtime'))
 AND (a.is_grantable OR NOT((a.privilege_type='UPDATE' AND (c.relname,col.attname) IN(('recipient_state','version'),('inbox_items','read_at'),('transport_dispositions','category'),
 ('event_conflict_incidents','first_seen_at'),('digest_run_state','generation'),('digest_run_state','run_id'),
 ('digest_requests','snapshot_id'),('digest_requests','observed_at'),('digest_requests','observed_at_submicro'),
 ('digest_requests','expires_at'),('digest_requests','frozen_at'),('digest_requests','problem_count'),
 ('digest_requests','quiz_count'),('digest_requests','directory_sealed'),('digest_rpc_operations','calls'),
 ('digest_rpc_operations','window_started_at'),('digest_rpc_operations','window_calls')))
 OR ($1 IN (9,11) AND a.privilege_type='UPDATE' AND c.relname='recipient_state' AND col.attname='premium_enabled')
 OR ($1 IN (8,9,11) AND a.privilege_type='UPDATE' AND c.relname='recipient_state'
 AND col.attname IN ('followers_enabled','discussions_enabled','publications_enabled'))
 OR ($1 >= 5 AND (a.privilege_type,c.relname,col.attname) IN(
 ('INSERT','notification_email_candidate_state','attempt_id'),
 ('UPDATE','notification_email_candidate_state','decision'),('UPDATE','notification_email_candidate_state','outcome'),
 ('UPDATE','attempt_evidence','outcome_revision'),('UPDATE','attempt_evidence','contest_committed_at'),
 ('UPDATE','attempt_evidence','report_pending'),('UPDATE','attempt_evidence','report_next_at'))))))
 AND CASE WHEN $1 IN (9,11) THEN has_column_privilege(current_user,'public.recipient_state','premium_enabled','UPDATE') ELSE true END
 AND CASE WHEN $1 IN (8,9,11) THEN NOT EXISTS(
 SELECT FROM unnest(ARRAY['followers_enabled','discussions_enabled','publications_enabled']) col
 WHERE NOT has_column_privilege(current_user,'public.recipient_state',col,'UPDATE')) ELSE true END
 AND CASE WHEN $1 >= 5 THEN
     has_table_privilege(current_user,to_regclass('public.notification_email_candidate_state'),'SELECT')
 AND has_column_privilege(current_user,to_regclass('public.notification_email_candidate_state'),'attempt_id','INSERT')
 AND has_column_privilege(current_user,to_regclass('public.notification_email_candidate_state'),'decision','UPDATE')
 AND has_column_privilege(current_user,to_regclass('public.notification_email_candidate_state'),'outcome','UPDATE')
 AND NOT EXISTS(SELECT FROM unnest(ARRAY['outcome_revision','contest_committed_at','report_pending','report_next_at']) col
     WHERE NOT has_column_privilege(current_user,'public.attempt_evidence',col,'UPDATE'))
 ELSE true END
 AND NOT EXISTS(SELECT FROM pg_class c CROSS JOIN LATERAL aclexplode(coalesce(c.relacl,acldefault('s',c.relowner))) a
 WHERE c.relnamespace='public'::regnamespace AND c.relkind='S' AND a.grantee IN(0,r.oid,(SELECT oid FROM pg_roles WHERE rolname='notification_runtime')))
 FROM pg_roles r WHERE r.rolname=current_user`, expected).Scan(&safe)
		if err != nil {
			return schemaEvidenceUnavailable{err}
		}
		if !safe {
			return errors.New("managed Notification role membership exceeds scope")
		}
	}
	return nil
}
