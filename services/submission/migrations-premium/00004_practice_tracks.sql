-- +goose Up
-- NULL is retained for legacy submissions and Contest operations.
ALTER TABLE public.submissions
 DROP CONSTRAINT submissions_practice_track_check,
 ADD CONSTRAINT submissions_practice_track_supported CHECK (practice_track IN ('dsa','beyond-leetcode'));

-- +goose StatementBegin
CREATE FUNCTION public.guard_practice_classification() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
 IF NEW.practice_track IS DISTINCT FROM OLD.practice_track THEN
  RAISE EXCEPTION 'Practice classification is immutable' USING ERRCODE = '23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER submission_classification BEFORE UPDATE OF practice_track ON public.submissions
 FOR EACH ROW EXECUTE FUNCTION public.guard_practice_classification();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Retained practice classifications require forward recovery'; END $$;
-- +goose StatementEnd
