package domain

// Progress belongs to exactly one (user, roadmap). Practice facts belong to the
// user and are reused across nodes and roadmaps without inflating solved counts.
type Progress struct {
	Followed    bool
	ReadingDone map[string]bool
}

func (p Progress) Clone() Progress {
	marks := make(map[string]bool, len(p.ReadingDone))
	for id, done := range p.ReadingDone {
		marks[id] = done
	}
	p.ReadingDone = marks
	return p
}

type NodeProgress struct {
	ID                 string
	ReadingDone        bool
	Solved, Total      int
	Complete, Eligible bool
}
type Status struct {
	Nodes     []NodeProgress
	Completed int
	NextID    string
}

// Evaluate assumes a validated definition. Completion is the conjunction of
// reading and all item facts; eligibility requires ALL direct prerequisites.
func Evaluate(r Roadmap, p Progress, solved map[Item]bool) Status {
	result := Status{Nodes: make([]NodeProgress, len(r.Nodes))}
	complete := make(map[string]bool, len(r.Nodes))
	for i, n := range r.Nodes {
		np := NodeProgress{ID: n.ID, ReadingDone: p.ReadingDone[n.ID], Total: len(n.Practice)}
		for _, item := range n.Practice {
			if solved[item] {
				np.Solved++
			}
		}
		np.Complete = np.ReadingDone && np.Solved == np.Total
		complete[n.ID] = np.Complete
		if np.Complete {
			result.Completed++
		}
		result.Nodes[i] = np
	}
	for i, n := range r.Nodes {
		eligible := true
		for _, id := range n.Prerequisites {
			if !complete[id] {
				eligible = false
				break
			}
		}
		result.Nodes[i].Eligible = eligible
		if result.NextID == "" && eligible && !result.Nodes[i].Complete {
			result.NextID = n.ID
		}
	}
	return result
}
