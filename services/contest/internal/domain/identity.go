package domain

// IsCanonicalUUID accepts the lowercase hyphenated form of nonzero UUIDs.
// Keeping one spelling prevents SQL UUID equality from diverging from bindings
// and other serialized evidence.
func IsCanonicalUUID(id string) bool {
	if len(id) != 36 || id == "00000000-0000-0000-0000-000000000000" {
		return false
	}
	for i := range len(id) {
		ch := id[i]
		switch i {
		case 8, 13, 18, 23:
			if ch != '-' {
				return false
			}
		default:
			if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f') {
				return false
			}
		}
	}
	return true
}
