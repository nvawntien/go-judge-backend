package dto

import (
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/domain"
)

// Definition intentionally has no OwnerID; ownership comes from verified actor.
type Definition struct {
	ID, Title string
	Track     contenttrack.Track
	Published bool
	Nodes     []domain.Node
}

// Summary contains only explicitly safe structure and personal progress. Never
// add reading bodies, practice identities or resource links to this projection.
type NodeSummary struct {
	ID, Title                     string
	Prerequisites                 []string
	ReadingDone                   bool
	SolvedPractice, TotalPractice int
	Complete, Eligible, Locked    bool
}
type Sections struct {
	Reading   string
	Practice  []domain.Item
	Resources []domain.Resource
}
type NodeView struct {
	NodeSummary
	Content *Sections `json:",omitempty"`
}
type RoadmapView struct {
	ID, Title        string
	Track            contenttrack.Track
	Access           contenttrack.Access
	Followed         bool
	Completed, Total int
	Nodes            []NodeView
	Next             *NodeSummary `json:",omitempty"`
}

// CatalogItem deliberately has no private sections, even for entitled staff.
// Opening a node remains a separate read with its own current access checks.
type CatalogItem struct {
	ID, Title        string
	Track            contenttrack.Track
	Access           contenttrack.Access
	Followed         bool
	Completed, Total int
	Nodes            []NodeSummary
	Next             *NodeSummary `json:",omitempty"`
}

type CatalogPage struct {
	Items      []CatalogItem
	NextCursor string
}

// Evidence is supplied only by an authenticated owner adapter.
type Evidence struct {
	Source, EventID, AttemptID, UserID string
	Item                               domain.Item
	Digest                             [32]byte
	Qualified                          bool
}
