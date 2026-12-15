package runtime

import (
	"errors"
	"time"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

func ratingRelease(get func(string) string, demo bool) (application.UnsupportedRelease, bool, error) {
	var none application.UnsupportedRelease
	invalid := errors.New("invalid or incomplete Contest rating policy")
	dq, flags := get("CONTEST_DQ_POLICY"), get("CONTEST_F22_POLICY")
	local := get("CONTEST_LOCAL_UNSUPPORTED_F22_AND_DQ")
	from, until := get("CONTEST_POLICY_START"), get("CONTEST_POLICY_END")
	if dq == "" && flags == "" && local == "" && from == "" && until == "" {
		return none, false, nil
	}
	if get("CONTEST_RATING_AUTH_ADDRESS") == "" {
		return none, false, invalid
	}
	if demo {
		if local != "true" || dq != "" || flags != "" {
			return none, false, invalid
		}
	} else if local != "" || dq != domain.UnsupportedDisqualificationPolicy || (flags != application.UnsupportedF22Policy && flags != application.TabSwitchPolicy) {
		return none, false, invalid
	}
	start, err := time.Parse(time.RFC3339Nano, from)
	end, endErr := time.Parse(time.RFC3339Nano, until)
	if err != nil || endErr != nil || start.IsZero() || !end.After(start) || from != start.UTC().Format(time.RFC3339Nano) || until != end.UTC().Format(time.RFC3339Nano) {
		return none, false, invalid
	}
	return application.UnsupportedRelease{Start: start, End: end, Standard: !demo, TabSwitches: flags == application.TabSwitchPolicy}, true, nil
}
