-- +goose Up
-- The supported-track constraint from 00002 stays in force.
ALTER TABLE public.problems DROP CONSTRAINT problems_track_dsa_only;
ALTER TABLE public.review_contents
 DROP CONSTRAINT review_contents_track_supported,
 ADD CONSTRAINT review_contents_track_supported CHECK (track IN ('dsa','beyond-leetcode'));

-- +goose StatementBegin
CREATE FUNCTION public.guard_content_classification() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
 IF (NEW.track, NEW.author_id) IS DISTINCT FROM (OLD.track, OLD.author_id) THEN
  RAISE EXCEPTION 'Content classification and author are immutable' USING ERRCODE = '23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER problem_classification BEFORE UPDATE OF track,author_id ON public.problems
 FOR EACH ROW EXECUTE FUNCTION public.guard_content_classification();
CREATE TRIGGER quiz_classification BEFORE UPDATE OF track,author_id ON public.quizzes
 FOR EACH ROW EXECUTE FUNCTION public.guard_content_classification();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Retained content classifications require forward recovery'; END $$;
-- +goose StatementEnd
