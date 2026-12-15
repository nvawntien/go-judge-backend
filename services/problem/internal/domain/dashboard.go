package domain

import "time"

type ProblemMetrics struct {
	Start         time.Time `json:"start"`
	End           time.Time `json:"end_exclusive"`
	Decisions     int64     `json:"decisions"`
	Broken        int64     `json:"broken"`
	Failed        int64     `json:"failed"`
	ReviewSeconds float64   `json:"review_seconds"`
	DSA           int64     `json:"dsa"`
	Beyond        int64     `json:"beyond"`
}
