-- +goose Up
ALTER TABLE problems ADD COLUMN track text NOT NULL DEFAULT 'dsa';
ALTER TABLE problems ADD CONSTRAINT problems_track_supported CHECK (track IN ('dsa', 'beyond-leetcode'));
-- Transitional storage containment. M1-04 must verify every affected path before
-- removing this constraint in a NEW migration. It does not enforce author intent.
ALTER TABLE problems ADD CONSTRAINT problems_track_dsa_only CHECK (track = 'dsa');

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM problems WHERE track IS DISTINCT FROM 'dsa') THEN
        RAISE EXCEPTION 'non-DSA content prevents content-track rollback';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE problems DROP COLUMN track;
