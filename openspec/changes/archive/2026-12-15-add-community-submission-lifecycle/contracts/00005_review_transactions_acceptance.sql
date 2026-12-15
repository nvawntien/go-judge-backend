-- PREPARED ONLY, NOT EXECUTED. Separately authorized isolated loopback fixture
-- with released Problem00001/00002 and candidates00004/00005 required.
-- Invoke psql -X -v ON_ERROR_STOP=1; synthetic receipt bytes are test-only,
-- never accepted external authority. All fixture rows roll back.
BEGIN;
DO $$ BEGIN
    IF current_database()<>'review_lifecycle_test' OR current_user<>'problem_fixture'
       OR inet_server_addr() IS NULL OR NOT (inet_server_addr() << inet '127.0.0.0/8' OR inet_server_addr()='::1'::inet)
    THEN RAISE EXCEPTION 'refusing unexpected fixture'; END IF;
    IF NOT pg_try_advisory_xact_lock(11400005) THEN RAISE EXCEPTION 'fixture already in use'; END IF;
END $$;
INSERT INTO public.review_author_admission_locks VALUES ('55555555-5555-4555-8555-555555555555');
INSERT INTO public.quizzes(id,author_id,track) VALUES
 ('11111111-1111-4111-8111-111111111111','55555555-5555-4555-8555-555555555555','dsa');
INSERT INTO public.review_contents(id,kind,quiz_id,author_id,track) VALUES
 ('11111111-1111-4111-8111-111111111112','quiz','11111111-1111-4111-8111-111111111111','55555555-5555-4555-8555-555555555555','dsa');
INSERT INTO public.content_revisions(id,content_id,kind,revision_number) VALUES
 ('11111111-1111-4111-8111-111111111113','11111111-1111-4111-8111-111111111112','quiz',1);
INSERT INTO public.quiz_revisions(revision_id,validator_revision,question,options,correct_option,explanation) VALUES
 ('11111111-1111-4111-8111-111111111113','quiz-v1','fixture question',ARRAY['a','b','c','d'],1,'fixture explanation');
INSERT INTO public.content_reviews(id,content_id,revision_id,author_id,kind,validator_revision,admission_id,state,submitted_at) VALUES
 ('11111111-1111-4111-8111-111111111114','11111111-1111-4111-8111-111111111112','11111111-1111-4111-8111-111111111113',
  '55555555-5555-4555-8555-555555555555','quiz','quiz-v1','11111111-1111-4111-8111-111111111115','precheck',clock_timestamp());
INSERT INTO public.review_admissions(id,review_id,content_id,revision_id,author_id,auth_receipt,submission_receipt,track_receipt,observed_at,valid_until) VALUES
 ('11111111-1111-4111-8111-111111111115','11111111-1111-4111-8111-111111111114','11111111-1111-4111-8111-111111111112','11111111-1111-4111-8111-111111111113',
  '55555555-5555-4555-8555-555555555555',decode('01','hex'),decode('02','hex'),decode('03','hex'),clock_timestamp()-interval '1 minute',clock_timestamp()+interval '1 minute');
UPDATE public.review_contents SET current_review_id='11111111-1111-4111-8111-111111111114' WHERE id='11111111-1111-4111-8111-111111111112';
INSERT INTO public.review_reservations VALUES ('11111111-1111-4111-8111-111111111114','55555555-5555-4555-8555-555555555555',1);
SET CONSTRAINTS ALL IMMEDIATE;
SET CONSTRAINTS ALL DEFERRED;
DO $$ DECLARE command text; caught boolean; BEGIN
    FOREACH command IN ARRAY ARRAY[
      $q$DELETE FROM public.review_reservations WHERE review_id='11111111-1111-4111-8111-111111111114'$q$,
      $q$UPDATE public.review_reservations SET slot=2$q$,
      $q$UPDATE public.review_contents SET current_review_id=NULL$q$,
      $q$INSERT INTO public.review_contents(id,kind,quiz_id,author_id,track,current_review_id) VALUES ('88888888-8888-4888-8888-888888888888','quiz','11111111-1111-4111-8111-111111111111','55555555-5555-4555-8555-555555555555','dsa','11111111-1111-4111-8111-111111111114')$q$,
      $q$INSERT INTO public.content_reviews(id,content_id,revision_id,author_id,kind,validator_revision,admission_id,state,submitted_at,pending_at,successful_precheck_id) VALUES ('88888888-8888-4888-8888-888888888888','11111111-1111-4111-8111-111111111112','11111111-1111-4111-8111-111111111113','55555555-5555-4555-8555-555555555555','quiz','quiz-v1','11111111-1111-4111-8111-111111111115','pending',clock_timestamp(),clock_timestamp(),'11111111-1111-4111-8111-111111111116')$q$,
      $q$UPDATE public.content_reviews SET pending_at=clock_timestamp()$q$,
      $q$UPDATE public.content_reviews SET successful_precheck_id='11111111-1111-4111-8111-111111111116'$q$,
      $q$UPDATE public.content_reviews SET terminal_precheck_id='11111111-1111-4111-8111-111111111116'$q$,
      $q$UPDATE public.content_reviews SET claimed_by='66666666-6666-4666-8666-666666666666',claimed_at=clock_timestamp()$q$,
      $q$INSERT INTO public.review_commands VALUES ('88888888-8888-4888-8888-888888888888','55555555-5555-4555-8555-555555555555','55555555-5555-4555-8555-555555555555','11111111-1111-4111-8111-111111111112','11111111-1111-4111-8111-111111111113','unknown',repeat('a',64),'88888888-8888-4888-8888-888888888889')$q$, 
      $q$UPDATE public.review_contents SET public_revision_id='11111111-1111-4111-8111-111111111113'$q$,
      $q$UPDATE public.review_contents SET author_id='66666666-6666-4666-8666-666666666666'$q$,
      $q$UPDATE public.content_reviews SET state='pending',pending_at=clock_timestamp()$q$,
      $q$UPDATE public.content_reviews SET revision_id='11111111-1111-4111-8111-111111111119'$q$,
      $q$UPDATE public.review_admissions SET auth_receipt=decode('00','hex')$q$,
      $q$DELETE FROM public.review_admissions$q$,
      $q$TRUNCATE public.review_commands$q$
    ] LOOP
        caught := false;
        BEGIN
            EXECUTE command;
            SET CONSTRAINTS ALL IMMEDIATE;
        EXCEPTION WHEN SQLSTATE 'P0001' OR check_violation OR foreign_key_violation THEN caught := true;
        END;
        SET CONSTRAINTS ALL DEFERRED;
        IF NOT caught THEN RAISE EXCEPTION 'negative lifecycle write unexpectedly accepted'; END IF;
    END LOOP;
END $$;
-- An infrastructure result does not become a failed content verdict or release.
INSERT INTO public.review_prechecks(id,attempt_id,review_id,content_id,revision_id,outcome,validator_revision,authority_receipt,completed_at) VALUES
 ('11111111-1111-4111-8111-111111111116','11111111-1111-4111-8111-111111111117','11111111-1111-4111-8111-111111111114',
 '11111111-1111-4111-8111-111111111112','11111111-1111-4111-8111-111111111113','infrastructure','quiz-v1',decode('04','hex'),clock_timestamp());
DO $$ DECLARE caught boolean := false; BEGIN
    BEGIN
        UPDATE public.content_reviews SET state='precheck_failed',terminal_precheck_id='11111111-1111-4111-8111-111111111116';
        DELETE FROM public.review_reservations;
        SET CONSTRAINTS ALL IMMEDIATE;
    EXCEPTION WHEN SQLSTATE 'P0001' THEN caught := true;
    END;
    SET CONSTRAINTS ALL DEFERRED;
    IF NOT caught THEN RAISE EXCEPTION 'infrastructure uncertainty released reservation'; END IF;
END $$;
INSERT INTO public.review_prechecks(id,attempt_id,review_id,content_id,revision_id,outcome,validator_revision,authority_receipt,completed_at) VALUES
 ('11111111-1111-4111-8111-111111111118','11111111-1111-4111-8111-111111111119','11111111-1111-4111-8111-111111111114',
 '11111111-1111-4111-8111-111111111112','11111111-1111-4111-8111-111111111113','passed','quiz-v1',decode('05','hex'),clock_timestamp());
UPDATE public.content_reviews SET state='pending',pending_at='2000-01-01'::timestamptz,successful_precheck_id='11111111-1111-4111-8111-111111111118';
SET CONSTRAINTS ALL IMMEDIATE;
SET CONSTRAINTS ALL DEFERRED;
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM public.content_reviews WHERE state='pending' AND pending_at < submitted_at) THEN
        RAISE EXCEPTION 'caller backdated Pending';
    END IF;
END $$;
UPDATE public.content_reviews SET state='claimed',claimed_by='66666666-6666-4666-8666-666666666666',claimed_at=clock_timestamp();
SET CONSTRAINTS ALL IMMEDIATE;
SET CONSTRAINTS ALL DEFERRED;
DO $$ DECLARE command text; caught boolean; BEGIN
    FOREACH command IN ARRAY ARRAY[
      $q$UPDATE public.content_reviews SET claimed_by='77777777-7777-4777-8777-777777777777'$q$,
      $q$UPDATE public.content_reviews SET claimed_at=clock_timestamp()+interval '1 minute'$q$,
      $q$UPDATE public.content_reviews SET pending_at='2000-01-01'::timestamptz$q$,
      $q$INSERT INTO public.review_decisions(id,review_id,content_id,revision_id,decided_by,decision_type,category,reason,decided_at) VALUES ('88888888-8888-4888-8888-888888888888','11111111-1111-4111-8111-111111111114','11111111-1111-4111-8111-111111111112','11111111-1111-4111-8111-111111111113','66666666-6666-4666-8666-666666666666','rejected','unknown','fixture',clock_timestamp())$q$
    ] LOOP
      caught := false;
      BEGIN EXECUTE command;
      EXCEPTION WHEN SQLSTATE 'P0001' OR check_violation THEN caught := true; END;
      IF NOT caught THEN RAISE EXCEPTION 'claim/category negative accepted'; END IF;
    END LOOP;
END $$;
INSERT INTO public.review_decisions(id,review_id,content_id,revision_id,decided_by,decision_type,decided_at) VALUES
 ('22222222-2222-4222-8222-222222222222','11111111-1111-4111-8111-111111111114','11111111-1111-4111-8111-111111111112',
 '11111111-1111-4111-8111-111111111113','66666666-6666-4666-8666-666666666666','approved',clock_timestamp());
UPDATE public.content_reviews SET state='decided';
DELETE FROM public.review_reservations;
UPDATE public.review_contents SET public_revision_id='11111111-1111-4111-8111-111111111113';
SET CONSTRAINTS ALL IMMEDIATE;
ROLLBACK;
