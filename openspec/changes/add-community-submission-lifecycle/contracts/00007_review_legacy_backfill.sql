-- ISOLATED FIXTURE ONLY, UNEXECUTED. Not a production/managed migration command.
-- Exact authorized source, role mapping, exclusive window and parent supervisor
-- budget are required before psql -X -v ON_ERROR_STOP=1 execution. No schema DDL.
BEGIN;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='30s';
SET LOCAL idle_in_transaction_session_timeout='30s';
SET LOCAL TimeZone='UTC';
SET LOCAL DateStyle='ISO, YMD';
DO $$ BEGIN
    IF current_database()<>'review_lifecycle_test' OR current_user<>'problem_fixture'
       OR inet_server_addr() IS NULL OR NOT (inet_server_addr() << inet '127.0.0.0/8' OR inet_server_addr()='::1'::inet)
    THEN RAISE EXCEPTION 'refusing unexpected legacy backfill fixture'; END IF;
    IF NOT pg_try_advisory_xact_lock(11400007) THEN RAISE EXCEPTION 'legacy backfill fixture in use'; END IF;
    IF NOT pg_has_role(current_user,(SELECT relowner FROM pg_class WHERE oid='public.review_legacy_publications'::regclass),'USAGE')
    THEN RAISE EXCEPTION 'legacy backfill requires migration owner'; END IF;
END $$;
-- Canonical rows/tags/packages cannot change while an immutable snapshot is
-- captured. Fixture supervisor must quiesce writers before attempting locks.
LOCK TABLE public.problems,public.problem_tags,public.tags,public.test_cases IN SHARE MODE;
LOCK TABLE public.review_author_admission_locks,public.review_contents,public.content_revisions,
    public.content_reviews,public.review_legacy_publications IN SHARE ROW EXCLUSIVE MODE;
DO $$
DECLARE original public.problems; content public.review_contents; legacy public.review_legacy_publications;
        package public.test_cases; next_revision uuid; expected jsonb;
BEGIN
    IF EXISTS (SELECT 1 FROM public.problems p WHERE p.id<=0 OR p.track IS DISTINCT FROM 'dsa' OR p.is_hidden IS NULL
        OR p.author_id !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        OR p.author_id='00000000-0000-0000-0000-000000000000') THEN
        RAISE EXCEPTION 'ambiguous canonical Problem identity, track or visibility; stop without normalization';
    END IF;
    IF EXISTS (SELECT 1 FROM public.problem_tags pt LEFT JOIN public.problems p ON p.id=pt.problem_id
        LEFT JOIN public.tags t ON t.id=pt.tag_id WHERE p.id IS NULL OR t.id IS NULL) THEN
        RAISE EXCEPTION 'orphaned canonical Problem tag association';
    END IF;
    IF EXISTS (SELECT 1 FROM public.test_cases tc LEFT JOIN public.problems p ON p.id=tc.problem_id
        WHERE p.id IS NULL OR length(tc.zip_object_key)=0 OR tc.test_count<=0 OR tc.version<=0) THEN
        RAISE EXCEPTION 'ambiguous canonical testcase metadata';
    END IF;
    IF EXISTS (SELECT 1 FROM public.review_contents c LEFT JOIN public.problems p ON p.id=c.problem_id
        WHERE c.kind='problem' AND (p.id IS NULL OR p.author_id IS DISTINCT FROM c.author_id::text OR p.track IS DISTINCT FROM c.track)) THEN
        RAISE EXCEPTION 'existing Problem anchor ownership mismatch';
    END IF;
    IF EXISTS (SELECT 1 FROM public.content_reviews r JOIN public.review_contents c ON c.id=r.content_id WHERE c.kind='problem') THEN
        RAISE EXCEPTION 'actual review history cannot be reinterpreted as legacy publication';
    END IF;
    FOR original IN SELECT * FROM public.problems ORDER BY id LOOP
        INSERT INTO public.review_author_admission_locks(author_id) VALUES (original.author_id::uuid) ON CONFLICT DO NOTHING;
        PERFORM 1 FROM public.review_author_admission_locks WHERE author_id=original.author_id::uuid FOR UPDATE;
        SELECT * INTO content FROM public.review_contents WHERE problem_id=original.id;
        IF NOT FOUND THEN
            INSERT INTO public.review_contents(id,kind,problem_id,author_id,track)
                VALUES (pg_catalog.gen_random_uuid(),'problem',original.id,original.author_id::uuid,original.track) RETURNING * INTO content;
        END IF;
        IF content.kind IS DISTINCT FROM 'problem' OR content.author_id::text IS DISTINCT FROM original.author_id
           OR content.track IS DISTINCT FROM original.track OR content.current_review_id IS NOT NULL OR content.draft_revision_id IS NOT NULL THEN
            RAISE EXCEPTION 'existing Problem anchor is incompatible with legacy backfill';
        END IF;
        expected := public.review_legacy_snapshot(original.id);
        SELECT * INTO package FROM public.test_cases WHERE problem_id=original.id;
        SELECT * INTO legacy FROM public.review_legacy_publications WHERE content_id=content.id;
        IF FOUND THEN
            IF original.is_hidden IS DISTINCT FROM false OR legacy.problem_id IS DISTINCT FROM original.id
               OR legacy.snapshot IS DISTINCT FROM expected OR content.public_revision_id IS DISTINCT FROM legacy.revision_id
               OR (legacy.testcase_object_key,legacy.testcase_version,legacy.testcase_count)
                   IS DISTINCT FROM (package.zip_object_key,package.version,package.test_count) THEN
                RAISE EXCEPTION 'retained legacy evidence mismatch; preserve original IDs and stop';
            END IF;
        ELSE
            IF content.public_revision_id IS NOT NULL OR EXISTS (SELECT 1 FROM public.content_revisions WHERE content_id=content.id) THEN
                RAISE EXCEPTION 'existing revision cannot be silently reclassified as legacy';
            END IF;
            -- is_hidden=false preserves the stored Published flag even on a
            -- soft-deleted row; the snapshot retains deleted_at and grants no read.
            IF original.is_hidden=false THEN
                next_revision := pg_catalog.gen_random_uuid();
                INSERT INTO public.content_revisions(id,content_id,kind,revision_number) VALUES(next_revision,content.id,'problem',1);
                INSERT INTO public.review_legacy_publications(content_id,revision_id,problem_id,provenance,snapshot,testcase_object_key,testcase_version,testcase_count)
                    VALUES(content.id,next_revision,original.id,'pre-lifecycle-publication',expected,package.zip_object_key,package.version,package.test_count);
                UPDATE public.review_contents SET public_revision_id=next_revision WHERE id=content.id;
            END IF;
        END IF;
    END LOOP;
END $$;
SET CONSTRAINTS ALL IMMEDIATE;
COMMIT;
