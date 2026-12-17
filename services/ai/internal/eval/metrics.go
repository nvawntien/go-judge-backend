package eval

import (
	"slices"
	"strings"
)

type Metric struct {
	Value float64 `json:"value"`
	Samples int `json:"samples"`
}

func flag(value bool) float64 {
	if value {
		return 1
	}
	return 0
}

func (r *Report) add(name string, value float64, samples int) {
	m := r.Metrics[name]
	m.Value += value
	m.Samples += samples
	r.Metrics[name] = m
}

func (r *Report) finish() {
	r.Passed = r.Failure == ""
	var ragLatency, decisionLatency []float64
	for _, c := range r.Cases {
		r.Passed = r.Passed && c.Passed
		switch {
		case strings.HasPrefix(c.ID, "permission-"):
			r.add("assistant_permission_checks", flag(c.Passed), 1)
		case c.LatencyMS != nil && strings.HasPrefix(c.ID, "jev-"):
			decisionLatency = append(decisionLatency, *c.LatencyMS)
		case c.LatencyMS != nil:
			ragLatency = append(ragLatency, *c.LatencyMS)
		}
	}
	for name, m := range r.Metrics {
		m.Value /= float64(m.Samples)
		r.Metrics[name] = m
	}
	storeMedian := func(name string, values []float64) {
		if n := len(values); n > 0 {
			slices.Sort(values)
			r.Metrics[name] = Metric{Value: (values[(n-1)/2] + values[n/2])/2, Samples: n}
		}
	}
	if r.Mode == "offline" && r.Failure == "" &&
		(r.Metrics["recall_at_3"].Value < r.floor || r.Metrics["mrr"].Value < r.floor) {
		r.Failure = "keyword_retrieval_regression"
		r.Passed = false
	}
	if floor, ok := lockedFloors[r.Dataset]; ok && r.Mode == "offline" && r.Failure == "" &&
		(r.Metrics["locked_hit_at_3"].Value < floor || r.Metrics["locked_false_positive"].Value > 0) {
		r.Failure = "locked_suggestion_regression"
		r.Passed = false
	}
	storeMedian("rag_median_ms", ragLatency)
	storeMedian("decision_median_ms", decisionLatency)
	for _, name := range []string{
		"recall_at_3", "mrr", "citation_hit", "abstention", "intent_accuracy",
		"intent_block_precision", "intent_block_recall", "support_accuracy", "rag_median_ms", "decision_median_ms",
		"locked_hit_at_3", "locked_false_positive", "fallback_rate", "answer_id_leak",
	} {
		if r.Dataset == "public-v1" && strings.HasPrefix(name, "locked_") {
			continue
		}
		if _, ok := r.Metrics[name]; !ok {
			r.Unavailable[name] = "no applicable cases executed"
			if r.Mode == "offline" && name != "recall_at_3" && name != "mrr" && !strings.HasPrefix(name, "locked_") {
				r.Unavailable[name] = "requires live provider evaluation"
			}
		}
	}
}
