-- Auth owner only, on the closed S1 provisioning connection. No runtime grants.
-- Read the reviewed single-use values via stdin with psql -X, never via argv.
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL search_path = pg_catalog;
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '5s';
SELECT pg_try_advisory_xact_lock(17421,1) AS locked \gset
\if :locked
\else
  ROLLBACK;
  DO $$ BEGIN RAISE EXCEPTION 'first admin preflight denied'; END $$;
\endif
SELECT current_database()='auth_db' AND NOT pg_is_in_recovery()
   AND EXISTS (SELECT FROM pg_stat_ssl WHERE pid=pg_backend_pid() AND ssl)
   AND :'slot'='s1' AND :'operation'='first-admin'
   AND (SELECT system_identifier::text FROM pg_control_system())=:'system_id'
   AND NOT EXISTS (SELECT FROM astra_control.migration_fence)
   AND (SELECT array_agg(version_id ORDER BY id) FROM public.goose_db_version
        WHERE is_applied AND version_id>0)=ARRAY[1,2,3,4,5,6,7,8]::bigint[]
   AND NOT EXISTS (SELECT FROM public.goose_db_version WHERE is_applied IS NOT TRUE)
   AS ready \gset
\if :ready
\else
  ROLLBACK;
  DO $$ BEGIN RAISE EXCEPTION 'first admin preflight denied'; END $$;
\endif
SET LOCAL ROLE auth_owner;
LOCK TABLE public.users IN SHARE ROW EXCLUSIVE MODE;
WITH eligible AS (
    SELECT u.id FROM public.users u
    WHERE u.id=:'account_id'::uuid AND u.role='user'
      AND u.is_active AND NOT u.is_suspended
      AND encode(sha256(convert_to(u.email,'UTF8')),'hex')=:'email_sha256'
      AND u.updated_at=:'observed_at'::timestamptz
      AND (SELECT count(*) FROM public.users)=1
      AND (SELECT count(*) FROM public.auth_account_state_heads)=1
      AND EXISTS (SELECT FROM public.auth_account_state_heads h
                  JOIN public.auth_account_state_facts a USING(user_id,revision)
                  WHERE h.user_id=u.id AND h.revision=2 AND a.present AND a.active AND NOT a.suspended)
      AND (SELECT array_agg(p.full_type ORDER BY f.sequence)
           FROM public.outbox_facts f JOIN public.outbox_publications p ON p.fact_id=f.id
           WHERE f.producer='auth' AND f.kind='user' AND f.aggregate_key=u.id::text
             AND p.message_key=u.id::text AND p.state='PUBLISHED')
          =ARRAY['astracode.auth.user-registered.v1','astracode.auth.user-verified.v1']
      AND :'expires_at'::timestamptz > clock_timestamp()
      AND :'expires_at'::timestamptz <= transaction_timestamp()+interval '5 minutes'
), changed AS (
    UPDATE public.users SET role='admin',updated_at=clock_timestamp()
    WHERE id IN (SELECT id FROM eligible) RETURNING id
)
SELECT count(*)=1 AS promoted FROM changed \gset
\if :promoted
  COMMIT;
  \echo auth-first-admin-committed
\else
  ROLLBACK;
  DO $$ BEGIN RAISE EXCEPTION 'first admin denied'; END $$;
\endif
