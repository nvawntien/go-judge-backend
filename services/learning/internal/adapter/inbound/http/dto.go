package http

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/application"
	"go-judge-system/services/learning/internal/domain"
)

type practiceDTO struct {
	Kind domain.PracticeKind `json:"kind"`
	ID   string              `json:"id"`
}
type resourceDTO struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}
type definitionNodeDTO struct {
	ID            string        `json:"id"`
	Title         string        `json:"title"`
	Prerequisites []string      `json:"prerequisites"`
	Reading       string        `json:"reading"`
	Practice      []practiceDTO `json:"practice"`
	Resources     []resourceDTO `json:"resources"`
}
type followDTO struct {
	Followed *bool `json:"followed"`
}

type definitionDTO struct {
	idPresent bool
	ID        string              `json:"id"`
	Title     string              `json:"title"`
	Track     contenttrack.Track  `json:"track"`
	Published bool                `json:"published"`
	Nodes     []definitionNodeDTO `json:"nodes"`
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

func (d *followDTO) UnmarshalJSON(raw []byte) error {
	if _, err := strictObject(raw, "followed"); err != nil {
		return err
	}
	type wire followDTO
	return json.Unmarshal(raw, (*wire)(d))
}
func (d *definitionDTO) UnmarshalJSON(raw []byte) error {
	fields, err := strictObject(raw, "id", "title", "track", "published", "nodes")
	if err != nil {
		return err
	}
	type wire definitionDTO
	if err := json.Unmarshal(raw, (*wire)(d)); err != nil {
		return err
	}
	_, d.idPresent = fields["id"]
	return nil
}
func (d *definitionNodeDTO) UnmarshalJSON(raw []byte) error {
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
	type wire definitionNodeDTO
	return json.Unmarshal(raw, (*wire)(d))
}
func (d *practiceDTO) UnmarshalJSON(raw []byte) error {
	if _, err := strictObject(raw, "kind", "id"); err != nil {
		return err
	}
	type wire practiceDTO
	return json.Unmarshal(raw, (*wire)(d))
}
func (d *resourceDTO) UnmarshalJSON(raw []byte) error {
	if _, err := strictObject(raw, "title", "url"); err != nil {
		return err
	}
	type wire resourceDTO
	return json.Unmarshal(raw, (*wire)(d))
}

func (d definitionDTO) definition() application.Definition {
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
	return application.Definition{ID: d.ID, Title: d.Title, Track: d.Track, Published: d.Published, Nodes: nodes}
}
func definitionWire(d application.Definition) definitionDTO {
	result := definitionDTO{ID: d.ID, Title: d.Title, Track: d.Track, Published: d.Published, Nodes: make([]definitionNodeDTO, len(d.Nodes))}
	for i, n := range d.Nodes {
		result.Nodes[i] = definitionNodeDTO{ID: n.ID, Title: n.Title, Prerequisites: stringsWire(n.Prerequisites), Reading: n.Reading, Practice: practiceWire(n.Practice), Resources: resourcesWire(n.Resources)}
	}
	return result
}
func stringsWire(s []string) []string { return append([]string{}, s...) }
func practiceWire(items []domain.Item) []practiceDTO {
	result := make([]practiceDTO, len(items))
	for i, p := range items {
		result[i] = practiceDTO{Kind: p.Kind, ID: p.ID}
	}
	return result
}
func resourcesWire(items []domain.Resource) []resourceDTO {
	result := make([]resourceDTO, len(items))
	for i, r := range items {
		result[i] = resourceDTO{Title: r.Title, URL: r.URL}
	}
	return result
}

type summaryDTO struct {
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
type sectionsDTO struct {
	Reading   string        `json:"reading"`
	Practice  []practiceDTO `json:"practice"`
	Resources []resourceDTO `json:"resources"`
}
type nodeDTO struct {
	summaryDTO
	Content *sectionsDTO `json:"content,omitempty"`
}
type roadmapDTO struct {
	ID        string             `json:"id"`
	Title     string             `json:"title"`
	Track     contenttrack.Track `json:"track"`
	Access    string             `json:"access"`
	Followed  bool               `json:"followed"`
	Completed int                `json:"completed"`
	Total     int                `json:"total"`
	Nodes     []nodeDTO          `json:"nodes"`
	Next      *summaryDTO        `json:"next,omitempty"`
}

func summaryWire(n application.NodeSummary) summaryDTO {
	return summaryDTO{ID: n.ID, Title: n.Title, Prerequisites: stringsWire(n.Prerequisites), ReadingDone: n.ReadingDone, SolvedPractice: n.SolvedPractice, TotalPractice: n.TotalPractice, Complete: n.Complete, Eligible: n.Eligible, Locked: n.Locked}
}
func nodeWire(n application.NodeView) nodeDTO {
	result := nodeDTO{summaryDTO: summaryWire(n.NodeSummary)}
	if n.Content != nil {
		result.Content = &sectionsDTO{Reading: n.Content.Reading, Practice: practiceWire(n.Content.Practice), Resources: resourcesWire(n.Content.Resources)}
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
func roadmapWire(v application.RoadmapView) roadmapDTO {
	result := roadmapDTO{ID: v.ID, Title: v.Title, Track: v.Track, Access: accessWire(v.Access), Followed: v.Followed, Completed: v.Completed, Total: v.Total, Nodes: make([]nodeDTO, len(v.Nodes))}
	for i, n := range v.Nodes {
		result.Nodes[i] = nodeWire(n)
	}
	if v.Next != nil {
		n := summaryWire(*v.Next)
		result.Next = &n
	}
	return result
}

type catalogItemDTO struct {
	ID        string             `json:"id"`
	Title     string             `json:"title"`
	Track     contenttrack.Track `json:"track"`
	Access    string             `json:"access"`
	Followed  bool               `json:"followed"`
	Completed int                `json:"completed"`
	Total     int                `json:"total"`
	Nodes     []summaryDTO       `json:"nodes"`
	Next      *summaryDTO        `json:"next,omitempty"`
}

func catalogWire(page application.CatalogPage) any {
	items := make([]catalogItemDTO, len(page.Items))
	for i, v := range page.Items {
		item := catalogItemDTO{ID: v.ID, Title: v.Title, Track: v.Track, Access: accessWire(v.Access), Followed: v.Followed, Completed: v.Completed, Total: v.Total, Nodes: make([]summaryDTO, len(v.Nodes))}
		for j, n := range v.Nodes {
			item.Nodes[j] = summaryWire(n)
		}
		if v.Next != nil {
			n := summaryWire(*v.Next)
			item.Next = &n
		}
		items[i] = item
	}
	return struct {
		Items      []catalogItemDTO `json:"items"`
		NextCursor string           `json:"next_cursor"`
	}{items, page.NextCursor}
}
