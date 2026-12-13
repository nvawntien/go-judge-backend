package dto

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCreateSubmissionContestJSONValidation(t *testing.T) {
	const id = `"12345678-abcd-4321-8123-123456789abc"`
	const base = `"problem_id":9223372036854775807,"language":"GO","source_code":" \nπ\r\n "`
	tests := []struct {
		name, fields string
		valid        bool
	}{
		{"practice", ``, true},
		{"paired", `,"contest_id":` + id + `,"operation_id":` + id, true},
		{"ignored untrusted", `,"user_id":123,"priority":"contest","admission":{},"nested":{"contest_id":null}`, true},
		{"partial contest", `,"contest_id":` + id, false},
		{"partial operation", `,"operation_id":` + id, false},
		{"nulls", `,"contest_id":null,"operation_id":null`, false},
		{"null contest", `,"contest_id":null,"operation_id":` + id, false},
		{"empty", `,"contest_id":"","operation_id":` + id, false},
		{"number", `,"contest_id":12,"operation_id":` + id, false},
		{"bool", `,"contest_id":true,"operation_id":` + id, false},
		{"array", `,"contest_id":[],"operation_id":` + id, false},
		{"object", `,"contest_id":{},"operation_id":` + id, false},
		{"malformed", `,"contest_id":"oops","operation_id":` + id, false},
		{"zero", `,"contest_id":"00000000-0000-0000-0000-000000000000","operation_id":` + id, false},
		{"upper uuid", `,"contest_id":` + strings.ToUpper(id) + `,"operation_id":` + id, false},
		{"compact uuid", `,"contest_id":"12345678abcd43218123123456789abc","operation_id":` + id, false},
		{"space uuid", `,"contest_id":" 12345678-abcd-4321-8123-123456789abc","operation_id":` + id, false},
		{"case alias", `,"Contest_ID":` + id + `,"operation_id":` + id, false},
		{"unicode case alias", `,"conteſt_id":` + id + `,"operation_id":` + id, false},
		{"operation alias", `,"contest_id":` + id + `,"OPERATION_ID":` + id, false},
		{"duplicate", `,"contest_id":` + id + `,"contest_id":` + id + `,"operation_id":` + id, false},
		{"duplicate operation", `,"contest_id":` + id + `,"operation_id":` + id + `,"operation_id":` + id, false},
		{"escaped duplicate", `,"contest_id":` + id + `,"contest_\u0069d":` + id + `,"operation_id":` + id, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req CreateSubmissionRequest
			err := json.Unmarshal([]byte(`{`+base+tt.fields+`}`), &req)
			if (err == nil) != tt.valid {
				t.Fatalf("error=%v valid=%v", err, tt.valid)
			}
			if tt.valid && (req.ProblemID != 9223372036854775807 || req.SourceCode != " \nπ\r\n ") {
				t.Fatalf("lossy decode: %+v", req)
			}
			if !tt.valid && req.ValidateContestFields() == nil {
				t.Fatal("failed decode must not become practice")
			}
		})
	}
	for _, raw := range []string{`null`, `[]`, `{} {}`, `{"problem_id":1.5}`, `{"problem_id":9223372036854775808}`, `{"problem_id":"42"}`} {
		var req CreateSubmissionRequest
		if json.Unmarshal([]byte(raw), &req) == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestCreateSubmissionDirectContestPairValidation(t *testing.T) {
	id, empty, bad := "12345678-abcd-4321-8123-123456789abc", "", "bad"
	for _, req := range []CreateSubmissionRequest{{ContestID: &id}, {OperationID: &id}, {ContestID: &empty, OperationID: &id}, {ContestID: &id, OperationID: &bad}} {
		if req.ValidateContestFields() == nil {
			t.Fatalf("accepted %+v", req)
		}
	}
	var reused CreateSubmissionRequest
	if err := json.Unmarshal([]byte(`{"contest_id":null}`), &reused); err == nil {
		t.Fatal("accepted null")
	}
	if err := json.Unmarshal([]byte(`{"problem_id":42}`), &reused); err != nil || reused.ValidateContestFields() != nil || reused.ContestID != nil {
		t.Fatalf("reuse: %+v %v", reused, err)
	}
}
