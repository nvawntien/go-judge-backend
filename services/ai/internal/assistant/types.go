// Package assistant answers single-turn DSA questions from the signed-in
// learner's own published Learning and Problem content.
package assistant

import (
	"context"
	"errors"
)

type Status string

const (
	StatusAnswered Status = "answered"
	StatusNoMatch  Status = "no_match"
	StatusRefused  Status = "refused"
	StatusFallback Status = "fallback"
)

type Link struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

type BlockKind string

const (
	BlockLesson       BlockKind = "lesson"
	BlockProblem      BlockKind = "problem"
	BlockQuiz         BlockKind = "quiz"
	BlockPrerequisite BlockKind = "prerequisite"
	BlockResource     BlockKind = "resource"
)

// Block is one server-resolved source. ID is the evidence number the model saw
// (L1, P1, Q1, R1, E1); every field comes from the learner's authorized records,
// never from model output. Completed is set only on prerequisite blocks, from
// the learner's own Learning progress.
type Block struct {
	ID        string    `json:"id"`
	Kind      BlockKind `json:"kind"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Completed *bool     `json:"completed,omitempty"`
}

// LockedLink suggests a lesson the learner has not unlocked yet. Only its
// title, link and the incomplete direct prerequisites are ever returned.
type LockedLink struct {
	Title         string `json:"title"`
	URL           string `json:"url"`
	Prerequisites []Link `json:"prerequisites"`
}

// Result is the wire payload; every array is always present.
type Result struct {
	Status          Status       `json:"status"`
	Answer          string       `json:"answer"`
	Lessons         []Link       `json:"lessons"`
	Problems        []Link       `json:"problems"`
	Citations       []Block      `json:"citations"`
	Recommendations []Block      `json:"recommendations"`
	LockedLessons   []LockedLink `json:"locked_lessons"`
}

type Kind uint8

const (
	KindLesson Kind = iota
	KindProblem
)

// Doc is one eligible record. URL is a canonical relative link built from
// validated identifiers; Text never holds locked, hidden or solution material.
type Doc struct {
	Kind  Kind
	Title string
	URL   string
	Text  string
	// Detail is short metadata such as difficulty, shown to the model.
	Detail string
	// Key is a problem's Problem-service ID; lessons leave it empty.
	Key string
	// Practice holds the Problem IDs a lesson explicitly links.
	Practice []string
	// The fields below describe a lesson and come from the learner's own
	// Learning response. Quizzes holds canonical Quiz IDs the lesson links; they
	// are verified one by one before use and no quiz content is ever carried.
	Complete      bool
	Prerequisites []Prerequisite
	Quizzes       []string
	Resources     []Resource
}

// Prerequisite is a direct prerequisite node of a lesson in the same roadmap.
type Prerequisite struct {
	Title    string
	URL      string
	Complete bool
}

// Resource is an external reference with an already validated http(s) URL.
type Resource struct {
	Title string
	URL   string
}

// Credential is the learner's own gateway credential, forwarded unchanged so
// Envoy and the owning services re-authenticate and authorize every read.
type Credential struct {
	Header string
	Value  string
}

var (
	ErrUnauthorized = errors.New("assistant: credential rejected")
	ErrUnavailable  = errors.New("assistant: dependency unavailable")
)

// Source reads learner-visible content through the existing public APIs.
type Source interface {
	RegisteredInRunningContest(context.Context, Credential) (bool, error)
	Lessons(context.Context, Credential) ([]Doc, error)
	Problems(context.Context, Credential) ([]Doc, error)
	// QuizAvailable reports whether the learner can open this published DSA
	// quiz. An unknown, unpublished or unentitled quiz is false with no error.
	QuizAvailable(ctx context.Context, cred Credential, id string) (bool, error)
}

// LessonCatalog is an optional Source extension that also reports locked
// lessons from the same Learning reads. A locked lesson carries only what
// Learning shows for a locked node: its title, link and incomplete direct
// prerequisites. It is never evidence and never reaches a model prompt.
type LessonCatalog interface {
	LessonCatalog(context.Context, Credential) (eligible []Doc, locked []LockedLink, err error)
}

type Embedder interface {
	EmbedDocuments(ctx context.Context, texts []string) ([][]float32, error)
	EmbedQuery(ctx context.Context, text string) ([]float32, error)
}

type DocumentScorer interface {
	Similarities(ctx context.Context, texts []string, question string) ([]float64, error)
}

type Model interface {
	AllowsQuestion(ctx context.Context, question string) (bool, error)
	SupportsAnswer(ctx context.Context, question, excerpts, answer string) (bool, error)
	Complete(ctx context.Context, system, user string) (string, error)
}
