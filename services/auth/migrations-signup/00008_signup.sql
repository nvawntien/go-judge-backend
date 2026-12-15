-- +goose Up
-- Only the active stream binding moves. Retain facts, offsets and sequence heads.
LOCK TABLE public.outbox_registry_versions, public.outbox_streams, public.outbox_facts, public.outbox_publications IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
DECLARE
 prior CONSTANT text := '2cb7353df8eb794a2171a144305d0c9152d1050075282251207c859ab3ee4a59';
BEGIN
 IF NOT EXISTS (SELECT FROM public.outbox_registry_versions
                WHERE version='auth-account-v3' AND fingerprint=prior)
 OR EXISTS (SELECT FROM public.outbox_publications WHERE state <> 'PUBLISHED')
 OR EXISTS (SELECT FROM public.outbox_streams WHERE producer <> 'auth' OR kind <> 'user'
            OR mapping_version <> 'auth-account-v3' OR mapping_fingerprint <> prior) THEN
  RAISE EXCEPTION 'drain and verify Auth account registry before signup publication';
 END IF;
END $$;
-- +goose StatementEnd
INSERT INTO public.outbox_registry_versions(version,fingerprint)
VALUES ('auth-account-v4','c9563c490cba7209ccfd015d0f178cf68b12983cf38a36a75b2b2d0dc5583a70');
UPDATE public.outbox_streams SET mapping_version='auth-account-v4',
 mapping_fingerprint='c9563c490cba7209ccfd015d0f178cf68b12983cf38a36a75b2b2d0dc5583a70';

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'forward-only signup history'; END $$;
-- +goose StatementEnd
