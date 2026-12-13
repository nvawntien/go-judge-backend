-- PREPARED, UNEXECUTED actual SQL tests; not runtime/grant/coverage acceptance.
-- Run via psql -X -v ON_ERROR_STOP=1 only in a separately authorized disposable
-- loopback review_lifecycle_test database with released Problem00001/00002 and
-- this change's00004 candidate installed. Never consumes a prior fixture grant.
-- Each test writes only transaction-local fixtures and the entire run rolls back.
BEGIN;
-- +goose StatementBegin
DO $$
BEGIN
    IF current_database() <> 'review_lifecycle_test' OR current_user <> 'problem_fixture'
       OR inet_server_addr() IS NULL OR NOT (inet_server_addr() <<= inet '127.0.0.0/8'
           OR inet_server_addr() = inet '::1') THEN
        RAISE EXCEPTION 'unexpected isolated lifecycle fixture identity';
    END IF;
    IF NOT pg_try_advisory_xact_lock(7900600) THEN
        RAISE EXCEPTION 'lifecycle fixture is already in use';
    END IF;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION pg_temp.review_expect_rejected(command text, expected_state text)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE rejected boolean := false;
BEGIN
    BEGIN
        EXECUTE command;
    EXCEPTION WHEN OTHERS THEN
        IF SQLSTATE <> expected_state THEN
            RAISE EXCEPTION 'unexpected lifecycle rejection classification';
        END IF;
        rejected := true;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'invalid lifecycle write unexpectedly succeeded';
    END IF;
END $$;
-- +goose StatementEnd

INSERT INTO public.quizzes(id, author_id, track) VALUES
('10000000-0000-4000-8000-000000000001', '20000000-0000-4000-8000-000000000001', 'dsa');
INSERT INTO public.review_contents(id, kind, quiz_id, author_id, track) VALUES
('30000000-0000-4000-8000-000000000001', 'quiz', '10000000-0000-4000-8000-000000000001',
 '20000000-0000-4000-8000-000000000001', 'dsa');
INSERT INTO public.content_revisions(id, content_id, kind, revision_number) VALUES
('40000000-0000-4000-8000-000000000001', '30000000-0000-4000-8000-000000000001', 'quiz', 1),
('40000000-0000-4000-8000-000000000002', '30000000-0000-4000-8000-000000000001', 'quiz', 2);
INSERT INTO public.quiz_revisions(revision_id, validator_revision, question, options, correct_option, explanation) VALUES
('40000000-0000-4000-8000-000000000001', 'quiz-v1', 'Question', ARRAY['A','B','C','D'], 1, 'Explanation');

-- NULL/multidimensional/shifted/duplicate/noncanonical payloads cannot be stored.
SELECT pg_temp.review_expect_rejected($q$INSERT INTO public.quiz_revisions VALUES
('40000000-0000-4000-8000-000000000002','quiz','quiz-v1','Q',ARRAY['A',NULL,'C','D'],1,'E')$q$, '23514');
SELECT pg_temp.review_expect_rejected($q$INSERT INTO public.quiz_revisions VALUES
('40000000-0000-4000-8000-000000000002','quiz','quiz-v1','Q',ARRAY[['A','B'],['C','D']],1,'E')$q$, '23514');
SELECT pg_temp.review_expect_rejected($q$INSERT INTO public.quiz_revisions VALUES
('40000000-0000-4000-8000-000000000002','quiz','quiz-v1','Q','[0:3]={A,B,C,D}'::text[],1,'E')$q$, '23514');
SELECT pg_temp.review_expect_rejected($q$INSERT INTO public.quiz_revisions VALUES
('40000000-0000-4000-8000-000000000002','quiz','quiz-v1','Q',ARRAY['A','A','C','D'],1,'E')$q$, '23514');
SELECT pg_temp.review_expect_rejected($q$INSERT INTO public.quiz_revisions VALUES
('40000000-0000-4000-8000-000000000002','quiz','quiz-v1','Q',ARRAY[U&'\2003A','B','C','D'],1,'E')$q$, '23514');
SELECT pg_temp.review_expect_rejected($q$INSERT INTO public.quiz_revisions VALUES
('40000000-0000-4000-8000-000000000002','quiz','quiz-v1',repeat('x',16385),ARRAY['A','B','C','D'],1,'E')$q$, '23514');
SELECT pg_temp.review_expect_rejected($q$INSERT INTO public.content_revisions VALUES
('40000000-0000-4000-8000-000000000003','30000000-0000-4000-8000-000000000001','problem',3)$q$, '23503');

-- Trigger checks use P0001 specifically, rather than crediting FK/privilege
-- rejection as proof the immutable row/statement trigger actually ran.
SELECT pg_temp.review_expect_rejected($q$UPDATE public.quiz_revisions SET question='replacement'$q$, 'P0001');
SELECT pg_temp.review_expect_rejected($q$DELETE FROM public.quiz_revisions$q$, 'P0001');
SELECT pg_temp.review_expect_rejected($q$TRUNCATE public.quiz_revisions$q$, 'P0001');
SELECT pg_temp.review_expect_rejected($q$UPDATE public.quizzes SET author_id='20000000-0000-4000-8000-000000000002'$q$, 'P0001');
UPDATE public.quizzes SET deleted_at = pg_catalog.clock_timestamp();
SELECT pg_temp.review_expect_rejected($q$UPDATE public.quizzes SET deleted_at=NULL$q$, 'P0001');
-- +goose StatementBegin
DO $$
BEGIN
    IF (SELECT question FROM public.quiz_revisions
        WHERE revision_id='40000000-0000-4000-8000-000000000001') <> 'Question' THEN
        RAISE EXCEPTION 'immutable payload changed';
    END IF;
    IF public.review_trim_text(U&'\0009\0085\00A0\1680\2003\2028\202F\205F\3000x\000D') <> 'x' THEN
        RAISE EXCEPTION 'Unicode normalization differs from Quiz v1';
    END IF;
END $$;
-- +goose StatementEnd
ROLLBACK;
