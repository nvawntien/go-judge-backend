package dto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/domain"
)

type PracticeItemDTO struct {
	Kind domain.PracticeKind `json:"kind"`
	ID   string              `json:"id"`
}
type ResourceDTO struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}
type DefinitionNodeDTO struct {
	ID            string            `json:"id"`
	Title         string            `json:"title"`
	Prerequisites []string          `json:"prerequisites"`
	Reading       string            `json:"reading"`
	Practice      []PracticeItemDTO `json:"practice"`
	Resources     []ResourceDTO     `json:"resources"`
}
type FollowRequest struct {
	Followed *bool `json:"followed"`
}

type DefinitionDTO struct {
	idPresent bool
	ID        string              `json:"id"`
	Title     string              `json:"title"`
	Track     contenttrack.Track  `json:"track"`
	Published bool                `json:"published"`
	Nodes     []DefinitionNodeDTO `json:"nodes"`
}

// strictObject checks wire keys before encoding/json can fold their case or
// overwrite duplicates. Every supplied request field is non-nullable.
func strictObject(raw []byte, allowed ...string) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	token, err := dec.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("object required")
	}
	fields := make(map[string]json.RawMessage)
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok {
			return nil, fmt.Errorf("object key required")
		}
		known := false
		for _, name := range allowed {
			if key == name {
				known = true
				break
			}
		}
		if !known {
			return nil, fmt.Errorf("unknown field")
		}
		if _, exists := fields[key]; exists {
			return nil, fmt.Errorf("duplicate field")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return nil, fmt.Errorf("null field")
		}
		fields[key] = value
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("single object required")
	}
	return fields, nil
}

func (d *FollowRequest) UnmarshalJSON(raw []byte) error {
	if _, err := strictObject(raw, "followed"); err != nil {
		return err
	}
	type wire FollowRequest
	return json.Unmarshal(raw, (*wire)(d))
}
func (d *DefinitionDTO) UnmarshalJSON(raw []byte) error {
	fields, err := strictObject(raw, "id", "title", "track", "published", "nodes")
	if err != nil {
		return err
	}
	type wire DefinitionDTO
	if err := json.Unmarshal(raw, (*wire)(d)); err != nil {
		return err
	}
	_, d.idPresent = fields["id"]
	return nil
}
func (d *DefinitionNodeDTO) UnmarshalJSON(raw []byte) error {
	fields, err := strictObject(raw, "id", "title", "prerequisites", "reading", "practice", "resources")
	if err != nil {
		return err
	}
	// encoding/json accepts null as a string element's zero value too.
	if raw, ok := fields["prerequisites"]; ok {
		var values []json.RawMessage
		if err := json.Unmarshal(raw, &values); err != nil {
			return err
		}
		for _, value := range values {
			if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("null prerequisite")
			}
		}
	}
	type wire DefinitionNodeDTO
	return json.Unmarshal(raw, (*wire)(d))
}
func (d *PracticeItemDTO) UnmarshalJSON(raw []byte) error {
	if _, err := strictObject(raw, "kind", "id"); err != nil {
		return err
	}
	type wire PracticeItemDTO
	return json.Unmarshal(raw, (*wire)(d))
}
func (d *ResourceDTO) UnmarshalJSON(raw []byte) error {
	if _, err := strictObject(raw, "title", "url"); err != nil {
		return err
	}
	type wire ResourceDTO
	return json.Unmarshal(raw, (*wire)(d))
}

func (d DefinitionDTO) ToDefinition() Definition {
	nodes := make([]domain.Node, len(d.Nodes))
	for i, n := range d.Nodes {
		node := domain.Node{ID: n.ID, Title: n.Title, Prerequisites: n.Prerequisites, Reading: n.Reading}
		for _, p := range n.Practice {
			node.Practice = append(node.Practice, domain.Item{Kind: p.Kind, ID: p.ID})
		}
		for _, r := range n.Resources {
			node.Resources = append(node.Resources, domain.Resource{Title: r.Title, URL: r.URL})
		}
		nodes[i] = node
	}
	return Definition{ID: d.ID, Title: d.Title, Track: d.Track, Published: d.Published, Nodes: nodes}
}
func DefinitionToHTTP(d Definition) DefinitionDTO {
	result := DefinitionDTO{ID: d.ID, Title: d.Title, Track: d.Track, Published: d.Published, Nodes: make([]DefinitionNodeDTO, len(d.Nodes))}
	for i, n := range d.Nodes {
		result.Nodes[i] = DefinitionNodeDTO{ID: n.ID, Title: n.Title, Prerequisites: stringsWire(n.Prerequisites), Reading: n.Reading, Practice: practiceWire(n.Practice), Resources: resourcesWire(n.Resources)}
	}
	return result
}
func stringsWire(s []string) []string { return append([]string{}, s...) }
func practiceWire(items []domain.Item) []PracticeItemDTO {
	result := make([]PracticeItemDTO, len(items))
	for i, p := range items {
		result[i] = PracticeItemDTO{Kind: p.Kind, ID: p.ID}
	}
	return result
}
func resourcesWire(items []domain.Resource) []ResourceDTO {
	result := make([]ResourceDTO, len(items))
	for i, r := range items {
		result[i] = ResourceDTO{Title: r.Title, URL: r.URL}
	}
	return result
}

type NodeSummaryResponse struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Prerequisites  []string `json:"prerequisites"`
	ReadingDone    bool     `json:"reading_done"`
	SolvedPractice int      `json:"solved_practice"`
	TotalPractice  int      `json:"total_practice"`
	Complete       bool     `json:"complete"`
	Eligible       bool     `json:"eligible"`
	Locked         bool     `json:"locked"`
}
type SectionsResponse struct {
	Reading   string            `json:"reading"`
	Practice  []PracticeItemDTO `json:"practice"`
	Resources []ResourceDTO     `json:"resources"`
}
type NodeResponse struct {
	NodeSummaryResponse
	Content *SectionsResponse `json:"content,omitempty"`
}
type RoadmapResponse struct {
	ID        string               `json:"id"`
	Title     string               `json:"title"`
	Track     contenttrack.Track   `json:"track"`
	Access    string               `json:"access"`
	Followed  bool                 `json:"followed"`
	Completed int                  `json:"completed"`
	Total     int                  `json:"total"`
	Nodes     []NodeResponse       `json:"nodes"`
	Next      *NodeSummaryResponse `json:"next,omitempty"`
}

func NodeSummaryToHTTP(n NodeSummary) NodeSummaryResponse {
	return NodeSummaryResponse{ID: n.ID, Title: n.Title, Prerequisites: stringsWire(n.Prerequisites), ReadingDone: n.ReadingDone, SolvedPractice: n.SolvedPractice, TotalPractice: n.TotalPractice, Complete: n.Complete, Eligible: n.Eligible, Locked: n.Locked}
}
func NodeToHTTP(n NodeView) NodeResponse {
	result := NodeResponse{NodeSummaryResponse: NodeSummaryToHTTP(n.NodeSummary)}
	if n.Content != nil {
		result.Content = &SectionsResponse{Reading: n.Content.Reading, Practice: practiceWire(n.Content.Practice), Resources: resourcesWire(n.Content.Resources)}
	}
	return result
}
func accessWire(a contenttrack.Access) string {
	switch a {
	case contenttrack.Full:
		return "full"
	case contenttrack.Teaser:
		return "teaser"
	default:
		return "denied"
	}
}
func RoadmapToHTTP(v RoadmapView) RoadmapResponse {
	result := RoadmapResponse{ID: v.ID, Title: v.Title, Track: v.Track, Access: accessWire(v.Access), Followed: v.Followed, Completed: v.Completed, Total: v.Total, Nodes: make([]NodeResponse, len(v.Nodes))}
	for i, n := range v.Nodes {
		result.Nodes[i] = NodeToHTTP(n)
	}
	if v.Next != nil {
		n := NodeSummaryToHTTP(*v.Next)
		result.Next = &n
	}
	return result
}

type CatalogItemResponse struct {
	ID        string                `json:"id"`
	Title     string                `json:"title"`
	Track     contenttrack.Track    `json:"track"`
	Access    string                `json:"access"`
	Followed  bool                  `json:"followed"`
	Completed int                   `json:"completed"`
	Total     int                   `json:"total"`
	Nodes     []NodeSummaryResponse `json:"nodes"`
	Next      *NodeSummaryResponse  `json:"next,omitempty"`
}

type CatalogResponse struct {
	Items      []CatalogItemResponse `json:"items"`
	NextCursor string                `json:"next_cursor"`
}

func CatalogToHTTP(page CatalogPage) CatalogResponse {
	items := make([]CatalogItemResponse, len(page.Items))
	for i, v := range page.Items {
		item := CatalogItemResponse{ID: v.ID, Title: v.Title, Track: v.Track, Access: accessWire(v.Access), Followed: v.Followed, Completed: v.Completed, Total: v.Total, Nodes: make([]NodeSummaryResponse, len(v.Nodes))}
		for j, n := range v.Nodes {
			item.Nodes[j] = NodeSummaryToHTTP(n)
		}
		if v.Next != nil {
			n := NodeSummaryToHTTP(*v.Next)
			item.Next = &n
		}
		items[i] = item
	}
	return CatalogResponse{Items: items, NextCursor: page.NextCursor}
}

// HasID reports whether the request explicitly supplied its id field.
func (d DefinitionDTO) HasID() bool { return d.idPresent }

// ContinueResponse contains the personal Continue Learning projections.
type ContinueResponse struct {
	Items []RoadmapResponse `json:"items"`
}
type TemplatesResponse struct {
	Items []DefinitionDTO `json:"items"`
}
type FollowResponse struct {
	Followed bool `json:"followed"`
}
type ReadingResponse struct {
	ReadingDone bool `json:"reading_done"`
}
type DefinitionSavedResponse struct {
	ID string `json:"id"`
}

func ContinueToHTTP(views []RoadmapView) ContinueResponse {
	items := make([]RoadmapResponse, len(views))
	for i, v := range views {
		items[i] = RoadmapToHTTP(v)
	}
	return ContinueResponse{Items: items}
}
func TemplatesToHTTP(definitions []Definition) TemplatesResponse {
	items := make([]DefinitionDTO, len(definitions))
	for i, d := range definitions {
		items[i] = DefinitionToHTTP(d)
	}
	return TemplatesResponse{Items: items}
}
func RoadmapDefinitionToHTTP(r domain.Roadmap) DefinitionDTO {
	return DefinitionToHTTP(Definition{ID: r.ID, Title: r.Title, Track: r.Track, Published: r.Published, Nodes: r.Nodes})
}
