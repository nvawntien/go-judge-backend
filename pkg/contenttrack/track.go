// Package contenttrack defines supported content classification and the shared
// entitlement decision. Content authorization and visibility remain independent.
package contenttrack

// Track is an exact, supported content identifier. Its zero value is invalid.
type Track string

const (
	DSA            Track = "dsa"
	BeyondLeetcode Track = "beyond-leetcode"
)

func Parse(value string) (Track, bool) {
	t := Track(value)
	return t, t == DSA || t == BeyondLeetcode
}

func (t Track) Valid() bool { _, ok := Parse(string(t)); return ok }
