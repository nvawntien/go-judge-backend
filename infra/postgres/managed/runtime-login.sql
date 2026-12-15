SET lock_timeout='5s';
SET statement_timeout='60s';
-- Protected secret loader supplies one verified SCRAM verifier over stdin via
-- psql variables. Run on the intended owner database as the bootstrap operator.
\if :{?private_login}
SELECT ((current_database()='auth_db' AND :'private_login' IN
          ('auth_review_account_service','auth_directory_service','auth_email_recipient_service'))
        OR (current_database()='auth_db' AND :'private_login'='auth_rating_reader')
        OR (current_database()='notification_db' AND :'private_login'='notification_admission_service')
        OR (current_database()='submission_db' AND :'private_login'='submission_review_solve_service'))
    AND astra_control.target_id()=:'expected_system_id'
    AND :'verifier' ~ '^SCRAM-SHA-256[$]4096:[A-Za-z0-9+/]{22}==[$][A-Za-z0-9+/]{43}=:[A-Za-z0-9+/]{43}=$'
    AS target_ok \gset
\if :target_ok
\else
  SELECT 1 / 0;
\endif
BEGIN;
SELECT pg_advisory_xact_lock(17421, 1);
SELECT format('CREATE ROLE %I LOGIN NOINHERIT NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION', :'private_login')
 WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname=:'private_login') \gexec
SELECT count(*)=1 AS valid FROM pg_roles r
 WHERE rolname=:'private_login' AND rolcanlogin AND NOT rolinherit
 AND NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls)
 AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member=r.oid OR roleid=r.oid)
 AND NOT EXISTS (SELECT FROM pg_class WHERE relowner=r.oid)
 AND NOT EXISTS (SELECT FROM pg_database WHERE datdba=r.oid)
 AND NOT EXISTS (SELECT FROM pg_namespace WHERE nspowner=r.oid) \gset
\if :valid
  SELECT format('ALTER ROLE %I PASSWORD %L', :'private_login', :'verifier') \gexec
  SELECT format('ALTER ROLE %I IN DATABASE %I SET default_transaction_read_only = %L',
                :'private_login', current_database(), 'on')
   WHERE :'private_login' NOT IN ('auth_directory_service','auth_rating_reader','notification_admission_service') \gexec
\else
  SELECT 1 / 0;
\endif
COMMIT;
\quit
\endif

SELECT :'owner' IN ('auth','problem','submission','notification','contest','learning','discussion','analytics')
    AND current_database()=:'owner' || '_db'
    AND astra_control.target_id()=:'expected_system_id'
    AND :'verifier' ~ '^SCRAM-SHA-256[$]4096:[A-Za-z0-9+/]{22}==[$][A-Za-z0-9+/]{43}=:[A-Za-z0-9+/]{43}=$'
    AS target_ok \gset
\if :target_ok
\else
  SELECT 1 / 0;
\endif
BEGIN;
SELECT pg_advisory_xact_lock(17421, 1);
SELECT :'owner' || '_service' AS login, :'owner' || '_runtime' AS runtime \gset
SELECT format('CREATE ROLE %I LOGIN INHERIT NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION IN ROLE %I',
              :'login', :'runtime') WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname=:'login') \gexec
SELECT count(*)=1 AS valid FROM pg_roles r WHERE rolname=:'login'
    AND rolcanlogin AND rolinherit AND NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls)
    AND (SELECT array_agg(roleid) FROM pg_auth_members WHERE member=r.oid)=ARRAY[(SELECT oid FROM pg_roles WHERE rolname=:'runtime')]
    AND (:'owner' NOT IN ('notification','learning','discussion','analytics') OR NOT EXISTS(SELECT FROM pg_auth_members WHERE member=r.oid AND admin_option))
    AND NOT EXISTS (SELECT FROM pg_class WHERE relowner=r.oid)
    AND NOT EXISTS (SELECT FROM pg_database WHERE datdba=r.oid) \gset
\if :valid
  SELECT format('ALTER ROLE %I PASSWORD %L', :'login', :'verifier') \gexec
\else
  SELECT 1 / 0;
\endif
COMMIT;

\if :{?is_notification}
ALTER ROLE notification_service SET statement_timeout='2s';
ALTER ROLE notification_service SET lock_timeout='500ms';
\endif
