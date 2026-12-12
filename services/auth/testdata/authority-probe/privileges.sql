\set ON_ERROR_STOP on
-- Invoke under one actual private login with its protected connection profile.
-- No session settings are forced here. The readback observes the real profile.
WITH selection AS (
  SELECT :'expected_login' AS login,
         :'expected_login' = 'auth_directory_service' AS directory,
         :'expected_login' = 'auth_email_recipient_service' AS email
), role_ok AS (
  SELECT current_database() = 'auth_db'
      AND current_user = s.login AND session_user = s.login
      AND s.login IN ('auth_email_recipient_service','auth_review_account_service','auth_directory_service')
      AND NOT (r.rolsuper OR r.rolbypassrls OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication)
      AND NOT EXISTS(SELECT FROM pg_auth_members m WHERE m.member=r.oid OR m.roleid=r.oid)
      AND NOT EXISTS(SELECT FROM pg_database d WHERE d.datdba=r.oid)
      AND NOT EXISTS(SELECT FROM pg_namespace n WHERE n.nspowner=r.oid)
      AND NOT EXISTS(SELECT FROM pg_class c WHERE c.relowner=r.oid)
      AND NOT has_database_privilege(current_database(), 'CREATE,TEMP')
      AND NOT has_schema_privilege('public', 'CREATE')
      AND (CASE WHEN s.directory
          THEN NOT pg_is_in_recovery() AND current_setting('transaction_read_only')='off'
          ELSE current_setting('transaction_read_only')='on'
      END) AS ok
  FROM pg_roles r CROSS JOIN selection s WHERE r.rolname=current_user
), grants_ok AS (
  SELECT has_schema_privilege('public', 'USAGE')
      AND has_table_privilege('public.goose_db_version', 'SELECT')
      AND has_column_privilege('public.users', 'id', 'SELECT')
      AND has_column_privilege('public.users', 'is_active', 'SELECT')
      AND has_column_privilege('public.users', 'is_suspended', 'SELECT')
      AND has_column_privilege('public.users', 'email', 'SELECT') = s.email
      AND has_column_privilege('public.users', 'role', 'SELECT') = s.directory
      AND has_table_privilege('public.auth_moderator_snapshots', 'SELECT') = s.directory
      AND has_table_privilege('public.auth_moderator_snapshots', 'INSERT') = s.directory
      AND NOT has_any_column_privilege('public.users', 'SELECT WITH GRANT OPTION,INSERT,UPDATE,REFERENCES')
      AND NOT has_table_privilege('public.users', 'DELETE,TRUNCATE,TRIGGER')
      AND NOT has_any_column_privilege('public.auth_moderator_snapshots','SELECT WITH GRANT OPTION,INSERT WITH GRANT OPTION,UPDATE,REFERENCES')
      AND NOT has_table_privilege('public.auth_moderator_snapshots','DELETE,TRUNCATE,TRIGGER')
      AND NOT has_function_privilege('public.auth_directory_minimize_expired(integer)','EXECUTE')
      AND NOT row_security_active('public.users')
      AND NOT row_security_active('public.auth_moderator_snapshots')
      AND NOT EXISTS (
          SELECT FROM pg_attribute a
           WHERE a.attrelid='public.users'::regclass AND a.attnum>0 AND NOT a.attisdropped
             AND a.attname NOT IN ('id','is_active','is_suspended')
             AND NOT (s.email AND a.attname='email')
             AND NOT (s.directory AND a.attname='role')
             AND has_column_privilege(a.attrelid,a.attnum,'SELECT')
      )
      AND NOT EXISTS (
          SELECT FROM pg_class c
           WHERE c.relnamespace='public'::regnamespace
             AND c.oid NOT IN ('public.users'::regclass,'public.goose_db_version'::regclass)
             AND NOT (s.directory AND c.oid='public.auth_moderator_snapshots'::regclass)
             AND c.relkind IN ('r','p','v','m','f')
             AND (has_table_privilege(c.oid,'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
                  OR has_any_column_privilege(c.oid,'SELECT,INSERT,UPDATE,REFERENCES'))
      )
      AND NOT EXISTS (
          SELECT FROM pg_class c WHERE c.relnamespace='public'::regnamespace
             AND c.relkind='S' AND has_sequence_privilege(c.oid,'SELECT,USAGE,UPDATE')
      )
      AND NOT has_any_column_privilege('public.goose_db_version','SELECT WITH GRANT OPTION,INSERT,UPDATE,REFERENCES')
      AND NOT has_table_privilege('public.goose_db_version','DELETE,TRUNCATE,TRIGGER') AS ok
  FROM selection s
)
SELECT coalesce((SELECT ok FROM role_ok),false)
   AND (SELECT ok FROM grants_ok)
   AND coalesce((SELECT version_id=3 AND is_applied FROM public.goose_db_version ORDER BY id DESC LIMIT 1),false)
   AS accepted \gset
\if :accepted
  \echo PASS Auth private identity, schema and effective privilege readback
\else
  SELECT 1 / 0;
\endif
