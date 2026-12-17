-- +goose Up
CREATE TABLE contest_tab_switches (
  contest_id uuid NOT NULL,
  user_id uuid NOT NULL,
  event_id uuid NOT NULL,
  ordinal smallint NOT NULL CHECK (ordinal BETWEEN 1 AND 3),
  recorded_at timestamptz NOT NULL,
  PRIMARY KEY (contest_id, user_id, ordinal),
  UNIQUE (contest_id, user_id, event_id),
  FOREIGN KEY (contest_id, user_id) REFERENCES contest_registrations (contest_id, user_id)
);

CREATE TRIGGER immutable_tab_switches BEFORE UPDATE OR DELETE ON contest_tab_switches
    FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Contest flag history requires forward recovery'; END $$;
-- +goose StatementEnd
