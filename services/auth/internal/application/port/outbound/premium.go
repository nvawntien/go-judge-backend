package outbound

import "context"
import "time"

type PremiumSchedule interface {
	PublishDue(context.Context) (bool, error)
}

type TermAuthority interface {
	CurrentTerm(context.Context, string, string, time.Time) (time.Time, bool, error)
}
