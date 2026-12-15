package outbound

import (
	"context"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/domain"
)

// LearningRepository owns only Learning data. Transact gives a consistent snapshot,
// serialize conflicting definition/progress writes and roll back every write on
// callback error. Tx must not escape the callback. Adapters must propagate errors.
// The PostgreSQL adapter owns learning_db; no cross-service table access.
type LearningRepository interface {
	Transact(context.Context, func(LearningTx) error) error
}
type LearningTx interface {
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

type CreditTx interface {
	LearningTx
	Seen(dto.Evidence) (bool, error)
	Record(dto.Evidence) error
	Complete(string, domain.NodeKey) error
}

// PracticeCatalog verifies publishable material without exposing the content.
type PracticeCatalog interface {
	Available(context.Context, domain.Item, contenttrack.Track) (bool, error)
}
