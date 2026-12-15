package port

import "context"

type Query struct {
	Scope, PostID, Text, Tag, Sort string
	Page                           int
}
type Filter struct {
	Query
	Viewer  string
	Premium bool
}
type Article struct {
	ID        string   `json:"id"`
	AuthorID  string   `json:"-"`
	Author    string   `json:"author,omitempty"`
	Title     string   `json:"title"`
	Teaser    string   `json:"teaser"`
	Premium   bool     `json:"premium"`
	Locked    bool     `json:"locked"`
	Body      string   `json:"body,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	Likes     *int64   `json:"likes,omitempty"`
	Liked     bool     `json:"liked,omitempty"`
	Status    string   `json:"status,omitempty"`
	Feedback  string   `json:"feedback,omitempty"`
	CanClaim  bool     `json:"can_claim,omitempty"`
	CanDecide bool     `json:"can_decide,omitempty"`
	CanRevise bool     `json:"can_revise,omitempty"`
}
type Comment struct {
	ID       string `json:"id"`
	PostID   string `json:"post_id"`
	Parent   string `json:"parent_id,omitempty"`
	AuthorID string `json:"-"`
	Author   string `json:"author,omitempty"`
	Body     string `json:"body,omitempty"`
	Removed  bool   `json:"removed"`
}
type Page struct {
	Items    []Article `json:"items"`
	Comments []Comment `json:"comments,omitempty"`
	More     bool      `json:"more"`
}
type Reader interface {
	Read(context.Context, Filter) (Page, error)
}
type PublicHandles interface {
	Visible(context.Context, []string) (map[string]string, error)
}
