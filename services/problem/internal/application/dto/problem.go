package dto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"strings"
)

type ProblemSlugRequest struct {
	Actor auth.Claims `uri:"-" form:"-" json:"-"`
	Slug  string      `uri:"slug" binding:"required"`
}

type ProblemIDRequest struct {
	ID int64 `uri:"problem_id" binding:"required,min=1"`
}

type ProblemExampleDTO struct {
	Input          string `json:"input" binding:"required"`
	ExpectedOutput string `json:"expected_output" binding:"required"`
	Explanation    string `json:"explanation,omitempty"`
}

func (d *ProblemExampleDTO) UnmarshalJSON(data []byte) error {
	type problemExampleAlias ProblemExampleDTO
	var raw struct {
		problemExampleAlias
		LegacyOutput string `json:"output"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*d = ProblemExampleDTO(raw.problemExampleAlias)
	if d.ExpectedOutput == "" {
		d.ExpectedOutput = raw.LegacyOutput
	}
	return nil
}

type CreateProblemRequest struct {
	JudgeMode      string              `json:"judge_mode,omitempty"`
	StarterCode    string              `json:"starter_code,omitempty"`
	ForbidIncludes bool                `json:"forbid_includes,omitempty"`
	Track          *contenttrack.Track `json:"track,omitempty"`
	Title          string              `json:"title" binding:"required,min=3"`
	Description    string              `json:"description" binding:"required,min=3"`
	InputFormat    string              `json:"input_format" binding:"required,min=1"`
	OutputFormat   string              `json:"output_format" binding:"required,min=1"`
	Difficulty     string              `json:"difficulty" binding:"required"`
	TagIDs         []uint              `json:"tag_ids" binding:"omitempty,max=20,dive,min=1"`
	Examples       []ProblemExampleDTO `json:"examples" binding:"required,min=1,dive"`
	Constraints    []string            `json:"constraints"`
	Hints          []string            `json:"hints"`
	TimeLimit      float64             `json:"time_limit"`
	MemoryLimit    int                 `json:"memory_limit"`
}

type CreateProblemResponse struct {
	ProblemResponse
}

type UpdateProblemRequest struct {
	Track        *contenttrack.Track  `json:"track,omitempty"`
	Title        *string              `json:"title,omitempty" binding:"omitempty,min=3"`
	NewSlug      *string              `json:"slug,omitempty" binding:"omitempty,min=3"`
	Description  *string              `json:"description,omitempty" binding:"omitempty,min=3"`
	InputFormat  *string              `json:"input_format,omitempty" binding:"omitempty,min=1"`
	OutputFormat *string              `json:"output_format,omitempty" binding:"omitempty,min=1"`
	Difficulty   *string              `json:"difficulty,omitempty" binding:"omitempty,oneof=easy medium hard"`
	TagIDs       *[]uint              `json:"tag_ids,omitempty" binding:"omitempty,max=20,dive,min=1"`
	Examples     *[]ProblemExampleDTO `json:"examples,omitempty" binding:"omitempty,min=1,dive"`
	Constraints  *[]string            `json:"constraints,omitempty"`
	Hints        *[]string            `json:"hints,omitempty"`
	TimeLimit    *float64             `json:"time_limit,omitempty" binding:"omitempty,gt=0,max=30"`
	MemoryLimit  *int                 `json:"memory_limit,omitempty" binding:"omitempty,min=16,max=1024"`
}

type ProblemResponse struct {
	JudgeMode      string              `json:"judge_mode,omitempty"`
	StarterCode    string              `json:"starter_code,omitempty"`
	ForbidIncludes bool                `json:"forbid_includes,omitempty"`
	Track          contenttrack.Track  `json:"track"`
	ID             int64               `json:"id"`
	Slug           string              `json:"slug"`
	Title          string              `json:"title"`
	Description    string              `json:"description"`
	InputFormat    string              `json:"input_format"`
	OutputFormat   string              `json:"output_format"`
	Difficulty     string              `json:"difficulty"`
	Tags           []TagResponse       `json:"tags,omitempty"`
	Examples       []ProblemExampleDTO `json:"examples,omitempty"`
	Constraints    []string            `json:"constraints,omitempty"`
	Hints          []string            `json:"hints,omitempty"`
	TimeLimit      float64             `json:"time_limit"`
	MemoryLimit    int                 `json:"memory_limit"`
	AuthorID       string              `json:"author_id,omitempty"`
	IsHidden       bool                `json:"is_hidden,omitempty"`
	CreatedAt      string              `json:"created_at"`
}

type ProblemDetailResponse struct {
	ProblemResponse
}

type AdminProblemDetailResponse struct {
	JudgeMode      string              `json:"judge_mode,omitempty"`
	StarterCode    string              `json:"starter_code,omitempty"`
	ForbidIncludes bool                `json:"forbid_includes,omitempty"`
	Track          contenttrack.Track  `json:"track"`
	ID             int64               `json:"id"`
	Slug           string              `json:"slug"`
	Title          string              `json:"title"`
	Description    string              `json:"description"`
	InputFormat    string              `json:"input_format"`
	OutputFormat   string              `json:"output_format"`
	Difficulty     string              `json:"difficulty"`
	Tags           []TagResponse       `json:"tags"`
	Examples       []ProblemExampleDTO `json:"examples"`
	Constraints    []string            `json:"constraints"`
	Hints          []string            `json:"hints"`

	TimeLimit   float64 `json:"time_limit"`
	MemoryLimit int     `json:"memory_limit"`

	AuthorID string `json:"author_id"`
	IsHidden bool   `json:"is_hidden"`

	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
	DeletedAt *string `json:"deleted_at,omitempty"`

	TestCase AdminTestCaseMetadataResponse `json:"testcase"`
}

type AdminTestCaseMetadataResponse struct {
	HasTestCase bool    `json:"has_testcase"`
	ID          *int64  `json:"id,omitempty"`
	ProblemID   *int64  `json:"problem_id,omitempty"`
	TestCount   *int    `json:"test_count,omitempty"`
	Version     *int    `json:"version,omitempty"`
	CreatedAt   *string `json:"created_at,omitempty"`
	UpdatedAt   *string `json:"updated_at,omitempty"`
}

type ListProblemsRequest struct {
	Actor      auth.Claims         `uri:"-" form:"-" json:"-"`
	Track      *contenttrack.Track `form:"track" json:"track,omitempty"`
	Page       int                 `form:"page,default=1" binding:"min=1"`
	Limit      int                 `form:"limit,default=20" binding:"min=1,max=100"`
	Difficulty string              `form:"difficulty" binding:"omitempty,oneof=easy medium hard"`
	Search     string              `form:"search"`
	TagSlug    string              `form:"tag_slug" json:"tag_slug" binding:"omitempty"`
}

type ListProblemsResponse struct {
	Items []ProblemResponse `json:"items"`
	Total int64             `json:"total"`
	Page  int               `json:"page"`
	Limit int               `json:"limit"`
}

// Decode supplied track independently from stored state; nil alone means omitted.
func validateTrackJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}

	// encoding/json otherwise accepts case-insensitive aliases and last duplicate
	// values, which can erase supplied classification/presence before validation.
	for key := range fields {
		if strings.EqualFold(key, "track") && key != "track" {
			return fmt.Errorf("track field must use its exact name")
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if _, err := decoder.Token(); err != nil {
		return err
	}
	occurrences := 0
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return err
		}
		if key == "track" {
			occurrences++
			if occurrences > 1 {
				return fmt.Errorf("track must occur once")
			}
		}
	}
	if raw, present := fields["track"]; present {
		var value string
		if string(raw) == "null" {
			return fmt.Errorf("track must be a supported string")
		}
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
		if _, ok := contenttrack.Parse(value); !ok {
			return fmt.Errorf("unsupported track")
		}
	}
	return nil
}
func (r *CreateProblemRequest) UnmarshalJSON(data []byte) error {
	if err := validateTrackJSON(data); err != nil {
		return err
	}
	type plain CreateProblemRequest
	return json.Unmarshal(data, (*plain)(r))
}
func (r *UpdateProblemRequest) UnmarshalJSON(data []byte) error {
	if err := validateTrackJSON(data); err != nil {
		return err
	}
	type plain UpdateProblemRequest
	return json.Unmarshal(data, (*plain)(r))
}
