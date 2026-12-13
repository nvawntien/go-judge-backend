-- DISPOSABLE candidate fixture only. Not managed provisioning or active grants.
CREATE ROLE auth_directory_fixture LOGIN PASSWORD :'pw';
CREATE ROLE auth_directory_maintenance NOLOGIN;
REVOKE ALL ON DATABASE auth_db FROM PUBLIC;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT CONNECT ON DATABASE auth_db TO auth_directory_fixture;
GRANT USAGE ON SCHEMA public TO auth_directory_fixture;
GRANT SELECT(id,role,is_active,is_suspended) ON users TO auth_directory_fixture;
GRANT SELECT ON auth_moderator_snapshots,goose_db_version TO auth_directory_fixture;
GRANT INSERT ON auth_moderator_snapshots TO auth_directory_fixture;
GRANT EXECUTE ON FUNCTION auth_directory_minimize_expired(integer) TO auth_directory_maintenance;
ALTER ROLE auth_directory_fixture SET statement_timeout='2s';
ALTER ROLE auth_directory_fixture SET lock_timeout='2s';
COMMENT ON DATABASE auth_db IS :'marker';
