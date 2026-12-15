-- +goose Up
CREATE TABLE analytics_receipts (
    source text NOT NULL,
    event_id uuid NOT NULL,
    fingerprint bytea NOT NULL CHECK(octet_length(fingerprint)=32),
    PRIMARY KEY (source,event_id)
);
CREATE TABLE analytics_activity (
    kind text NOT NULL CHECK(kind IN ('practice','competition','quiz','registration','node','signup','verified','grant')),
    identity_key text NOT NULL,
    account_id uuid NOT NULL,
    at_utc timestamptz NOT NULL CHECK(isfinite(at_utc)),
    track text NOT NULL CHECK(track IN ('','dsa','beyond-leetcode')),
    CHECK ((kind IN ('practice','competition','quiz'))=(track<>'')),
    PRIMARY KEY(kind,identity_key)
);
CREATE INDEX activity_by_time ON analytics_activity(at_utc,account_id);
CREATE INDEX activity_by_user ON analytics_activity(account_id,at_utc);
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Analytics history requires forward recovery'; END $$;
-- +goose StatementEnd
