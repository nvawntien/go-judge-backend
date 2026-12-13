package auth

import (
	"strconv"
	"time"
)

// ParsePremiumUntil decodes the optional verified identity header. Only the
// canonical positive Unix-seconds string is accepted; malformed input provides
// no entitlement. This parser does not authenticate a header or its caller.
func ParsePremiumUntil(raw string) time.Time {
	if raw == "" || raw[0] < '1' || raw[0] > '9' || len(raw) > 12 {
		return time.Time{}
	}
	for _, ch := range raw {
		if ch < '0' || ch > '9' {
			return time.Time{}
		}
	}
	seconds, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || seconds > 253402300799 { // Last second in RFC3339 year9999.
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}
