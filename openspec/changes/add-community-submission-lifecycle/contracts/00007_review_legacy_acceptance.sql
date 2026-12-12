-- PREPARED, NOT EXECUTED. psql -X -v ON_ERROR_STOP=1, separately authorized
-- exact isolated fixture/source. Requires released00001/2+candidates00004/5/7.
-- This test commits setup/backfill rows solely in its disposable owned database;
-- the approved parent supervisor must destroy the entire fixture afterwards.
BEGIN;
DO $$ BEGIN
    IF current_database()<>'review_lifecycle_test' OR current_user<>'problem_fixture'
       OR inet_server_addr() IS NULL OR NOT (inet_server_addr() << inet '127.0.0.0/8' OR inet_server_addr()='::1'::inet)
    THEN RAISE EXCEPTION 'refusing unexpected legacy acceptance fixture'; END IF;
    IF NOT pg_try_advisory_xact_lock(11400007) THEN RAISE EXCEPTION 'legacy acceptance fixture in use'; END IF;
END $$;
INSERT INTO public.problems(id,title_slug,title,description,difficulty,time_limit,memory_limit,author_id,is_hidden,track,deleted_at)
 VALUES (900000071,'legacy-fixture-published','Legacy published','Statement','easy',1,128,'55555555-5555-4555-8555-555555555555',false,'dsa',NULL),
 (900000072,'legacy-fixture-hidden','Legacy hidden','Draft','easy',1,128,'55555555-5555-4555-8555-555555555555',true,'dsa',NULL),
 (900000073,'legacy-fixture-deleted','Legacy deleted','Deleted statement','easy',1,128,'55555555-5555-4555-8555-555555555555',false,'dsa',clock_timestamp());
INSERT INTO public.tags(id,name,slug,is_active,deleted_at) VALUES(900000071,'Retained tag','legacy-fixture-tag',false,clock_timestamp());
INSERT INTO public.problem_tags(problem_id,tag_id) VALUES(900000071,900000071);
INSERT INTO public.test_cases(id,problem_id,zip_object_key,test_count,version) VALUES(900000071,900000071,'fixture/actual-old-package.zip',3,7);
COMMIT;
\ir 00007_review_legacy_backfill.sql
CREATE TEMP TABLE legacy_identity_before ON COMMIT PRESERVE ROWS AS
 SELECT l.* FROM public.review_legacy_publications l WHERE problem_id IN (900000071,900000073);
\ir 00007_review_legacy_backfill.sql
BEGIN;
DO $$ BEGIN
    IF (SELECT count(*) FROM public.review_contents WHERE problem_id IN (900000071,900000072,900000073))<>3 THEN
        RAISE EXCEPTION 'not every canonical Problem has an anchor'; END IF;
    IF (SELECT count(*) FROM public.review_legacy_publications WHERE problem_id IN (900000071,900000072,900000073))<>2 THEN
        RAISE EXCEPTION 'hidden draft fabricated publication or deleted publication lost'; END IF;
    IF EXISTS (SELECT * FROM legacy_identity_before EXCEPT SELECT * FROM public.review_legacy_publications)
       OR EXISTS (SELECT l.* FROM public.review_legacy_publications l WHERE problem_id IN (900000071,900000073) EXCEPT SELECT * FROM legacy_identity_before) THEN
        RAISE EXCEPTION 'same-source rerun changed retained identity/time/snapshot'; END IF;
    IF NOT EXISTS (SELECT 1 FROM public.review_legacy_publications WHERE problem_id=900000071
       AND testcase_object_key='fixture/actual-old-package.zip' AND testcase_version=7 AND testcase_count=3
       AND jsonb_array_length(snapshot->'tags')=1 AND snapshot#>>'{tags,0,slug}'='legacy-fixture-tag') THEN
        RAISE EXCEPTION 'actual testcase or retained tag provenance missing'; END IF;
    IF NOT EXISTS (SELECT 1 FROM public.review_legacy_publications WHERE problem_id=900000073 AND snapshot#>'{problem,deleted_at}' <> 'null'::jsonb
       AND testcase_object_key IS NULL AND testcase_version IS NULL AND testcase_count IS NULL) THEN
        RAISE EXCEPTION 'deleted or absent-package provenance fabricated'; END IF;
    IF EXISTS (SELECT 1 FROM public.content_reviews r JOIN public.review_contents c ON c.id=r.content_id WHERE c.problem_id IN (900000071,900000072,900000073))
       OR EXISTS (SELECT 1 FROM public.problem_review_revisions r JOIN public.review_contents c ON c.id=r.content_id WHERE c.problem_id IN (900000071,900000072,900000073))
       OR EXISTS (SELECT 1 FROM public.problem_testcase_revisions WHERE problem_id IN (900000071,900000072,900000073)) THEN
        RAISE EXCEPTION 'legacy source fabricated review/precheck/dataset/solution authority'; END IF;
END $$;
DO $$ DECLARE command text; caught boolean; BEGIN
    FOREACH command IN ARRAY ARRAY[
      $q$UPDATE public.review_legacy_publications SET snapshot='{}'::jsonb WHERE problem_id=900000071$q$,
      $q$DELETE FROM public.review_legacy_publications WHERE problem_id=900000071$q$,
      $q$TRUNCATE public.review_legacy_publications$q$,
      $q$UPDATE public.review_contents SET public_revision_id=NULL WHERE problem_id=900000071$q$,
      $q$UPDATE public.review_contents SET author_id='66666666-6666-4666-8666-666666666666' WHERE problem_id=900000071$q$,
      $q$INSERT INTO public.review_contents(id,kind,problem_id,author_id,track,public_revision_id) SELECT '77777777-7777-4777-8777-777777777777','problem',900000071,author_id,track,public_revision_id FROM public.review_contents WHERE problem_id=900000071$q$
    ] LOOP
        caught:=false;
        BEGIN EXECUTE command;
        EXCEPTION WHEN SQLSTATE 'P0001' THEN caught:=true; END;
        IF NOT caught THEN RAISE EXCEPTION 'legacy immutable/pointer negative accepted'; END IF;
    END LOOP;
END $$;
-- Owner cannot promote a hidden row by labeling it a legacy publication.
DO $$ DECLARE content uuid; revision uuid:=gen_random_uuid(); caught boolean:=false; BEGIN
    SELECT id INTO content FROM public.review_contents WHERE problem_id=900000072;
    BEGIN
        INSERT INTO public.content_revisions(id,content_id,kind,revision_number) VALUES(revision,content,'problem',1);
        INSERT INTO public.review_legacy_publications(content_id,revision_id,problem_id,provenance,snapshot)
          VALUES(content,revision,900000072,'pre-lifecycle-publication',public.review_legacy_snapshot(900000072));
    EXCEPTION WHEN SQLSTATE 'P0001' THEN caught:=true; END;
    IF NOT caught THEN RAISE EXCEPTION 'hidden draft acquired fabricated legacy publication'; END IF;
END $$;
-- Fresh owner fixture proves snapshot/package validation and real DB capture
-- time; these extra rows are rolled back with the surrounding test transaction.
DO $$ DECLARE content uuid:=gen_random_uuid(); revision uuid:=gen_random_uuid();
    caught boolean; sampled_before timestamptz; sampled_after timestamptz; captured timestamptz;
BEGIN
    INSERT INTO public.problems(id,title_slug,title,description,difficulty,time_limit,memory_limit,author_id,is_hidden,track)
      VALUES(900000075,'legacy-fixture-capture-clock','Capture fixture','Fixture','easy',1,128,'55555555-5555-4555-8555-555555555555',false,'dsa');
    INSERT INTO public.review_contents(id,kind,problem_id,author_id,track)
      VALUES(content,'problem',900000075,'55555555-5555-4555-8555-555555555555','dsa');
    INSERT INTO public.content_revisions(id,content_id,kind,revision_number) VALUES(revision,content,'problem',1);
    caught:=false;
    BEGIN
      INSERT INTO public.review_legacy_publications(content_id,revision_id,problem_id,provenance,snapshot)
        VALUES(content,revision,900000075,'pre-lifecycle-publication','{}'::jsonb);
    EXCEPTION WHEN SQLSTATE 'P0001' THEN caught:=true; END;
    IF NOT caught THEN RAISE EXCEPTION 'owner fabricated canonical snapshot'; END IF;
    caught:=false;
    BEGIN
      INSERT INTO public.review_legacy_publications(content_id,revision_id,problem_id,provenance,snapshot,testcase_object_key,testcase_version,testcase_count)
        VALUES(content,revision,900000075,'pre-lifecycle-publication',public.review_legacy_snapshot(900000075),'fixture/fabricated.zip',1,1);
    EXCEPTION WHEN SQLSTATE 'P0001' THEN caught:=true; END;
    IF NOT caught THEN RAISE EXCEPTION 'owner fabricated testcase metadata'; END IF;
    sampled_before:=clock_timestamp();
    INSERT INTO public.review_legacy_publications(content_id,revision_id,problem_id,provenance,snapshot,captured_at)
      VALUES(content,revision,900000075,'pre-lifecycle-publication',public.review_legacy_snapshot(900000075),'2000-01-01'::timestamptz)
      RETURNING captured_at INTO captured;
    sampled_after:=clock_timestamp();
    IF captured<sampled_before OR captured>sampled_after THEN RAISE EXCEPTION 'capture time was caller controlled'; END IF;
    UPDATE public.review_contents SET public_revision_id=revision WHERE id=content;
END $$;
SET CONSTRAINTS ALL IMMEDIATE;
ROLLBACK;
