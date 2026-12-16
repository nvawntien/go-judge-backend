-- One-time protected operator step on the isolated, empty primary before admission.
SELECT current_database()='postgres'
    AND NOT pg_is_in_recovery()
    AND (SELECT system_identifier::text FROM pg_control_system())=:'expected_system_id'
    AND NOT EXISTS (SELECT FROM pg_database WHERE NOT datistemplate AND datname <> 'postgres')
    AND NOT EXISTS (SELECT FROM pg_roles WHERE rolname !~ '^pg_' AND rolname <> current_user)
    AND NOT EXISTS (SELECT FROM pg_class WHERE relnamespace='public'::regnamespace)
    AS pristine \gset
\if :pristine
\else
  SELECT 1 / 0;
\endif
