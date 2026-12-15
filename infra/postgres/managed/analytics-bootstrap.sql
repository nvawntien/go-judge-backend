-- Isolated v13 Analytics inventory. The bootstrap operator must already own the base profile.
SET lock_timeout='5s';
SET statement_timeout='60s';
-- Run with psql -X -v ON_ERROR_STOP=1 -v expected_system_id=... on postgres.
-- All later connections reuse the operator's protected libpq settings.
SELECT current_database() = 'postgres'
   AND (SELECT system_identifier::text FROM pg_control_system()) = :'expected_system_id'
   AND (SELECT rolsuper FROM pg_roles WHERE rolname = current_user) AS target_ok \gset
\if :target_ok
\else
  \echo 'Managed bootstrap refused the database, cluster identity or bootstrap role.'
  SELECT 1 / 0;
\endif

-- Serialize initial creation and inspect the whole target before creating roles.
SELECT pg_advisory_lock(17421, 0);
SELECT NOT EXISTS (
  SELECT FROM pg_database d
  WHERE datname IN ('analytics_db')
    AND shobj_description(d.oid, 'pg_database') IS DISTINCT FROM
        'astracode managed database ' || datname || ' on ' || :'expected_system_id'
) AND NOT EXISTS (
  SELECT FROM pg_roles r
  WHERE rolname IN ('analytics_owner','analytics_runtime')
    AND (shobj_description(r.oid, 'pg_authid') IS DISTINCT FROM
        'astracode managed role ' || rolname || ' on ' || :'expected_system_id'
        OR rolcanlogin OR rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls
        OR EXISTS (SELECT FROM pg_auth_members WHERE member=r.oid))
) AS inventory_ok \gset
\if :inventory_ok
\else
  \echo 'Existing unbound database or role requires reviewed adoption.'
  SELECT 1 / 0;
\endif

BEGIN;
WITH roles AS (
  SELECT service || suffix AS role FROM unnest(ARRAY['analytics']) AS service
  CROSS JOIN unnest(ARRAY['_owner','_runtime']) AS suffix
)
SELECT format('CREATE ROLE %I NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION;
               COMMENT ON ROLE %I IS %L', role, role,
               'astracode managed role ' || role || ' on ' || :'expected_system_id')
FROM roles WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = role)
\gexec
COMMIT;

-- CREATE DATABASE is nontransactional. An interruption before its identifying
-- comment leaves an unbound target which requires explicit operator recovery.
WITH databases(name) AS (VALUES ('analytics_db'))
SELECT format('CREATE DATABASE %I', name),
       format('COMMENT ON DATABASE %I IS %L', name,
              'astracode managed database ' || name || ' on ' || :'expected_system_id')
FROM databases WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = name)
\gexec
REVOKE ALL ON DATABASE analytics_db FROM PUBLIC;
GRANT CONNECT ON DATABASE analytics_db TO astra_fencer, analytics_runtime, analytics_owner;
\connect analytics_db
\set owner analytics_owner
\set runtime analytics_runtime
\ir owner.sql
