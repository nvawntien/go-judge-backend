-- +goose Up
CREATE EXTENSION vector;
CREATE TABLE document_embeddings (
    content_hash bytea PRIMARY KEY CHECK (octet_length(content_hash) = 32),
    embedding vector NOT NULL
);

GRANT SELECT ON goose_db_version TO ai;
GRANT SELECT, INSERT ON document_embeddings TO ai;

-- +goose Down
REVOKE SELECT ON goose_db_version FROM ai;
DROP TABLE document_embeddings;
DROP EXTENSION vector;
