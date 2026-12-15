package dto

type FollowTarget struct {
	Username string `uri:"username" binding:"required,max=100"`
}
type FollowState struct {
	Following bool `json:"following"`
}
type ConnectionQuery struct {
	Direction string `form:"direction" binding:"required,oneof=followers following"`
	After     string `form:"after" binding:"max=100"`
}
type Connections struct {
	Usernames []string `json:"usernames"`
	Next      string   `json:"next,omitempty"`
}
