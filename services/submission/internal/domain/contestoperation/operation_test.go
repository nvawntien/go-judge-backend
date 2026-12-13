package contestoperation

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/submission/internal/domain/entity"
)

func TestCanonicalRequestHashRejectsMutatedRetries(t *testing.T) {
	r := Request{OperationID: uuid.NewString(), ContestID: uuid.NewString(), UserID: uuid.NewString(), ProblemID: 42, Language: entity.LanguageGo, SourceCode: "package main\nfunc main(){}"}
	hash, err := r.Hash()
	if err != nil {
		t.Fatal(err)
	}
	o := Operation{Binding: Binding{OperationID: r.OperationID, ContestID: r.ContestID, UserID: r.UserID, ProblemID: r.ProblemID, SubmissionID: 1}, RequestHash: hash}
	for _, change := range []func(*Request){func(r *Request) { r.SourceCode += "\n" }, func(r *Request) { r.Language = entity.LanguagePython }, func(r *Request) { r.UserID = uuid.NewString() }, func(r *Request) { r.ProblemID++ }, func(r *Request) { r.ContestID = uuid.NewString() }} {
		changed := r
		change(&changed)
		if o.Check(changed) != ErrConflict {
			t.Fatal("changed logical request retained hash")
		}
	}
	for _, id := range []string{"00000000-0000-0000-0000-000000000000", "9E526EAF-3212-41BD-9F50-2121A012AC91", "9e526eaf321241bd9f502121a012ac91", " 9e526eaf-3212-41bd-9f50-2121a012ac91"} {
		if CanonicalUUID(id) {
			t.Fatal("noncanonical UUID accepted")
		}
	}
	r.SourceCode = strings.Repeat("x", entity.MaxSourceCodeBytes+1)
	if _, err := r.Hash(); err != ErrInvalid {
		t.Fatal("unbounded source")
	}
}

func TestReconciliationEvidenceShapeAndOrderedDigest(t *testing.T) {
	b := Binding{OperationID: uuid.NewString(), ContestID: uuid.NewString(), UserID: uuid.NewString(), ProblemID: 42, SubmissionID: 101}
	a := Admission{Binding: b, RegistrationID: uuid.NewString(), ScheduleRevision: 1, AdmittedAt: time.Date(2026, 12, 11, 0, 0, 0, 123456789, time.UTC)}
	done := time.Date(2026, 12, 11, 0, 1, 0, 0, time.UTC)
	good := Snapshot{Binding: b, State: Committed, Admission: &a, ReceivedAt: a.AdmittedAt, AttemptID: uuid.NewString(), AttemptRevision: 921, Status: entity.StatusAccepted, Verdict: entity.StatusAccepted, CompletedAt: &done}
	if err := good.Validate(b); err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(good)
	var recovered Snapshot
	if err := json.Unmarshal(encoded, &recovered); err != nil || recovered.Validate(b) != nil || !recovered.Admission.Equal(a) {
		t.Fatal("evidence lost timestamp precision")
	}
	for _, change := range []func(*Snapshot){func(s *Snapshot) { s.AttemptRevision = 0 }, func(s *Snapshot) { s.CompletedAt = nil }, func(s *Snapshot) { s.Verdict = entity.StatusWrongAnswer }, func(s *Snapshot) { s.State = Aborted }, func(s *Snapshot) { s.Admission = nil }, func(s *Snapshot) { s.Status = entity.StatusPending }} {
		changed := good
		change(&changed)
		if changed.Validate(b) == nil {
			t.Fatal("contradictory durable evidence accepted")
		}
	}
	other := b
	other.OperationID = uuid.NewString()
	d1, _ := BindingDigest([]Binding{b, other})
	d2, _ := BindingDigest([]Binding{other, b})
	d3, _ := BindingDigest([]Binding{b, other, b})
	if d1 == d2 || d1 == d3 {
		t.Fatal("binding list order or duplicate omitted from identity")
	}
	if _, err := BindingDigest(make([]Binding, 101)); err != ErrInvalid {
		t.Fatal("unbounded digest")
	}
}
