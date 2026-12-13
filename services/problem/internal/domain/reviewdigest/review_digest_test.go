package reviewdigest

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func dueForTest() Instant { return NewInstant(time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)) }

func bindingForTest() Binding {
	return Binding{RequestID: "8bf9d3fe-96d5-4d66-9746-01d945bf0321", Caller: "spiffe://astracode/notification", Purpose: CountsPurpose, Due: dueForTest()}
}

func snapshotForTest() Snapshot {
	return Snapshot{ID: "f1432faa-7839-42b9-a016-6c2af7efb021", ObservedAt: NewInstant(dueForTest().Time().Add(time.Minute)), ExpiresAt: NewInstant(dueForTest().Time().Add(15 * time.Minute)), ProblemCount: 3, QuizCount: 4}
}

func TestReviewDigestValidation(t *testing.T) {
	valid := bindingForTest()
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"", "00000000-0000-0000-0000-000000000000", strings.ToUpper(valid.RequestID), "urn:uuid:" + valid.RequestID, strings.ReplaceAll(valid.RequestID, "-", ""), " " + valid.RequestID} {
		t.Run("uuid_"+value, func(t *testing.T) {
			if !errors.Is(ValidateUUID(value), ErrInvalidArgument) {
				t.Fatal("accepted malformed or noncanonical UUID")
			}
		})
	}
	for _, instant := range []Instant{{Seconds: minTimestampSeconds - 1}, {Seconds: maxTimestampSeconds + 1}, {Seconds: 1, Nanos: -1}, {Seconds: 1, Nanos: 1000000000}} {
		if !errors.Is(instant.Validate(), ErrInvalidArgument) {
			t.Fatal("accepted malformed native timestamp")
		}
	}
	for _, instant := range []Instant{{Seconds: minTimestampSeconds}, {Seconds: maxTimestampSeconds, Nanos: 999999999}} {
		if err := instant.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	for _, mutate := range []func(*Binding){func(b *Binding) { b.Caller = " " }, func(b *Binding) { b.Caller = strings.Repeat("x", 513) }, func(b *Binding) { b.Purpose = "other" }, func(b *Binding) { b.Due.Nanos = -1 }} {
		changed := valid
		mutate(&changed)
		if !errors.Is(changed.Validate(), ErrInvalidArgument) {
			t.Fatal("accepted invalid binding")
		}
	}
}

func TestReviewDigestWindow(t *testing.T) {
	due := dueForTest()
	for _, tc := range []struct {
		name  string
		now   time.Time
		input Instant
		want  error
	}{
		{"before", due.Time().Add(-time.Nanosecond), due, ErrFailedPrecondition},
		{"inclusive_due", due.Time(), due, nil},
		{"last_nanosecond", due.Time().Add(15*time.Minute - time.Nanosecond), due, nil},
		{"exclusive_expiry", due.Time().Add(15 * time.Minute), due, ErrFailedPrecondition},
		{"historical", due.Time().Add(time.Minute), NewInstant(due.Time().Add(-24 * time.Hour)), ErrFailedPrecondition},
		{"future_day", due.Time().Add(time.Minute), NewInstant(due.Time().Add(24 * time.Hour)), ErrFailedPrecondition},
		{"wrong_due_precision", due.Time().Add(time.Minute), NewInstant(due.Time().Add(time.Nanosecond)), ErrFailedPrecondition},
		{"malformed_native", due.Time(), Instant{Seconds: due.Seconds, Nanos: -1}, ErrInvalidArgument},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expires, err := Window(tc.now, tc.input)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if err == nil && expires != NewInstant(due.Time().Add(15*time.Minute)) {
				t.Fatal("wrong expiry")
			}
		})
	}
}

func TestReviewDigestCountBounds(t *testing.T) {
	binding := bindingForTest()
	for _, tc := range []struct {
		problem, quiz int64
		want          error
	}{{0, 0, nil}, {MaxCount, MaxCount, nil}, {MaxCount + 1, 0, ErrOutOfRange}, {0, MaxCount + 1, ErrOutOfRange}, {-1, 0, ErrOutOfRange}, {0, -1, ErrOutOfRange}} {
		snapshot := snapshotForTest()
		snapshot.ProblemCount, snapshot.QuizCount = tc.problem, tc.quiz
		if err := snapshot.Validate(binding); !errors.Is(err, tc.want) {
			t.Fatalf("counts (%d,%d): %v", tc.problem, tc.quiz, err)
		}
	}
}

func TestReviewDigestNativePrecision(t *testing.T) {
	binding := bindingForTest()
	snapshot := snapshotForTest()
	snapshot.ObservedAt.Nanos = 123456789
	if err := snapshot.Validate(binding); err != nil {
		t.Fatal(err)
	}
	if got := NewInstant(snapshot.ObservedAt.Time()); got != snapshot.ObservedAt {
		t.Fatalf("lost native precision: %#v", got)
	}
	if snapshot.ObservedAt.Compare(Instant{Seconds: snapshot.ObservedAt.Seconds, Nanos: 123456788}) != 1 || snapshot.ObservedAt.Compare(snapshot.ObservedAt) != 0 || snapshot.ObservedAt.Compare(Instant{Seconds: snapshot.ObservedAt.Seconds + 1}) != -1 {
		t.Fatal("incorrect exact timestamp ordering")
	}
	for _, mutate := range []func(*Snapshot){
		func(s *Snapshot) { s.ID = "00000000-0000-0000-0000-000000000000" },
		func(s *Snapshot) { s.ObservedAt = NewInstant(binding.Due.Time().Add(-time.Nanosecond)) },
		func(s *Snapshot) { s.ObservedAt = s.ExpiresAt },
		func(s *Snapshot) { s.ExpiresAt.Nanos = 1 },
		func(s *Snapshot) { s.ObservedAt.Nanos = 1000000000 },
	} {
		bad := snapshot
		mutate(&bad)
		if !errors.Is(bad.Validate(binding), ErrUnavailable) {
			t.Fatal("accepted corrupt snapshot evidence")
		}
	}
}
