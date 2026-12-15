-- +goose Up
CREATE TABLE premium_mail (
    inbox_id uuid PRIMARY KEY REFERENCES inbox_items(id),
    recipient_id uuid NOT NULL REFERENCES recipient_state(recipient_id),
    term_id uuid NOT NULL,
    notice text NOT NULL CHECK(notice IN ('granted','extended','expiring','expired')),
    expires_at timestamptz NOT NULL CHECK(isfinite(expires_at)),
    attempt_id uuid UNIQUE,
    owner_id uuid,
    outcome text CHECK(outcome IN ('suppressed','transient_not_accepted','permanent_not_accepted','relay_accepted','indeterminate')),
    CHECK ((attempt_id IS NULL) = (owner_id IS NULL)),
    CHECK (attempt_id IS NOT NULL OR outcome IS NULL)
);
CREATE UNIQUE INDEX premium_mail_effect ON premium_mail
 (recipient_id,term_id,(CASE WHEN notice='extended' THEN 'granted' ELSE notice END));
CREATE INDEX premium_mail_pending ON premium_mail(inbox_id) WHERE attempt_id IS NULL;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'retain Premium mail outcomes for forward recovery'; END $$;
-- +goose StatementEnd
