-- Owning Problem migration from retained lifecycle source: 00007_review_legacy_publications.sql.
-- +goose Up
CREATE TABLE public.review_legacy_publications (
    content_id uuid PRIMARY KEY,
    revision_id uuid NOT NULL UNIQUE,
    problem_id bigint NOT NULL UNIQUE,
    provenance text NOT NULL CHECK (provenance='pre-lifecycle-publication'),
    snapshot jsonb NOT NULL CHECK (jsonb_typeof(snapshot)='object' AND snapshot ? 'problem' AND snapshot ? 'tags'
        AND jsonb_typeof(snapshot->'problem')='object' AND jsonb_typeof(snapshot->'tags')='array'),
    testcase_object_key text,
    testcase_version bigint,
    testcase_count bigint,
    captured_at timestamptz NOT NULL DEFAULT pg_catalog.clock_timestamp(),
    FOREIGN KEY (content_id,revision_id) REFERENCES public.content_revisions(content_id,id),
    FOREIGN KEY (content_id,problem_id) REFERENCES public.review_contents(id,problem_id),
    CHECK ((testcase_object_key IS NULL AND testcase_version IS NULL AND testcase_count IS NULL)
        OR (testcase_object_key IS NOT NULL AND octet_length(testcase_object_key)>0
            AND testcase_version IS NOT NULL AND testcase_version>0 AND testcase_count IS NOT NULL AND testcase_count>0))
);
-- Snapshot all canonical fields and all retained associated tags, including soft
-- deletion/visibility. UTC/ISO pins timestamp serialization; no raw testcase data.
-- +goose StatementBegin
CREATE FUNCTION public.review_legacy_snapshot(subject bigint) RETURNS jsonb
LANGUAGE sql STABLE SECURITY INVOKER SET search_path=pg_catalog SET TimeZone='UTC' SET DateStyle='ISO, YMD' AS $$
    SELECT jsonb_build_object('problem',to_jsonb(p),'tags',COALESCE(
        (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.id) FROM public.problem_tags pt
            JOIN public.tags t ON t.id=pt.tag_id WHERE pt.problem_id=p.id),'[]'::jsonb))
    FROM public.problems p WHERE p.id=subject
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION public.guard_review_legacy_publication() RETURNS trigger
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE content public.review_contents; original public.problems; package public.test_cases;
BEGIN
    IF NOT (SELECT pg_catalog.pg_has_role(current_user,c.relowner,'USAGE') FROM pg_catalog.pg_class c WHERE c.oid=TG_RELID) THEN
        RAISE EXCEPTION USING ERRCODE='42501', MESSAGE='legacy provenance requires migration owner';
    END IF;
    SELECT * INTO content FROM public.review_contents WHERE id=NEW.content_id;
    IF NOT FOUND OR content.kind<>'problem' OR content.problem_id IS DISTINCT FROM NEW.problem_id
       OR content.public_revision_id IS NOT NULL OR content.current_review_id IS NOT NULL OR content.draft_revision_id IS NOT NULL
       OR EXISTS (SELECT 1 FROM public.content_reviews WHERE content_id=NEW.content_id)
       OR NOT EXISTS (SELECT 1 FROM public.content_revisions WHERE id=NEW.revision_id AND content_id=NEW.content_id AND kind='problem' AND revision_number=1)
       OR EXISTS (SELECT 1 FROM public.content_revisions WHERE content_id=NEW.content_id AND id<>NEW.revision_id)
       OR EXISTS (SELECT 1 FROM public.problem_review_revisions WHERE revision_id=NEW.revision_id) THEN
        RAISE EXCEPTION 'invalid initial legacy content binding';
    END IF;
    SELECT * INTO original FROM public.problems WHERE id=NEW.problem_id;
    IF NOT FOUND OR original.id<=0 OR original.is_hidden IS DISTINCT FROM false OR original.track IS DISTINCT FROM 'dsa'
       OR original.author_id IS DISTINCT FROM content.author_id::text OR original.track IS DISTINCT FROM content.track
       OR NEW.snapshot IS DISTINCT FROM public.review_legacy_snapshot(NEW.problem_id) THEN
        RAISE EXCEPTION 'legacy snapshot does not match canonical stored publication';
    END IF;
    SELECT * INTO package FROM public.test_cases WHERE problem_id=NEW.problem_id;
    IF (NEW.testcase_object_key,NEW.testcase_version,NEW.testcase_count)
       IS DISTINCT FROM (package.zip_object_key,package.version,package.test_count) THEN
        RAISE EXCEPTION 'legacy testcase provenance does not match current metadata';
    END IF;
    NEW.captured_at := pg_catalog.clock_timestamp();
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER review_legacy_owner_insert BEFORE INSERT ON public.review_legacy_publications
    FOR EACH ROW EXECUTE FUNCTION public.guard_review_legacy_publication();
CREATE TRIGGER review_legacy_immutable BEFORE UPDATE OR DELETE ON public.review_legacy_publications
    FOR EACH ROW EXECUTE FUNCTION public.deny_review_revision_mutation();
CREATE TRIGGER review_legacy_no_truncate BEFORE TRUNCATE ON public.review_legacy_publications
    FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation();

-- Preserve every00005 identity/initial-pointer/live-edit/approval invariant.
-- The ONLY added path is an initial NULL→exact retained legacy revision before
-- any actual review history. Later replacements cannot roll back to legacy.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.guard_review_content_identity() RETURNS trigger
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
    IF TG_OP='DELETE' THEN RAISE EXCEPTION 'review content identity retained'; END IF;
    IF TG_OP='INSERT' THEN
        IF NEW.draft_revision_id IS NOT NULL OR NEW.public_revision_id IS NOT NULL OR NEW.current_review_id IS NOT NULL THEN
            RAISE EXCEPTION 'initial review pointers must be empty';
        END IF;
        RETURN NEW;
    END IF;
    IF (NEW.id,NEW.kind,NEW.problem_id,NEW.quiz_id,NEW.author_id,NEW.track)
       IS DISTINCT FROM (OLD.id,OLD.kind,OLD.problem_id,OLD.quiz_id,OLD.author_id,OLD.track) THEN
        RAISE EXCEPTION 'review content identity immutable';
    END IF;
    PERFORM 1 FROM public.review_author_admission_locks WHERE author_id=NEW.author_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'review content author lock missing'; END IF;
    IF NEW.draft_revision_id IS DISTINCT FROM OLD.draft_revision_id AND EXISTS (
        SELECT 1 FROM public.content_reviews WHERE content_id=NEW.id AND state IN ('precheck','pending','claimed')
    ) THEN RAISE EXCEPTION 'live submitted content cannot be edited'; END IF;
    IF NEW.public_revision_id IS DISTINCT FROM OLD.public_revision_id THEN
        IF NEW.public_revision_id IS NULL OR NOT (
            EXISTS (SELECT 1 FROM public.content_reviews r JOIN public.review_decisions d ON d.review_id=r.id
                WHERE r.content_id=NEW.id AND r.revision_id=NEW.public_revision_id AND r.state='decided' AND d.decision_type='approved')
            OR (OLD.public_revision_id IS NULL AND OLD.current_review_id IS NULL AND NEW.current_review_id IS NULL
                AND NOT EXISTS (SELECT 1 FROM public.content_reviews WHERE content_id=NEW.id)
                AND EXISTS (SELECT 1 FROM public.review_legacy_publications l
                    WHERE l.content_id=NEW.id AND l.revision_id=NEW.public_revision_id AND l.problem_id=NEW.problem_id
                      AND l.provenance='pre-lifecycle-publication'))
        ) THEN RAISE EXCEPTION 'published revision requires approved decision or initial immutable legacy provenance'; END IF;
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
-- No Down: retained private snapshot/object references need reviewed recovery.

SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='30s';
SET LOCAL idle_in_transaction_session_timeout='30s';
SET LOCAL TimeZone='UTC';
SET LOCAL DateStyle='ISO, YMD';
-- Backfill participates in this Goose transaction. Runtime credentials cannot
-- acquire the ownership or canonical-table locks required for the cutover.
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT pg_has_role(current_user,(SELECT relowner FROM pg_class WHERE oid='public.review_legacy_publications'::regclass),'USAGE')
       OR NOT pg_has_role(current_user,(SELECT relowner FROM pg_class WHERE oid='public.problems'::regclass),'USAGE') THEN
        RAISE EXCEPTION 'legacy backfill requires migration owner';
    END IF;
    IF NOT pg_try_advisory_xact_lock(11400007) THEN
        RAISE EXCEPTION 'legacy backfill already in progress';
    END IF;
END $$;
-- +goose StatementEnd
LOCK TABLE public.problems,public.problem_tags,public.tags,public.test_cases IN SHARE MODE;
LOCK TABLE public.review_author_admission_locks,public.review_contents,public.content_revisions,
    public.content_reviews,public.review_legacy_publications IN SHARE ROW EXCLUSIVE MODE;
-- +goose StatementBegin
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
-- +goose StatementEnd
SET CONSTRAINTS ALL IMMEDIATE;
