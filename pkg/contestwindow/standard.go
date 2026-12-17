//go:build !contestdemo

// Package contestwindow defines compatible schedule lengths across the two owners.
package contestwindow

import "time"

const Duration = 90 * time.Minute

func Valid(duration time.Duration) bool { return duration == Duration }

const LocalDemo = false
