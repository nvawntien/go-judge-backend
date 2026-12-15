-- +goose Up
-- Only the active stream binding moves. Retain facts, offsets and sequence heads.
LOCK TABLE public.outbox_registry_versions, public.outbox_streams, public.outbox_facts, public.outbox_publications IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
DECLARE
 prior CONSTANT text := 'c5f2de99b36cd0eb7da3adee8a3aa057c9f4d0bcc7a0e2e7ededae2a834afd8b';
BEGIN
 IF NOT EXISTS (SELECT FROM public.outbox_registry_versions
                WHERE version='auth-account-v2' AND fingerprint=prior)
 OR EXISTS (SELECT FROM public.outbox_publications WHERE state <> 'PUBLISHED')
 OR EXISTS (SELECT FROM public.outbox_streams WHERE producer <> 'auth' OR kind <> 'user'
            OR mapping_version <> 'auth-account-v2' OR mapping_fingerprint <> prior) THEN
  RAISE EXCEPTION 'drain and verify Auth account registry before verification publication';
 END IF;
END $$;
-- +goose StatementEnd
INSERT INTO public.outbox_registry_versions(version,fingerprint)
VALUES ('auth-account-v3','2cb7353df8eb794a2171a144305d0c9152d1050075282251207c859ab3ee4a59');
UPDATE public.outbox_streams SET mapping_version='auth-account-v3',
 mapping_fingerprint='2cb7353df8eb794a2171a144305d0c9152d1050075282251207c859ab3ee4a59';

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'forward-only verification history'; END $$;
-- +goose StatementEnd
