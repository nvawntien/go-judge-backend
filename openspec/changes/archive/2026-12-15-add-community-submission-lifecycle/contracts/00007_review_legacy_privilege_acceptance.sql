-- PREPARED, NOT EXECUTED. Separate actual-grant fixture requirement: parent
-- supervisor must provision review_lifecycle_runtime as nonowner/nonprivileged,
-- with NO inherited migration-owner membership. This file creates no role.
BEGIN;
DO $$ BEGIN
    IF current_database()<>'review_lifecycle_test' OR current_user<>'problem_fixture'
       OR inet_server_addr() IS NULL OR NOT (inet_server_addr() << inet '127.0.0.0/8' OR inet_server_addr()='::1'::inet)
    THEN RAISE EXCEPTION 'refusing unexpected legacy privilege fixture'; END IF;
    IF NOT pg_try_advisory_xact_lock(11400007) THEN RAISE EXCEPTION 'legacy privilege fixture in use'; END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='review_lifecycle_runtime' AND NOT rolsuper AND NOT rolbypassrls AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolreplication)
       OR pg_has_role('review_lifecycle_runtime',(SELECT relowner FROM pg_class WHERE oid='public.review_legacy_publications'::regclass),'USAGE')
       OR pg_has_role('review_lifecycle_runtime',(SELECT relowner FROM pg_class WHERE oid='public.review_legacy_publications'::regclass),'MEMBER')
    THEN RAISE EXCEPTION 'unsafe or missing runtime test role'; END IF;
END $$;
-- Deliberately allow SQL INSERT so the owner guard itself, not a missing table
-- permission, must reject fabrication. Grants below are rolled back.
GRANT USAGE ON SCHEMA public TO review_lifecycle_runtime;
GRANT INSERT ON public.review_legacy_publications TO review_lifecycle_runtime;
SET LOCAL ROLE review_lifecycle_runtime;
DO $$ DECLARE caught boolean:=false; actual_message text; BEGIN
    IF NOT has_table_privilege(current_user,'public.review_legacy_publications','INSERT') THEN
        RAISE EXCEPTION 'INSERT permission prerequisite missing'; END IF;
    BEGIN
        INSERT INTO public.review_legacy_publications(content_id,revision_id,problem_id,provenance,snapshot)
         VALUES('11111111-1111-4111-8111-111111111111','22222222-2222-4222-8222-222222222222',900000071,'pre-lifecycle-publication','{}'::jsonb);
    EXCEPTION WHEN insufficient_privilege THEN
        GET STACKED DIAGNOSTICS actual_message=MESSAGE_TEXT;
        IF actual_message<>'legacy provenance requires migration owner' THEN
            RAISE EXCEPTION 'unexpected privilege denial cannot prove owner guard'; END IF;
        caught:=true;
    END;
    IF NOT caught THEN RAISE EXCEPTION 'runtime fabricated legacy provenance'; END IF;
END $$;
RESET ROLE;
ROLLBACK;
