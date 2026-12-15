package entity

type CommunityPreferences struct {
	Followers    bool
	Discussions  bool
	Publications bool
}

func (p CommunityPreferences) Allows(kind Kind) bool {
	switch kind {
	case UserFollowed:
		return p.Followers
	case DiscussionPublished:
		return p.Publications
	case DiscussionLiked, DiscussionCommented, DiscussionReplied:
		return p.Discussions
	default:
		return true
	}
}
