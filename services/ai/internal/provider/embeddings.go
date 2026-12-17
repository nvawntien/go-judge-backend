package provider

import (
	"context"
	"crypto/sha256"
	"encoding/binary"

	"go-judge-system/services/ai/internal/telemetry"
	"go-judge-system/services/ai/internal/vectorstore"
)

type Embeddings struct {
	client *Client
}

func NewEmbeddings(client *Client) *Embeddings {
	return &Embeddings{client: client}
}

func (e *Embeddings) EmbedDocuments(ctx context.Context, texts []string) ([][]float32, error) {
	return e.client.embed(ctx, texts)
}

func (e *Embeddings) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	vectors, err := e.client.embed(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	return vectors[0], nil
}

type PersistentEmbeddings struct {
	*Embeddings
	store *vectorstore.Postgres
}

func NewPersistentEmbeddings(client *Client, store *vectorstore.Postgres) *PersistentEmbeddings {
	return &PersistentEmbeddings{Embeddings: &Embeddings{client: client}, store: store}
}

func (e *PersistentEmbeddings) Similarities(ctx context.Context, texts []string, question string) ([]float64, error) {
	var namespace []byte
	for _, field := range []string{e.client.baseURL, e.client.embeddingModel} {
		namespace = binary.BigEndian.AppendUint64(namespace, uint64(len(field)))
		namespace = append(namespace, field...)
	}
	keys := make([][]byte, len(texts))
	for i, text := range texts {
		key := sha256.Sum256(append(namespace, text...))
		keys[i] = key[:]
	}

	found, err := e.store.Existing(ctx, keys)
	if err != nil {
		return nil, err
	}
	var hits int
	var missing []string
	var missingKeys [][]byte
	for i, key := range keys {
		if found[string(key)] {
			hits++
			continue
		}
		missing = append(missing, texts[i])
		missingKeys = append(missingKeys, key)
	}
	telemetry.Cache(hits, len(missing))
	if len(missing) > 0 {
		vectors, err := e.EmbedDocuments(ctx, missing)
		if err != nil {
			return nil, err
		}
		if err := e.store.Save(ctx, missingKeys, vectors); err != nil {
			return nil, err
		}
	}

	query, err := e.EmbedQuery(ctx, question)
	if err != nil {
		return nil, err
	}
	return e.store.Similarities(ctx, keys, query)
}
