-- +goose Up
CREATE TABLE public.learning_activity_receipts (
  owner text NOT NULL CHECK(owner IN ('submission','problem','contest')),
  event_id uuid NOT NULL,
  payload_sha256 bytea NOT NULL CHECK(octet_length(payload_sha256)=32),
  user_id uuid NOT NULL,
  kind text NOT NULL,
  item_id text NOT NULL CHECK(btrim(item_id)<>''),
  occurred_at timestamptz NOT NULL,
  difficulty text NOT NULL,
  points smallint NOT NULL,
  PRIMARY KEY(owner,event_id),
  UNIQUE(user_id,kind,item_id,owner,event_id),
  CHECK ((kind='participation' AND owner='contest' AND difficulty='' AND points=0)
      OR (kind='problem' AND owner='submission' AND (difficulty,points) IN (('easy',10),('medium',20),('hard',40)))
      OR (kind='quiz' AND owner='problem' AND (difficulty,points) IN (('easy',2),('medium',5),('hard',10))))
);

CREATE TABLE public.learning_first_awards (
  user_id uuid NOT NULL,
  kind text NOT NULL CHECK(kind IN ('problem','quiz')),
  item_id text NOT NULL,
  owner text NOT NULL,
  event_id uuid NOT NULL,
  PRIMARY KEY(user_id,kind,item_id),
  FOREIGN KEY(user_id,kind,item_id,owner,event_id)
    REFERENCES public.learning_activity_receipts(user_id,kind,item_id,owner,event_id)
);

CREATE TABLE public.learning_active_days (
  user_id uuid NOT NULL,
  active_on date NOT NULL,
  PRIMARY KEY(user_id,active_on)
);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Retained activity requires forward recovery'; END $$;
-- +goose StatementEnd
