package vectorstore

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	operationTimeout = 2 * time.Second
	schemaVersion    = 1
)

type Postgres struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, dsn string) (*Postgres, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 5
	cfg.ConnConfig.ConnectTimeout = operationTimeout
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		ctx, cancel := context.WithTimeout(ctx, operationTimeout)
		defer cancel()
		var version int
		var applied bool
		if err := conn.QueryRow(ctx, `SELECT version_id, is_applied FROM public.goose_db_version
			ORDER BY id DESC LIMIT 1`).Scan(&version, &applied); err != nil {
			return err
		}
		if version != schemaVersion || !applied {
			return errors.New("vectorstore: unexpected schema version")
		}
		return nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Postgres{pool: pool}, nil
}

func (p *Postgres) Close() {
	p.pool.Close()
}

func (p *Postgres) Existing(ctx context.Context, keys [][]byte) (map[string]bool, error) {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	rows, err := p.pool.Query(ctx, `SELECT content_hash FROM document_embeddings WHERE content_hash = ANY($1::bytea[])`, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	found := make(map[string]bool)
	for rows.Next() {
		var key []byte
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		found[string(key)] = true
	}
	return found, rows.Err()
}

func (p *Postgres) Save(ctx context.Context, keys [][]byte, vectors [][]float32) error {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	encoded := make([]string, len(vectors))
	for i, values := range vectors {
		v, err := json.Marshal(values)
		if err != nil {
			return err
		}
		encoded[i] = string(v)
	}
	_, err := p.pool.Exec(ctx, `
		INSERT INTO document_embeddings (content_hash, embedding)
		SELECT content_hash, embedding::vector
		FROM unnest($1::bytea[], $2::text[]) AS documents(content_hash, embedding)
		ORDER BY content_hash
		ON CONFLICT (content_hash) DO NOTHING
	`, keys, encoded)
	return err
}

func (p *Postgres) Similarities(ctx context.Context, keys [][]byte, query []float32) ([]float64, error) {
	v, err := json.Marshal(query)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	rows, err := p.pool.Query(ctx, `
		WITH query AS (SELECT $2::text::vector AS embedding)
		SELECT requested.ordinality,
			CASE WHEN vector_dims(doc.embedding) = vector_dims(query.embedding)
				THEN COALESCE(NULLIF(1 - (doc.embedding <=> query.embedding), 'NaN'::float8), 0)
				ELSE 0
			END
		FROM unnest($1::bytea[]) WITH ORDINALITY AS requested(content_hash, ordinality)
		JOIN document_embeddings AS doc USING (content_hash)
		CROSS JOIN query
	`, keys, string(v))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	scores := make([]float64, len(keys))
	for rows.Next() {
		var position int
		var score float64
		if err := rows.Scan(&position, &score); err != nil {
			return nil, err
		}
		scores[position-1] = score
	}
	return scores, rows.Err()
}
