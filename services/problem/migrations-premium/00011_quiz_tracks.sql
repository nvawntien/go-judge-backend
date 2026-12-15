-- +goose Up
-- Keep Problem drafts restricted until their package and publication cutover.
ALTER TABLE public.quizzes
 DROP CONSTRAINT quizzes_track_check,
 ADD CONSTRAINT quizzes_track_supported CHECK (track IN ('dsa','beyond-leetcode'));
ALTER TABLE public.review_contents
 DROP CONSTRAINT review_contents_track_check,
 ADD CONSTRAINT review_contents_track_supported CHECK (
   track = 'dsa' OR (kind = 'quiz' AND track = 'beyond-leetcode')
 );
ALTER TABLE public.quiz_evaluation_attempts
 DROP CONSTRAINT quiz_evaluation_attempts_track_check,
 ADD CONSTRAINT quiz_evaluation_attempts_track_supported CHECK (track IN ('dsa','beyond-leetcode'));
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Retained quiz tracks require forward recovery'; END $$;
-- +goose StatementEnd
