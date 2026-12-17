package contenttrack

import "testing"

func TestExactSupportedTracks(t *testing.T) {
	for _, v := range []string{"dsa", "beyond-leetcode"} {
		if _, ok := Parse(v); !ok {
			t.Errorf("rejected %q", v)
		}
	}
	for _, v := range []string{"", "DSA", " dsa ", "system-design", "unknown", "null", "dsa,beyond-leetcode"} {
		if _, ok := Parse(v); ok {
			t.Errorf("accepted %q", v)
		}
	}
}
