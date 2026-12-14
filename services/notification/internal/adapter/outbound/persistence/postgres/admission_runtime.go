package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/domain"
)

// OpenAdmissionWriter checks a separate login against the same managed
// primary. Startup, reconnects and failover must all pass this gate.
func OpenAdmissionWriter(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil || cfg.ConnConfig.User != "notification_admission_service" || cfg.ConnConfig.Database != "notification_db" || cfg.ConnConfig.Host != "postgres.astracode-app.svc" || cfg.ConnConfig.Port != 5432 || cfg.ConnConfig.TLSConfig == nil || cfg.ConnConfig.TLSConfig.InsecureSkipVerify || cfg.ConnConfig.TLSConfig.ServerName != cfg.ConnConfig.Host || len(cfg.ConnConfig.Fallbacks) != 0 {
		return nil, domain.ErrUnapproved
	}
	cfg.MaxConns = 1
	cfg.MinConns = 0
	cfg.ConnConfig.ConnectTimeout = 2 * time.Second
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		var safe bool
		err := c.QueryRow(ctx, `SELECT current_database()='notification_db' AND current_user=session_user
 AND current_user='notification_admission_service' AND NOT pg_is_in_recovery()
 AND current_setting('transaction_read_only')='off'
 AND NOT (r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR r.rolbypassrls)
 AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member=r.oid)
 AND NOT has_schema_privilege(current_user,'public','CREATE')
 AND NOT has_database_privilege(current_user,current_database(),'CREATE,TEMP')
 AND NOT EXISTS(SELECT FROM pg_class c WHERE c.relnamespace='public'::regnamespace AND c.relkind IN('r','p','v','m','f')
 AND (has_table_privilege(current_user,c.oid,'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
 OR has_any_column_privilege(current_user,c.oid,'SELECT,INSERT,UPDATE,REFERENCES')))
 AND (SELECT array_agg(p.proname::text) FROM pg_proc p WHERE p.pronamespace='public'::regnamespace AND (p.prosecdef OR p.proname='notification_admit_inapp') AND has_function_privilege(current_user,p.oid,'EXECUTE'))=ARRAY['notification_admit_inapp']
 AND EXISTS (SELECT FROM pg_proc p WHERE p.pronamespace='public'::regnamespace AND p.proname='notification_admit_inapp' AND p.prosecdef AND p.proowner='notification_owner'::regrole AND has_function_privilege(current_user,p.oid,'EXECUTE'))
 FROM pg_roles r WHERE r.rolname=current_user`).Scan(&safe)
		if err != nil || !safe {
			return domain.ErrUnapproved
		}
		return nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	if pool.Ping(ctx) != nil {
		pool.Close()
		return nil, domain.ErrUnavailable
	}
	return pool, nil
}

func (w AdmissionWriter) Ready(ctx context.Context) error {
	if w.Primary == nil || w.Writer == nil || w.Primary == w.Writer || w.Health == nil {
		return domain.ErrUnapproved
	}
	h, err := w.Health(ctx)
	if err != nil {
		return domain.ErrUnavailable
	}
	if _, err = h.bounds(time.Now(), h.ValidUntil); err != nil {
		return err
	}
	return w.Writer.Ping(ctx)
}
