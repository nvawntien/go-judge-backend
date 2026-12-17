-- +goose Up
CREATE TABLE public.quiz_difficulties (
    quiz_id uuid PRIMARY KEY REFERENCES public.quizzes(id),
    revision_id uuid NOT NULL UNIQUE REFERENCES public.quiz_revisions(revision_id),
    difficulty text NOT NULL CHECK (difficulty IN ('easy','medium','hard'))
);
CREATE TRIGGER quiz_grade_immutable BEFORE UPDATE OR DELETE ON public.quiz_difficulties
FOR EACH ROW EXECUTE FUNCTION public.deny_review_revision_mutation();
CREATE TRIGGER quiz_grade_no_truncate BEFORE TRUNCATE ON public.quiz_difficulties
FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation();
