// Package application implements Learning use cases. Inbound adapters must supply
// verified identities; trusted owner practice inputs have a separate entry point.
package application

import (
	"context"
	"errors"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/domain"
)

var (
	ErrNotFound  = errors.New("learning content not found")
	ErrForbidden = errors.New("learning operation forbidden")
	ErrLocked    = errors.New("learning node prerequisites incomplete")
	ErrConflict  = errors.New("learning definition conflict")
)

// Store owns only Learning data. Transact must give a consistent snapshot,
// serialize conflicting definition/progress writes and roll back every write on
// callback error. Tx must not escape the callback. Adapters must propagate errors.
// A future PostgreSQL adapter owns learning_db; no cross-service table access.
type Store interface {
	Transact(context.Context, func(Tx) error) error
}
type Tx interface {
	// PublishedRoadmaps returns only published definitions in ascending bytewise ID
	// order, strictly after the cursor, optionally filtered by track (empty = all).
	// It returns at most limit rows; catalog lookahead can request up to 51.
	PublishedRoadmaps(after string, track contenttrack.Track, limit int) ([]domain.Roadmap, error)
	Roadmap(id string) (domain.Roadmap, error)
	PutRoadmap(domain.Roadmap) error
	Progress(userID, roadmapID string) (domain.Progress, error)
	PutProgress(userID, roadmapID string, p domain.Progress) error
	Followed(userID string) ([]string, error)
	Solved(userID string) (map[domain.Item]bool, error)
	MarkSolved(userID string, item domain.Item) error
}
