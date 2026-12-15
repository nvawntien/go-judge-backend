-- +goose Up
CREATE TABLE public.review_reference_dispatches (
    attempt_id uuid PRIMARY KEY CHECK (attempt_id <> '00000000-0000-0000-0000-000000000000'),
    review_id uuid NOT NULL UNIQUE REFERENCES public.content_reviews(id),
    binding jsonb NOT NULL CHECK (jsonb_typeof(binding) = 'object'),
    digest text NOT NULL CHECK (digest ~ '^[0-9a-f]{64}$'),
    deadline timestamptz NOT NULL,
    CHECK (binding ?& ARRAY['AttemptID','ReviewID'] AND binding->>'AttemptID'=attempt_id::text AND binding->>'ReviewID'=review_id::text)
);
CREATE INDEX review_reference_deadline ON public.review_reference_dispatches(deadline,attempt_id);
CREATE TABLE public.review_reference_claims (
    attempt_id uuid PRIMARY KEY REFERENCES public.review_reference_dispatches(attempt_id),
    claimed_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TRIGGER reference_dispatch_immutable BEFORE UPDATE OR DELETE ON public.review_reference_dispatches
FOR EACH ROW EXECUTE FUNCTION public.deny_review_revision_mutation();
CREATE TRIGGER reference_dispatch_no_truncate BEFORE TRUNCATE ON public.review_reference_dispatches
FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation();
CREATE TRIGGER reference_claim_immutable BEFORE UPDATE OR DELETE ON public.review_reference_claims
FOR EACH ROW EXECUTE FUNCTION public.deny_review_revision_mutation();
CREATE TRIGGER reference_claim_no_truncate BEFORE TRUNCATE ON public.review_reference_claims
FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation();

-- A generic staff visibility change must not publish an unapproved draft.
-- The owning decision sets the approved pointer before flipping visibility.
-- +goose StatementBegin
CREATE FUNCTION public.guard_coding_publication() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.is_hidden IS NOT TRUE AND OLD.is_hidden IS TRUE AND EXISTS (
        SELECT FROM public.review_contents c
        JOIN public.problem_review_revisions pr ON pr.content_id=c.id
        WHERE c.problem_id=NEW.id AND c.public_revision_id IS NULL
    ) THEN
        RAISE EXCEPTION 'Coding approval required' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER coding_publication_guard BEFORE UPDATE OF is_hidden ON public.problems
FOR EACH ROW EXECUTE FUNCTION public.guard_coding_publication();
