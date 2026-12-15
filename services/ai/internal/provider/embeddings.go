package provider

import (
	"container/list"
	"context"
	"crypto/sha256"
	"errors"
	"sync"
)

// Embeddings caches document vectors by content hash in a bounded LRU. The
// cache holds only eligible lesson and problem text a caller already fetched
// under their own access, never question text.
type Embeddings struct {
	client *Client
	model  string

	mu    sync.Mutex
	limit int
	order *list.List
	items map[[sha256.Size]byte]*list.Element
}

type entry struct {
	key    [sha256.Size]byte
	vector []float32
}

func NewEmbeddings(client *Client, model string, cacheEntries int) *Embeddings {
	return &Embeddings{client: client, model: model, limit: cacheEntries, order: list.New(), items: map[[sha256.Size]byte]*list.Element{}}
}

func (e *Embeddings) key(text string) [sha256.Size]byte {
	return sha256.Sum256([]byte(e.model + "\x00" + text))
}

func (e *Embeddings) get(key [sha256.Size]byte) ([]float32, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	el, ok := e.items[key]
	if ok {
		e.order.MoveToFront(el)
		return el.Value.(*entry).vector, true
	}
	return nil, false
}

func (e *Embeddings) put(key [sha256.Size]byte, vector []float32) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if el, ok := e.items[key]; ok {
		e.order.MoveToFront(el)
		return
	}
	e.items[key] = e.order.PushFront(&entry{key: key, vector: vector})
	for e.order.Len() > e.limit {
		oldest := e.order.Back()
		e.order.Remove(oldest)
		delete(e.items, oldest.Value.(*entry).key)
	}
}

func (e *Embeddings) EmbedDocuments(ctx context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	var missing []string
	var missingAt []int
	for i, t := range texts {
		if v, ok := e.get(e.key(t)); ok {
			out[i] = v
			continue
		}
		missing, missingAt = append(missing, t), append(missingAt, i)
	}
	if len(missing) == 0 {
		return out, nil
	}
	vectors, err := e.client.embed(ctx, missing)
	if err != nil {
		return nil, err
	}
	for j, v := range vectors {
		out[missingAt[j]] = v
		e.put(e.key(missing[j]), v)
	}
	return out, nil
}

func (e *Embeddings) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	vectors, err := e.client.embed(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vectors) != 1 {
		return nil, errors.New(errPrefix + "embedding count mismatch")
	}
	return vectors[0], nil
}
