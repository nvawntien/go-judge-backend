package domain

type ProfileDay struct {
	Date                        string
	Problems, Quizzes, Contests int64
}
type SolvedTag struct {
	Slug, Name string
	Solved     int64
}
type ProfileActivity struct {
	Easy, Medium, Hard int
	Days               []ProfileDay
	Tags               []SolvedTag
}
