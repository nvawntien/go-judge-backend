-- +goose Up
ALTER TABLE public.users ADD COLUMN premium_until timestamptz;
ALTER TABLE public.users ADD CONSTRAINT users_premium_until_finite
    CHECK (premium_until IS NULL OR (isfinite(premium_until) AND premium_until >= '1970-01-01 00:00:01+00'));

CREATE TABLE public.membership_audit (
    id uuid PRIMARY KEY,
    request_id uuid NOT NULL,
    actor_id uuid NOT NULL,
    user_id uuid NOT NULL,
    action text NOT NULL CHECK (action IN ('checkout', 'grant', 'revoke')),
    previous_premium_until timestamptz,
    premium_until timestamptz,
    created_at timestamptz NOT NULL,
    CONSTRAINT membership_audit_request UNIQUE (actor_id, request_id),
    CONSTRAINT membership_audit_expiries CHECK (
        (previous_premium_until IS NULL OR isfinite(previous_premium_until)) AND
        (premium_until IS NULL OR isfinite(premium_until))
    )
);
CREATE INDEX membership_audit_user_created ON public.membership_audit(user_id, created_at DESC);

-- +goose StatementBegin
CREATE FUNCTION public.reject_membership_audit_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'membership audit records are append-only';
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER membership_audit_append_only BEFORE UPDATE OR DELETE ON public.membership_audit
    FOR EACH ROW EXECUTE FUNCTION public.reject_membership_audit_mutation();

-- +goose Down
-- Destructive downgrade requires an explicit empty-membership boundary.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.membership_audit) OR
       EXISTS (SELECT 1 FROM public.users WHERE premium_until IS NOT NULL) THEN
        RAISE EXCEPTION 'membership data exists; use a forward fix';
    END IF;
END;
$$;
-- +goose StatementEnd
DROP TABLE public.membership_audit;
DROP FUNCTION public.reject_membership_audit_mutation();
ALTER TABLE public.users DROP CONSTRAINT users_premium_until_finite;
ALTER TABLE public.users DROP COLUMN premium_until;
