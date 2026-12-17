package reviewlifecycle

import "testing"

func quizBinding(review, content string) FrozenBinding {
	return FrozenBinding{ReviewID: review, ContentID: content, RevisionID: id5, Kind: Quiz, ValidatorRevision: QuizValidatorRevision}
}

func TestFrozenReviewInputBinding(t *testing.T) {
	quiz := quizBinding(id1, id2)
	problem := FrozenBinding{ReviewID: id1, ContentID: id2, RevisionID: id3, Kind: Problem, DatasetID: id4, ReferenceSolutionRevisionID: id5}
	for _, b := range []FrozenBinding{quiz, problem} {
		if b.Validate() != nil {
			t.Fatal("valid binding rejected")
		}
	}
	cases := []FrozenBinding{{}, quiz, quiz, quiz, problem, problem, problem}
	cases[1].ValidatorRevision = "unknown"
	cases[2].DatasetID = id4
	cases[3].Kind = "unknown"
	cases[4].DatasetID = "1"
	cases[5].ReferenceSolutionRevisionID = ""
	cases[6].ValidatorRevision = QuizValidatorRevision
	for i, b := range cases {
		if b.Validate() != ErrInvalid {
			t.Fatalf("case%d accepted", i)
		}
	}
}

func TestReviewReservationCrossKindLimitAndUncertainty(t *testing.T) {
	first := quizBinding(id1, id1)
	second := FrozenBinding{ReviewID: id2, ContentID: id2, RevisionID: id5, Kind: Problem, DatasetID: id3, ReferenceSolutionRevisionID: id4}
	third := quizBinding(id3, id3)
	existing := []Reservation{{id5, first, Precheck}, {id5, second, Pending}, {id5, third, Claimed}}
	// The unresolved precheck consumes its slot just like Pending and claimed.
	if _, err := Reserve(id5, quizBinding(id4, id4), existing); err != ErrLimit {
		t.Fatalf("fourth: %v", err)
	}
	for i := range existing {
		replayed, err := Reserve(id5, existing[i].Binding, existing)
		if err != nil || len(replayed) != 3 {
			t.Fatalf("retry at limit: %v", err)
		}
	}
	// Only a definite terminal outcome releases this reservation.
	for _, terminal := range []State{PrecheckFailed, Decided, Superseded} {
		copy := append([]Reservation(nil), existing...)
		copy[0].State = terminal
		if result, err := Reserve(id5, quizBinding(id4, id4), copy); err != nil || len(result) != 4 {
			t.Fatalf("terminal%s: %v", terminal, err)
		}
	}
}

func TestReviewReservationBindingAndIsolation(t *testing.T) {
	original := Reservation{id5, quizBinding(id1, id2), Precheck}
	existing := []Reservation{original}
	changed := original.Binding
	changed.RevisionID = id4
	if _, err := Reserve(id5, changed, existing); err != ErrConflict {
		t.Fatalf("changed revision: %v", err)
	}
	otherCycle := original.Binding
	otherCycle.ReviewID = id3
	if _, err := Reserve(id5, otherCycle, existing); err != ErrConflict {
		t.Fatalf("second live cycle: %v", err)
	}
	if _, err := Reserve(id4, quizBinding(id3, id3), existing); err != ErrInvalid {
		t.Fatalf("foreign author: %v", err)
	}
	if _, err := Reserve(id5, quizBinding(id3, id3), append(existing, original)); err != ErrInvalid {
		t.Fatalf("duplicate authority: %v", err)
	}
	result, err := Reserve(id5, original.Binding, existing)
	if err != nil {
		t.Fatal(err)
	}
	result[0].State = Superseded
	if existing[0] != original {
		t.Fatal("result aliases input")
	}
	terminal := []Reservation{{id5, original.Binding, Superseded}}
	result, err = Reserve(id5, original.Binding, terminal)
	if err != nil || len(result) != 1 || result[0].State != Superseded {
		t.Fatal("terminal retry reactivated review")
	}
	for _, bad := range []Reservation{{id5, original.Binding, "timeout"}, {id5, FrozenBinding{}, Precheck}} {
		if _, err := Reserve(id5, quizBinding(id3, id3), []Reservation{bad}); err != ErrInvalid {
			t.Fatalf("malformed authority: %v", err)
		}
	}
}

func TestReviewLifecycleTransitionTopology(t *testing.T) {
	allowed := map[[2]State]bool{
		{Precheck, Pending}: true, {Precheck, PrecheckFailed}: true, {Precheck, Superseded}: true,
		{Pending, Claimed}: true, {Pending, Superseded}: true,
		{Claimed, Pending}: true, {Claimed, Decided}: true, {Claimed, Superseded}: true,
	}
	states := []State{Precheck, PrecheckFailed, Pending, Claimed, Decided, Superseded, "unknown"}
	for _, from := range states {
		for _, to := range states {
			err := Transition(from, to)
			if (err == nil) != allowed[[2]State{from, to}] {
				t.Fatalf("%s→%s: %v", from, to, err)
			}
		}
	}
}

func TestReviewReservationCreationAndCorruption(t *testing.T) {
	binding := quizBinding(id1, id1)
	created, err := Reserve(id5, binding, nil)
	if err != nil || len(created) != 1 || created[0] != (Reservation{id5, binding, Precheck}) {
		t.Fatalf("new reservation: %v", err)
	}
	if _, err := Reserve("invalid", binding, nil); err != ErrInvalid {
		t.Fatalf("invalid author: %v", err)
	}
	if _, err := Reserve(id5, FrozenBinding{}, nil); err != ErrInvalid {
		t.Fatalf("invalid binding: %v", err)
	}
	corrupt := []Reservation{
		{id5, quizBinding(id1, id1), Pending},
		{id5, quizBinding(id2, id2), Claimed},
		{id5, quizBinding(id3, id3), Precheck},
		{id5, quizBinding(id4, id4), Precheck},
	}
	if _, err := Reserve(id5, binding, corrupt); err != ErrInvalid {
		t.Fatalf("already violated limit: %v", err)
	}
	// A corrupt duplicate live content must also fail when reserving another item.
	corrupt = []Reservation{
		{id5, quizBinding(id1, id1), Pending},
		{id5, quizBinding(id2, id1), Precheck},
	}
	if _, err := Reserve(id5, quizBinding(id3, id3), corrupt); err != ErrInvalid {
		t.Fatalf("duplicate live content: %v", err)
	}
}
