package domain

import "time"

type SubmissionMetrics struct {
	Start        time.Time `json:"start"`
	End          time.Time `json:"end_exclusive"`
	Total        int64     `json:"total"`
	Accepted     int64     `json:"accepted"`
	DSA          int64     `json:"dsa"`
	Beyond       int64     `json:"beyond"`
	Unclassified int64     `json:"unclassified"`
}
