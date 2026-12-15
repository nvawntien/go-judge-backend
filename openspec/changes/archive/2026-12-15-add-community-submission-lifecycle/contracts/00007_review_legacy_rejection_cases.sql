-- PREPARED EXPECTED-FAIL invocation, NOT EXECUTED. Dedicated disposable fixture
-- after positive acceptance setup; parent must verify SETUP_COMPLETE plus the
-- exact expected backfill error (not merely any nonzero exit), then restore/drop
-- the owned fixture. Example psql -X -v ON_ERROR_STOP=1 -v legacy_case=bad-author.
-- Finite case selection is fixture data only, never runtime authority/policy.
BEGIN;
SELECT pg_catalog.set_config('astracode.legacy_rejection_case', :'legacy_case', true);
DO $$ BEGIN
    IF current_database()<>'review_lifecycle_test' OR current_user<>'problem_fixture'
       OR inet_server_addr() IS NULL OR NOT (inet_server_addr() << inet '127.0.0.0/8' OR inet_server_addr()='::1'::inet)
    THEN RAISE EXCEPTION 'refusing unexpected legacy negative fixture'; END IF;
    IF NOT pg_try_advisory_xact_lock(11400007) THEN RAISE EXCEPTION 'legacy negative fixture in use'; END IF;
    IF NOT EXISTS (SELECT 1 FROM public.review_legacy_publications WHERE problem_id=900000071) THEN
        RAISE EXCEPTION 'positive legacy setup prerequisite missing'; END IF;
    CASE current_setting('astracode.legacy_rejection_case')
      WHEN 'bad-author' THEN UPDATE public.problems SET author_id='not-a-uuid' WHERE id=900000071;
      WHEN 'null-visibility' THEN UPDATE public.problems SET is_hidden=NULL WHERE id=900000071;
      WHEN 'mismatched-owner' THEN UPDATE public.problems SET author_id='66666666-6666-4666-8666-666666666666' WHERE id=900000071;
      WHEN 'changed-snapshot' THEN UPDATE public.problems SET title='Changed after immutable capture' WHERE id=900000071;
      WHEN 'changed-package' THEN UPDATE public.test_cases SET zip_object_key='fixture/changed-package.zip' WHERE problem_id=900000071;
      WHEN 'invalid-package-version' THEN UPDATE public.test_cases SET version=0 WHERE problem_id=900000071;
      WHEN 'published-became-hidden' THEN UPDATE public.problems SET is_hidden=true WHERE id=900000071;
      WHEN 'nonpositive-problem-id' THEN
        INSERT INTO public.problems(id,title_slug,title,description,difficulty,time_limit,memory_limit,author_id,is_hidden,track)
        VALUES(-900000074,'legacy-fixture-negative-id','Negative ID','Fixture','easy',1,128,'55555555-5555-4555-8555-555555555555',true,'dsa');
      ELSE RAISE EXCEPTION 'unsupported legacy rejection case';
    END CASE;
END $$;
COMMIT;
\echo LEGACY_REJECTION_SETUP_COMPLETE
\ir 00007_review_legacy_backfill.sql
-- Reaching here is NOT an expected negative result; harness must reject it.
DO $$ BEGIN RAISE EXCEPTION 'UNEXPECTED_LEGACY_BACKFILL_SUCCESS'; END $$;
