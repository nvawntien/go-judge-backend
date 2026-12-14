package contestoperation

import (
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"go-judge-system/services/submission/internal/domain/entity"
)

const finalRequestID = "10000000-0000-4000-8000-000000000001"
const finalContestID = "20000000-0000-4000-8000-000000000001"
const finalOtherID = "abcdefab-0000-4000-8000-000000000001"

func finalAdmission() Admission {
	return Admission{Binding: Binding{OperationID: "30000000-0000-4000-8000-000000000001", ContestID: finalContestID, UserID: "40000000-0000-4000-8000-000000000001", ProblemID: 42, SubmissionID: 101}, RegistrationID: "50000000-0000-4000-8000-000000000001", ScheduleRevision: 7, AdmittedAt: time.Date(2026, 12, 11, 10, 0, 0, 123456789, time.FixedZone("local", 7*3600))}
}

func TestFinalizationRequestRejectsUTCYearOverflow(t *testing.T) {
	for _, instant := range []time.Time{
		time.Date(9999, 12, 31, 23, 30, 0, 0, time.FixedZone("west", -3600)),
		time.Date(1, 1, 1, 0, 30, 0, 0, time.FixedZone("east", 3600)),
	} {
		a := finalAdmission()
		a.AdmittedAt = instant
		if _, err := NewFinalizationRequest(finalRequestID, finalContestID, []Admission{a}); err != ErrInvalid {
			t.Fatalf("accepted unrepresentable UTC year %d: %v", instant.UTC().Year(), err)
		}
	}
}

func finalEvidence(t *testing.T) (FinalizationRequest, FinalizationSnapshot) {
	t.Helper()
	r, err := NewFinalizationRequest(finalRequestID, finalContestID, []Admission{finalAdmission()})
	if err != nil {
		t.Fatal(err)
	}
	a := r.Admissions[0]
	done := a.AdmittedAt.Add(time.Minute)
	s := FinalizationSnapshot{RequestID: r.RequestID, ContestID: r.ContestID, SnapshotID: finalOtherID, Cutoff: done.Add(time.Minute), Complete: true, Operations: []FinalizedOperation{{Snapshot: Snapshot{Binding: a.Binding, State: Committed, Admission: &a, ReceivedAt: a.AdmittedAt, AttemptID: finalOtherID, AttemptRevision: 921, Status: entity.StatusAccepted, Verdict: entity.StatusAccepted, CompletedAt: &done}}}}
	return r, s
}

func TestFinalizationRequestCanonicalCopyAndDigest(t *testing.T) {
	a := finalAdmission()
	b := a
	b.OperationID = finalOtherID
	b.SubmissionID++
	input := []Admission{b, a}
	r, err := NewFinalizationRequest(finalRequestID, finalContestID, input)
	if err != nil {
		t.Fatal(err)
	}
	if r.Admissions[0].OperationID != a.OperationID || r.Admissions[0].AdmittedAt.Location() != time.UTC || r.Admissions[0].AdmittedAt.Nanosecond() != 123456789 || !r.Admissions[0].AdmittedAt.Equal(a.AdmittedAt) {
		t.Fatal("manifest was not sorted with lossless UTC normalization")
	}
	input[1].ScheduleRevision++
	if r.Admissions[0].ScheduleRevision != a.ScheduleRevision {
		t.Fatal("request aliases caller manifest")
	}
	digest, err := r.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if decoded, err := hex.DecodeString(digest); err != nil || len(decoded) != 32 {
		t.Fatalf("invalid SHA256 digest %q: %v", digest, err)
	}
	// Digest canonicalizes even a directly constructed request; request UUID is
	// the durable lookup key, not part of the manifest's content identity.
	permuted := FinalizationRequest{RequestID: finalOtherID, ContestID: finalContestID, Admissions: []Admission{b, a}}
	if got, err := permuted.Digest(); err != nil || got != digest {
		t.Fatalf("permutation/timezone/request key changed content identity: %v", err)
	}
	body, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var decoded FinalizationRequest
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if got, err := decoded.Digest(); err != nil || got != digest {
		t.Fatalf("JSON round trip lost native timestamp precision: %v", err)
	}
	for name, mutate := range map[string]func(*Admission){
		"operation":    func(a *Admission) { a.OperationID = finalOtherID },
		"user":         func(a *Admission) { a.UserID = finalOtherID },
		"problem":      func(a *Admission) { a.ProblemID++ },
		"submission":   func(a *Admission) { a.SubmissionID++ },
		"registration": func(a *Admission) { a.RegistrationID = finalOtherID },
		"revision":     func(a *Admission) { a.ScheduleRevision++ },
		"nanosecond":   func(a *Admission) { a.AdmittedAt = a.AdmittedAt.Add(time.Nanosecond) },
	} {
		t.Run(name, func(t *testing.T) {
			original, _ := NewFinalizationRequest(finalRequestID, finalContestID, []Admission{a})
			before, _ := original.Digest()
			changed := a
			mutate(&changed)
			after, err := (FinalizationRequest{RequestID: finalRequestID, ContestID: finalContestID, Admissions: []Admission{changed}}).Digest()
			if err != nil || before == after {
				t.Fatalf("field missing from identity: %v", err)
			}
		})
	}
	other := a
	other.ContestID = finalOtherID
	changed, _ := NewFinalizationRequest(finalRequestID, finalOtherID, []Admission{other})
	original, _ := NewFinalizationRequest(finalRequestID, finalContestID, []Admission{a})
	d1, _ := original.Digest()
	d2, _ := changed.Digest()
	if d1 == d2 {
		t.Fatal("contest omitted from digest")
	}
	one, _ := original.Digest()
	if one == digest {
		t.Fatal("manifest membership omitted from digest")
	}
	now := time.Now()
	monotonic := a
	monotonic.AdmittedAt = now
	normalized, err := NewFinalizationRequest(finalRequestID, finalContestID, []Admission{monotonic})
	if err != nil || normalized.Admissions[0].AdmittedAt != now.UTC().Round(0) {
		t.Fatal("monotonic timestamp not normalized")
	}
}

func TestFinalizationRequestRejectsInvalidManifest(t *testing.T) {
	for _, bad := range []string{"", "not-a-uuid", "00000000-0000-0000-0000-000000000000", strings.ToUpper(finalOtherID), strings.ReplaceAll(finalOtherID, "-", ""), " " + finalOtherID} {
		for _, field := range []string{"request", "contest", "operation", "user", "registration"} {
			t.Run(field+"/"+bad, func(t *testing.T) {
				a := finalAdmission()
				id, contest := finalRequestID, finalContestID
				switch field {
				case "request":
					id = bad
				case "contest":
					contest = bad
					a.ContestID = bad
				case "operation":
					a.OperationID = bad
				case "user":
					a.UserID = bad
				case "registration":
					a.RegistrationID = bad
				}
				r := FinalizationRequest{RequestID: id, ContestID: contest, Admissions: []Admission{a}}
				if _, err := NewFinalizationRequest(id, contest, r.Admissions); err != ErrInvalid {
					t.Fatalf("constructor: %v", err)
				}
				if digest, err := r.Digest(); err != ErrInvalid || digest != "" {
					t.Fatalf("digest: %q %v", digest, err)
				}
			})
		}
	}
	for name, mutate := range map[string]func(*Admission){
		"wrong_contest": func(a *Admission) { a.ContestID = finalOtherID },
		"problem":       func(a *Admission) { a.ProblemID = 0 },
		"submission":    func(a *Admission) { a.SubmissionID = -1 },
		"revision":      func(a *Admission) { a.ScheduleRevision = 0 },
		"zero_time":     func(a *Admission) { a.AdmittedAt = time.Time{} },
		"year_overflow": func(a *Admission) { a.AdmittedAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) },
	} {
		t.Run(name, func(t *testing.T) {
			a := finalAdmission()
			mutate(&a)
			if _, err := NewFinalizationRequest(finalRequestID, finalContestID, []Admission{a}); err != ErrInvalid {
				t.Fatalf("got %v", err)
			}
		})
	}
	for _, duplicate := range []string{"operation", "submission"} {
		t.Run("duplicate_"+duplicate, func(t *testing.T) {
			a := finalAdmission()
			b := a
			if duplicate == "operation" {
				b.SubmissionID++
			} else {
				b.OperationID = finalOtherID
			}
			if _, err := NewFinalizationRequest(finalRequestID, finalContestID, []Admission{a, b}); err != ErrInvalid {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestFinalizationSnapshotAcceptsTerminalAndFencedEvidence(t *testing.T) {
	for _, status := range []entity.Status{entity.StatusAccepted, entity.StatusWrongAnswer, entity.StatusTimeLimitExceed, entity.StatusMemoryLimitExceed, entity.StatusOutputLimitExceed, entity.StatusRuntimeError, entity.StatusCompilationError, entity.StatusSystemError} {
		t.Run(string(status), func(t *testing.T) {
			r, s := finalEvidence(t)
			s.Operations[0].Status = status
			s.Operations[0].Verdict = status
			if err := s.Validate(r); err != nil {
				t.Fatal(err)
			}
		})
	}
	r, s := finalEvidence(t)
	s.Operations[0] = FinalizedOperation{Snapshot: Snapshot{Binding: r.Admissions[0].Binding, State: Aborted}, FenceID: r.Admissions[0].OperationID}
	if err := s.Validate(r); err != nil {
		t.Fatal(err)
	}
}

func TestFinalizationSnapshotRejectsCorruptOrPendingCompleteEvidence(t *testing.T) {
	for name, mutate := range map[string]func(*FinalizationSnapshot){
		"request":            func(s *FinalizationSnapshot) { s.RequestID = finalOtherID },
		"contest":            func(s *FinalizationSnapshot) { s.ContestID = finalOtherID },
		"snapshot_id":        func(s *FinalizationSnapshot) { s.SnapshotID = "bad" },
		"zero_cutoff":        func(s *FinalizationSnapshot) { s.Cutoff = time.Time{} },
		"local_cutoff":       func(s *FinalizationSnapshot) { s.Cutoff = s.Cutoff.In(time.FixedZone("UTC alias", 0)) },
		"overflow_cutoff":    func(s *FinalizationSnapshot) { s.Cutoff = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) },
		"missing_row":        func(s *FinalizationSnapshot) { s.Operations = nil },
		"extra_row":          func(s *FinalizationSnapshot) { s.Operations = append(s.Operations, s.Operations[0]) },
		"binding":            func(s *FinalizationSnapshot) { s.Operations[0].SubmissionID++ },
		"missing_admission":  func(s *FinalizationSnapshot) { s.Operations[0].Admission = nil },
		"registration_drift": func(s *FinalizationSnapshot) { s.Operations[0].Admission.RegistrationID = finalOtherID },
		"revision_drift":     func(s *FinalizationSnapshot) { s.Operations[0].Admission.ScheduleRevision++ },
		"time_drift": func(s *FinalizationSnapshot) {
			s.Operations[0].Admission.AdmittedAt = s.Operations[0].Admission.AdmittedAt.Add(time.Nanosecond)
		},
		"attempt":          func(s *FinalizationSnapshot) { s.Operations[0].AttemptID = "bad" },
		"attempt_revision": func(s *FinalizationSnapshot) { s.Operations[0].AttemptRevision = 0 },
		"verdict":          func(s *FinalizationSnapshot) { s.Operations[0].Verdict = entity.StatusWrongAnswer },
		"completed":        func(s *FinalizationSnapshot) { s.Operations[0].CompletedAt = nil },
		"local_completed": func(s *FinalizationSnapshot) {
			v := s.Operations[0].CompletedAt.In(time.FixedZone("local", 3600))
			s.Operations[0].CompletedAt = &v
		},
		"overflow_completed": func(s *FinalizationSnapshot) {
			v := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
			s.Operations[0].CompletedAt = &v
		},
		"zero_received": func(s *FinalizationSnapshot) { s.Operations[0].ReceivedAt = time.Time{} },
		"local_received": func(s *FinalizationSnapshot) {
			s.Operations[0].ReceivedAt = s.Operations[0].ReceivedAt.In(time.FixedZone("local", 3600))
		},
		"overflow_received": func(s *FinalizationSnapshot) {
			s.Operations[0].ReceivedAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
		},
		"committed_fence": func(s *FinalizationSnapshot) { s.Operations[0].FenceID = s.Operations[0].OperationID },
		"pending_attempt": func(s *FinalizationSnapshot) {
			s.Operations[0].Status = entity.StatusPending
			s.Operations[0].Verdict = ""
			s.Operations[0].CompletedAt = nil
		},
		"judging_attempt": func(s *FinalizationSnapshot) {
			s.Operations[0].Status = entity.StatusJudging
			s.Operations[0].Verdict = ""
			s.Operations[0].CompletedAt = nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, s := finalEvidence(t)
			mutate(&s)
			if err := s.Validate(r); err != ErrUnavailable {
				t.Fatalf("got %v", err)
			}
		})
	}
	for _, state := range []State{Unknown, InFlight, Prepared, Aborted} {
		t.Run(string(state), func(t *testing.T) {
			r, s := finalEvidence(t)
			s.Operations[0] = FinalizedOperation{Snapshot: Snapshot{Binding: r.Admissions[0].Binding, State: state}}
			if err := s.Validate(r); err != ErrUnavailable {
				t.Fatalf("unfenced/nonterminal state accepted: %v", err)
			}
			if state == Aborted {
				s.Operations[0].FenceID = finalOtherID
				if s.Validate(r) != ErrUnavailable {
					t.Fatal("foreign fence accepted")
				}
				s.Operations[0].FenceID = r.Admissions[0].OperationID
				s.Operations[0].AttemptID = finalOtherID
				if s.Validate(r) != ErrUnavailable {
					t.Fatal("aborted row retained attempt")
				}
			}
		})
	}
	r, s := finalEvidence(t)
	r.RequestID = "bad"
	if s.Validate(r) != ErrUnavailable {
		t.Fatal("invalid request accepted")
	}
}

func TestFinalizationSnapshotPendingAndEmptyShapes(t *testing.T) {
	r, _ := finalEvidence(t)
	pending := FinalizationSnapshot{RequestID: r.RequestID, ContestID: r.ContestID}
	if err := pending.Validate(r); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*FinalizationSnapshot){
		"snapshot":   func(s *FinalizationSnapshot) { s.SnapshotID = finalOtherID },
		"cutoff":     func(s *FinalizationSnapshot) { s.Cutoff = time.Now().UTC() },
		"operations": func(s *FinalizationSnapshot) { s.Operations = []FinalizedOperation{{}} },
		"request":    func(s *FinalizationSnapshot) { s.RequestID = finalOtherID },
		"contest":    func(s *FinalizationSnapshot) { s.ContestID = finalOtherID },
	} {
		t.Run(name, func(t *testing.T) {
			s := pending
			mutate(&s)
			if s.Validate(r) != ErrUnavailable {
				t.Fatal("partial pending result accepted")
			}
		})
	}
	empty, err := NewFinalizationRequest(finalRequestID, finalContestID, nil)
	if err != nil || !reflect.DeepEqual(empty.Admissions, []Admission{}) {
		t.Fatalf("empty manifest: %v", err)
	}
	explicit, _ := NewFinalizationRequest(finalRequestID, finalContestID, []Admission{})
	d1, _ := empty.Digest()
	d2, _ := explicit.Digest()
	if d1 != d2 {
		t.Fatal("nil and empty identity differ")
	}
	complete := FinalizationSnapshot{RequestID: empty.RequestID, ContestID: empty.ContestID, SnapshotID: finalOtherID, Cutoff: time.Date(2026, 12, 11, 0, 0, 0, 123456789, time.UTC), Complete: true}
	if err := complete.Validate(empty); err != nil {
		t.Fatal(err)
	}
}

func TestFinalizationSnapshotMixedRowsUseCanonicalManifestOrder(t *testing.T) {
	r, s := finalEvidence(t)
	second := r.Admissions[0]
	second.OperationID = finalOtherID
	second.SubmissionID++
	// Request order need not match the canonical snapshot order.
	r.Admissions = []Admission{second, r.Admissions[0]}
	s.Operations = append(s.Operations, FinalizedOperation{Snapshot: Snapshot{Binding: second.Binding, State: Aborted}, FenceID: second.OperationID})
	if err := s.Validate(r); err != nil {
		t.Fatal(err)
	}
	s.Operations[0], s.Operations[1] = s.Operations[1], s.Operations[0]
	if s.Validate(r) != ErrUnavailable {
		t.Fatal("noncanonical result order accepted")
	}
	s.Operations[0], s.Operations[1] = s.Operations[1], s.Operations[0]
	s.Operations[1] = s.Operations[0]
	if s.Validate(r) != ErrUnavailable {
		t.Fatal("duplicate result replaced required operation")
	}
}
