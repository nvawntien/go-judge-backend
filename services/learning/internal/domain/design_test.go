package domain

import (
	"testing"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
)

func TestDesignAccessAndEvidence(t *testing.T) {
	now := time.Now()
	a := Actor{UserID: "learner", Role: rbac.RoleUser, PremiumUntil: now}
	if LearningAccess(SystemDesign, a, now) == contenttrack.Full || LearningAccess(SystemDesign, a, now.Add(-time.Second)) != contenttrack.Full {
		t.Fatal("expiry boundary")
	}
	if SystemDesign.Valid() || (Item{Kind: Design, ID: "0615e9b1-f6dc-4955-bda5-4adb795a2f33"}).Valid() {
		t.Fatal("coding activity must not mint design awards")
	}
}

func TestDrawingValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Drawing)
	}{
		{"disconnected", func(d *Drawing) { d.Nodes = append(d.Nodes, Component{ID: "c", Label: "Cache"}) }},
		{"missing", func(d *Drawing) { d.Edges[0].From = "unknown" }},
		{"loop", func(d *Drawing) { d.Edges[0].To = "a" }},
		{"duplicate", func(d *Drawing) { d.Edges = append(d.Edges, d.Edges[0]) }},
		{"duplicate node", func(d *Drawing) { d.Nodes[1].ID = "a" }},
		{"bounds", func(d *Drawing) { d.Nodes[1].X = 841 }},
		{"no explanation", func(d *Drawing) { d.Explanation = " " }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := Drawing{Nodes: []Component{{ID: "a", Label: "Client"}, {ID: "b", Label: "API", X: 840, Y: 550}}, Edges: []Connection{{From: "a", To: "b"}}, Explanation: "A client requests data over HTTPS."}
			if !d.Valid() {
				t.Fatal("valid drawing rejected")
			}
			tc.change(&d)
			if d.Valid() {
				t.Fatal("invalid drawing accepted")
			}
		})
	}
}
func TestGradeBounds(t *testing.T) {
	g := Grade{Scores: []int{0, 20, 20, 20, 20}, Feedback: "Explain retry behaviour."}
	if score, err := g.Total(); err != nil || score != 80 {
		t.Fatal(score, err)
	}
	for _, bad := range [][]int{{-1, 20, 20, 20, 20}, {21, 0, 0, 0, 0}, {1, 2, 3, 4}} {
		g.Scores = bad
		if _, err := g.Total(); err == nil {
			t.Fatal(bad)
		}
	}
}
