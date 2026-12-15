-- UNPROMOTED problem_db candidate; reserves no Goose version. Requires00004/5.
-- Retained pre-lifecycle stored publication is NOT an Approved decision,
-- successful precheck, immutable dataset checksum/reference solution or event.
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
