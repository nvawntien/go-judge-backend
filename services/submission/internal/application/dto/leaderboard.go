package dto

type BoardQuery struct {
	Order        string `form:"order" binding:"omitempty,oneof=runtime memory"`
	ProblemID    int64  `form:"problem_id" binding:"required,gt=0"`
	Language     string `form:"language" binding:"required"`
	SubmissionID *int64 `form:"submission_id" binding:"omitempty,gt=0"`
}
type BoardEntry struct {
	Rank     int64  `json:"rank"`
	Username string `json:"username,omitempty"`
	Runtime  int64  `json:"execution_time_ms"`
	Memory   int64  `json:"memory_used_kb"`
}
type Comparison struct {
	Peers         int64 `json:"peers"`
	RuntimeBeaten int64 `json:"runtime_beaten"`
	MemoryBeaten  int64 `json:"memory_beaten"`
}
type Leaderboard struct {
	Items      []BoardEntry `json:"items"`
	Comparison *Comparison  `json:"comparison,omitempty"`
}
