package contestreservation

import (
	"math"
	"testing"
	"time"
)

func validCommand() Command {
	start := time.Date(2030, 1, 1, 0, 0, 0, 123456789, time.UTC)
	return Command{Kind: Reserve, OperationID: "10000000-0000-0000-0000-000000000001", ContestID: "10000000-0000-0000-0000-000000000002", ProblemIDs: []int64{math.MaxInt64, 2, 3, 4}, StartsAt: start, EndsAt: start.Add(90 * time.Minute)}
}
func TestReservationBindingValidation(t *testing.T) {
	for _, change := range []func(*Command){func(c *Command) { c.OperationID = "00000000-0000-0000-0000-000000000000" }, func(c *Command) { c.ContestID = "10000000-0000-0000-0000-00000000000A" }, func(c *Command) { c.ExpectedRevision = math.MaxInt64 }, func(c *Command) { c.ExpectedRevision = -1 }, func(c *Command) { c.ProblemIDs = []int64{1, 2, 3} }, func(c *Command) { c.ProblemIDs = []int64{1, 2, 3, 3} }, func(c *Command) { c.ProblemIDs[0] = 0 }, func(c *Command) { c.EndsAt = c.EndsAt.Add(time.Nanosecond) }, func(c *Command) { c.Kind = Reschedule }} {
		c := validCommand()
		change(&c)
		if c.Validate() == nil {
			t.Fatalf("accepted invalid binding: %+v", c)
		}
	}
	c := validCommand()
	if c.Validate() != nil || !c.Evidence().Matches(c) {
		t.Fatal("valid numeric identity/precision rejected")
	}
	offset := c.Canonical()
	offset.StartsAt = offset.StartsAt.In(time.FixedZone("offset", 3600))
	offset.EndsAt = offset.EndsAt.In(time.FixedZone("offset", 3600))
	if !c.Equal(offset) {
		t.Fatal("same instants rejected")
	}
}
func TestReservationTransitionCutoffsAndSelection(t *testing.T) {
	old := validCommand()
	e := old.Evidence()
	next := old.Canonical()
	next.Kind = Reschedule
	next.ExpectedRevision = 1
	next.StartsAt = next.StartsAt.Add(time.Hour)
	next.EndsAt = next.EndsAt.Add(time.Hour)
	if CheckTransition(next, 1, &e, old.StartsAt.Add(-time.Nanosecond)) != nil {
		t.Fatal("valid transition rejected")
	}
	for _, now := range []time.Time{old.StartsAt, next.StartsAt, next.StartsAt.Add(time.Second)} {
		if CheckTransition(next, 1, &e, now) == nil {
			t.Fatal("cutoff accepted")
		}
	}
	if CheckTransition(next, 2, &e, old.StartsAt.Add(-time.Hour)) == nil {
		t.Fatal("stale revision accepted")
	}
	next.ProblemIDs[0] = 9
	if CheckTransition(next, 1, &e, old.StartsAt.Add(-time.Hour)) == nil {
		t.Fatal("selection replacement accepted")
	}
}
