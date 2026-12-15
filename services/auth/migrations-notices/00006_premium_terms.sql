-- +goose Up
-- The previous relay must drain before the fenced upgrade. Never rebind facts.
LOCK TABLE public.outbox_streams, public.outbox_facts, public.outbox_publications IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS(SELECT FROM public.outbox_publications WHERE state <> 'PUBLISHED')
 OR EXISTS(SELECT FROM public.outbox_streams WHERE producer <> 'auth' OR kind <> 'user'
 OR mapping_version <> 'auth-follow-v1'
 OR mapping_fingerprint <> '8aeb101f0621d8da4d38ef7905502f933dc755cec658e27103d6bd9c6810c927') THEN
  RAISE EXCEPTION 'drain and verify Auth follow registry before activation';
 END IF;
END $$;
-- +goose StatementEnd
INSERT INTO public.outbox_registry_versions(version,fingerprint)
VALUES ('auth-account-v2','c5f2de99b36cd0eb7da3adee8a3aa057c9f4d0bcc7a0e2e7ededae2a834afd8b');
UPDATE public.outbox_streams SET mapping_version='auth-account-v2',
 mapping_fingerprint='c5f2de99b36cd0eb7da3adee8a3aa057c9f4d0bcc7a0e2e7ededae2a834afd8b';

CREATE TABLE public.premium_terms(
 user_id uuid PRIMARY KEY REFERENCES public.users(id),
 term_id uuid NOT NULL UNIQUE REFERENCES public.membership_audit(id),
 expires_at timestamptz CHECK(isfinite(expires_at)),
 reminded boolean NOT NULL DEFAULT false,
 expired boolean NOT NULL DEFAULT false,
 CHECK(expires_at IS NOT NULL OR NOT (reminded OR expired))
);
CREATE INDEX premium_deadline ON public.premium_terms(expires_at) WHERE NOT expired AND expires_at IS NOT NULL;
-- Adopt only active terms with an unambiguous matching audit. Do not emit past grants.
INSERT INTO public.premium_terms(user_id,term_id,expires_at)
SELECT u.id,(array_agg(a.id))[1],u.premium_until
FROM public.users u JOIN public.membership_audit a ON a.user_id=u.id AND a.premium_until=u.premium_until
WHERE u.premium_until>transaction_timestamp() AND a.action IN ('grant','checkout')
GROUP BY u.id,u.premium_until HAVING count(*)=1;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'forward-only premium terms'; END $$;
-- +goose StatementEnd
