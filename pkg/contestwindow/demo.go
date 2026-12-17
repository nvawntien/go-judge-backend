//go:build contestdemo

package contestwindow

import "time"

const Duration = 3 * time.Minute

// The isolated demo stack may also contain pre-existing full-length rounds.
func Valid(duration time.Duration) bool { return duration == Duration || duration == 90*time.Minute }

const LocalDemo = true
