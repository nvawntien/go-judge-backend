package practice

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/domain"
)

const eventID = "a1111111-1111-4111-8111-111111111111"
const userID = "b2222222-2222-4222-8222-222222222222"
const attemptID = "c3333333-3333-4333-8333-333333333333"
const quizID = "d4444444-4444-4444-8444-444444444444"
const contestID = "e5555555-5555-4555-8555-555555555555"
const occurred = "2026-12-12T10:30:00Z"

type record struct{ topic, key, value string }

func submission(submissionID, problemID, verdict string) record {
	data := fmt.Sprintf(`{"user_id":%q,"submission_id":%s,"problem_id":%s,"attempt_id":%q,"submitted_at":%q,"verdict":%q,"attempt_revision":"9223372036854775807","completed_at":%q,"track":"dsa"}`, userID, submissionID, problemID, attemptID, occurred, verdict, occurred)
	return record{"astracode.submission.events", submissionID, envelope("astracode/submission-service", judgedType, submissionID, data)}
}
func quiz(correct string) record {
	data := fmt.Sprintf(`{"user_id":%q,"quiz_id":%q,"quiz_attempt_id":%q,"correct":%s,"track":"beyond-leetcode"}`, userID, quizID, attemptID, correct)
	return record{"astracode.problem.events", attemptID, envelope("astracode/problem-service", answeredType, attemptID, data)}
}
func envelope(source, kind, subject, data string) string {
	return fmt.Sprintf(`{"specversion":"1.0","id":%q,"source":%q,"type":%q,"subject":%q,"time":%q,"datacontenttype":"application/json","data":%s}`, eventID, source, kind, subject, occurred, data)
}
func decode(r record) (Fact, error) { return Decode(r.topic, []byte(r.key), []byte(r.value)) }
func replace(t *testing.T, r record, old, next string) record {
	t.Helper()
	if !strings.Contains(r.value, old) {
		t.Fatalf("missing replacement target %q", old)
	}
	r.value = strings.Replace(r.value, old, next, 1)
	return r
}
func reject(t *testing.T, r record) {
	t.Helper()
	key, value := []byte(r.key), []byte(r.value)
	beforeKey, beforeValue := bytes.Clone(key), bytes.Clone(value)
	fact, err := Decode(r.topic, key, value)
	if err == nil || !reflect.DeepEqual(fact, Fact{}) {
		t.Fatalf("expected empty rejected fact, got %+v, %v", fact, err)
	}
	if !bytes.Equal(key, beforeKey) || !bytes.Equal(value, beforeValue) {
		t.Fatal("decoder mutated input")
	}
	if err.Error() != ErrInvalid.Error() && err.Error() != ErrUnsupported.Error() {
		t.Fatalf("unexpected error carrying input: %v", err)
	}
}

func TestDecodeExactInt64AndOutcomes(t *testing.T) {
	for _, id := range []string{"1", "9007199254740993", "9223372036854775807"} {
		for _, verdict := range []string{"accepted", "wrong_answer", "time_limit_exceeded", "memory_limit_exceeded", "output_limit_exceeded", "runtime_error", "compilation_error", "system_error"} {
			t.Run(id+"/"+verdict, func(t *testing.T) {
				r := submission(id, id, verdict)
				key, value := []byte(r.key), []byte(r.value)
				before := bytes.Clone(value)
				f, err := Decode(r.topic, key, value)
				if err != nil {
					t.Fatal(err)
				}
				if f.Source != "astracode/submission-service" || f.EventID != eventID || f.EventType != judgedType || f.UserID != userID || f.Subject != id || f.AttemptID != attemptID || f.Track != contenttrack.DSA || f.Item != (domain.Item{Kind: domain.Problem, ID: id}) || f.Success != (verdict == "accepted") || f.AttemptRevision != 9223372036854775807 || f.Contest != nil {
					t.Fatalf("wrong fact: %+v", f)
				}
				expected, _ := time.Parse(time.RFC3339, occurred)
				if !f.Time.Equal(expected) || !f.SubmittedAt.Equal(expected) || !f.CompletedAt.Equal(expected) {
					t.Fatal("lost timestamps")
				}
				n, err := json.Number(id).Int64()
				if err != nil || f.SubmissionID != n {
					t.Fatal("rounded submission ID")
				}
				if !bytes.Equal(before, value) || string(key) != r.key {
					t.Fatal("input mutated")
				}
			})
		}
	}
	// Different numeric identities must not become conflated.
	f, err := decode(submission("9007199254740993", "9223372036854775807", "accepted"))
	if err != nil || f.Subject != "9007199254740993" || f.Item.ID != "9223372036854775807" {
		t.Fatalf("lost identity: %+v %v", f, err)
	}
}

func TestDecodeQuizCorrectAndWrong(t *testing.T) {
	for _, correct := range []string{"true", "false"} {
		f, err := decode(quiz(correct))
		if err != nil {
			t.Fatal(err)
		}
		if f.Source != "astracode/problem-service" || f.EventID != eventID || f.EventType != answeredType || f.UserID != userID || f.Subject != attemptID || f.AttemptID != attemptID || f.Item != (domain.Item{Kind: domain.Quiz, ID: quizID}) || f.Success != (correct == "true") || f.Track != contenttrack.BeyondLeetcode || f.Contest != nil || f.SubmissionID != 0 {
			t.Fatalf("wrong quiz fact: %+v", f)
		}
	}
}

func TestDecodeContestContextAndOptionalCompatibility(t *testing.T) {
	r := submission("42", "17", "accepted")
	r = replace(t, r, `"track":"dsa"`, fmt.Sprintf(`"track":"dsa","contest_id":%q,"admitted_at":%q`, contestID, occurred))
	f, err := decode(r)
	if err != nil || f.Contest == nil || f.Contest.ID != contestID || f.Contest.AdmittedAt.Format(time.RFC3339) != occurred {
		t.Fatalf("contest: %+v %v", f, err)
	}
	for _, r := range []record{r, quiz("true")} {
		original, err := decode(r)
		if err != nil {
			t.Fatal(err)
		}
		// Unknown numeric values must stay opaque, even beyond int64/float64 range.
		r = replace(t, r, `"data":{`, `"Source":"opaque optional extension","extension":{"nested":null,"huge":1e9999},"correlationid":"`+eventID+`","data":{"new_revision":"not-a-revision","optional_number":999999999999999999999999999999,`)
		f, err := decode(r)
		if err != nil || !reflect.DeepEqual(original, f) {
			t.Fatalf("optional compatibility failed: %+v %v", f, err)
		}
	}
}

func TestDecodeRequiredAndTypedFields(t *testing.T) {
	for _, r := range []record{submission("42", "17", "accepted"), quiz("false")} {
		var env map[string]json.RawMessage
		if err := json.Unmarshal([]byte(r.value), &env); err != nil {
			t.Fatal(err)
		}
		var data map[string]json.RawMessage
		if err := json.Unmarshal(env["data"], &data); err != nil {
			t.Fatal(err)
		}
		for level, fields := range map[string]map[string]json.RawMessage{"envelope": env, "data": data} {
			for key := range fields {
				for _, mode := range []string{"missing", "null", "wrong-type"} {
					t.Run(r.topic+"/"+level+"/"+key+"/"+mode, func(t *testing.T) {
						changed := make(map[string]json.RawMessage)
						for k, v := range fields {
							changed[k] = v
						}
						switch mode {
						case "missing":
							delete(changed, key)
						case "null":
							changed[key] = json.RawMessage(`null`)
						case "wrong-type":
							changed[key] = json.RawMessage(`[]`)
						}
						raw, err := json.Marshal(changed)
						if err != nil {
							t.Fatal(err)
						}
						candidate := r
						if level == "envelope" {
							candidate.value = string(raw)
						} else {
							outer := make(map[string]json.RawMessage)
							for k, v := range env {
								outer[k] = v
							}
							outer["data"] = raw
							raw, err = json.Marshal(outer)
							if err != nil {
								t.Fatal(err)
							}
							candidate.value = string(raw)
						}
						reject(t, candidate)
					})
				}
			}
		}
	}
}

func TestDecodeRejectsMalformedAuthority(t *testing.T) {
	for _, r := range []record{submission("42", "17", "accepted"), quiz("true")} {
		for _, topic := range []string{"judge.submission.results", "judge.submission.jobs", "runcode.results", "astracode.client.events", "astracode.quiz.events", ""} {
			bad := r
			bad.topic = topic
			reject(t, bad)
		}
		bad := r
		bad.key = "wrong"
		reject(t, bad)
		bad = r
		bad.key = ""
		reject(t, bad)
		for _, pair := range [][2]string{
			{`"specversion":"1.0"`, `"specversion":"2.0"`},
			{`"source":`, `"source":"astracode/client-service","source":`},
			{`"source":"astracode/`, `"source":"astracode/forged-`},
			{`"type":"astracode.`, `"type":"client.`},
			{`"datacontenttype":"application/json"`, `"datacontenttype":"text/json"`},
			{`"id":"` + eventID + `"`, `"id":"not-uuid"`},
			{`"user_id":"` + userID + `"`, `"user_id":"not-uuid"`},
			{`"data":{`, `"data_base64":"e30=","data":{`},
			{`"data":{`, `"correlationid":null,"data":{`},
			{`"data":{`, `"correlationid":"` + strings.ToUpper(eventID) + `","data":{`},
			{`"track":"dsa"`, `"track":"system-design"`},
		} {
			// Track replacement only applies to the submission fixture.
			if strings.Contains(r.value, pair[0]) {
				reject(t, replace(t, r, pair[0], pair[1]))
			}
		}
		for _, stamp := range []string{"2026-12-12T10:30:00+00:00", "2026-02-30T10:30:00Z", "2026-12-12T1:30:00Z", "2026-12-12T10:30:00,1Z", "2026-12-12T10:30:00.Z", "not-a-time"} {
			reject(t, replace(t, r, `"time":"`+occurred+`"`, `"time":"`+stamp+`"`))
		}
		for _, raw := range []string{"", "null", "[]", r.value + ` {}`, r.value + ` garbage`, strings.Replace(r.value, "dsa", string([]byte{0xff}), 1)} {
			if raw == r.value {
				continue
			}
			bad := r
			bad.value = raw
			reject(t, bad)
		}
	}
	raw := record{topic: "judge.submission.results", key: "42", value: `{"submission_id":42,"attempt_id":"` + attemptID + `","verdict":"accepted"}`}
	reject(t, raw)
}

func TestDecodeRejectsDuplicateKnownKeys(t *testing.T) {
	for _, r := range []record{submission("42", "17", "accepted"), quiz("true")} {
		var env, data map[string]json.RawMessage
		if err := json.Unmarshal([]byte(r.value), &env); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(env["data"], &data); err != nil {
			t.Fatal(err)
		}
		for _, fields := range []map[string]json.RawMessage{env, data} {
			for key, value := range fields {
				field := `"` + key + `":` + string(value)
				for _, next := range []string{field + `,` + field, `"` + strings.ToUpper(key) + `":` + string(value)} {
					reject(t, replace(t, r, field, next))
				}
			}
		}
		reject(t, replace(t, r, `"user_id":`, `"user\u005fid":"`+userID+`","user_id":`))
	}
}

func TestDecodeRejectsInvalidIdentitiesAndPayloadEnums(t *testing.T) {
	for _, token := range []string{"0", "-1", "+1", "01", "1.0", "1e0", `"42"`, "9223372036854775808", "9007199254740993.1", "null"} {
		r := submission("42", "17", "accepted")
		reject(t, replace(t, r, `"problem_id":17`, `"problem_id":`+token))
		reject(t, replace(t, r, `"submission_id":42`, `"submission_id":`+token))
	}
	for _, revision := range []string{"0", "-1", "01", "1.0", "1e0", "9223372036854775808"} {
		reject(t, replace(t, submission("42", "17", "accepted"), `"attempt_revision":"9223372036854775807"`, `"attempt_revision":"`+revision+`"`))
	}
	for _, verdict := range []string{"ACCEPTED", "pending", "running", "cancelled", ""} {
		reject(t, submission("42", "17", verdict))
	}
	for _, correct := range []string{`"true"`, `1`, `null`} {
		reject(t, quiz(correct))
	}
	r := quiz("true")
	reject(t, replace(t, r, `"quiz_attempt_id":"`+attemptID+`"`, `"quiz_attempt_id":"`+eventID+`"`))
	reject(t, replace(t, r, `"quiz_id":"`+quizID+`"`, `"quiz_id":"not-uuid"`))
	r = submission("42", "17", "accepted")
	reject(t, replace(t, r, `"subject":"42"`, `"subject":"042"`))
	for _, extra := range []string{
		`"contest_id":"` + contestID + `"`,
		`"admitted_at":"` + occurred + `"`,
		`"contest_id":null,"admitted_at":"` + occurred + `"`,
		`"contest_id":"wrong","admitted_at":"` + occurred + `"`,
		`"contest_id":"` + contestID + `","admitted_at":"bad"`,
		`"contest_id":"` + contestID + `","admitted_at":"` + occurred + `","track":"beyond-leetcode"`,
	} {
		reject(t, replace(t, r, `"track":"dsa"`, `"track":"dsa",`+extra))
	}
}

func TestDecodeValueByteLimit(t *testing.T) {
	r := quiz("false")
	// Whitespace is part of the actual raw Kafka value, not a reserialized size.
	r.value += strings.Repeat(" ", maxValueBytes-len(r.value))
	if _, err := decode(r); err != nil {
		t.Fatal(err)
	}
	r.value += " "
	reject(t, r)
	r = quiz("true")
	r.value = replace(t, r, `"data":{`, `"optional":"é","data":{`).value
	r.value += strings.Repeat(" ", maxValueBytes-len(r.value))
	if _, err := decode(r); err != nil {
		t.Fatal(err)
	}
	r.value += " "
	reject(t, r)
}

func TestDecodeUnsupportedVersion(t *testing.T) {
	r := replace(t, submission("42", "17", "accepted"), judgedType, "astracode.submission.judged.v2")
	f, err := decode(r)
	if !errors.Is(err, ErrUnsupported) || !reflect.DeepEqual(f, Fact{}) {
		t.Fatalf("unsupported: %+v %v", f, err)
	}
}

func TestDecodeDoesNotRetainInput(t *testing.T) {
	r := submission("42", "17", "accepted")
	key, value := []byte(r.key), []byte(r.value)
	f, err := Decode(r.topic, key, value)
	if err != nil {
		t.Fatal(err)
	}
	before := f
	for i := range key {
		key[i] = 'x'
	}
	for i := range value {
		value[i] = 'x'
	}
	if !reflect.DeepEqual(before, f) || f.EventID != eventID || f.UserID != userID || f.Item.ID != "17" {
		t.Fatal("retained mutable input")
	}
}

func TestDecodeAdditionalDeclaredOptionalValidation(t *testing.T) {
	r := submission("42", "17", "accepted")
	for _, field := range []string{"contest_id", "admitted_at"} {
		value := contestID
		if field == "admitted_at" {
			value = occurred
		}
		withContext := replace(t, r, `"track":"dsa"`, `"track":"dsa","contest_id":"`+contestID+`","admitted_at":"`+occurred+`"`)
		fragment := `"` + field + `":"` + value + `"`
		reject(t, replace(t, withContext, fragment, fragment+`,`+fragment))
		reject(t, replace(t, withContext, fragment, `"`+field+`":null`))
	}
	reject(t, replace(t, r, `"track":"dsa"`, `"track":"beyond-leetcode","contest_id":"`+contestID+`","admitted_at":"`+occurred+`"`))
	for _, field := range []string{"submitted_at", "completed_at"} {
		reject(t, replace(t, r, `"`+field+`":"`+occurred+`"`, `"`+field+`":"2026-12-12T10:30:00+00:00"`))
	}
	for _, field := range []string{"attempt_id", "user_id"} {
		old := attemptID
		if field == "user_id" {
			old = userID
		}
		reject(t, replace(t, r, `"`+field+`":"`+old+`"`, `"`+field+`":"not-uuid"`))
	}
	for _, value := range []string{`null`, `""`, `"bad"`, `42`} {
		reject(t, replace(t, r, `"data":{`, `"correlationid":`+value+`,"data":{`))
	}
	withCorrelation := replace(t, r, `"data":{`, `"correlationid":"`+eventID+`","data":{`)
	reject(t, replace(t, withCorrelation, `"correlationid":`, `"correlationid":"`+eventID+`","correlationid":`))
	for _, r := range []record{r, quiz("true")} {
		reject(t, replace(t, r, `"data":{`, `"optional":"`+string([]byte{0xff})+`","data":{`))
		bad := r
		bad.key = string([]byte{0xff})
		reject(t, bad)
	}
}

func TestDecodeRoutingAndWhitespace(t *testing.T) {
	for _, r := range []record{submission("9007199254740993", "9223372036854775807", "accepted"), quiz("true")} {
		expected, err := decode(r)
		if err != nil {
			t.Fatal(err)
		}
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, []byte(r.value), "", "  "); err != nil {
			t.Fatal(err)
		}
		spaced := r
		spaced.value = " " + pretty.String() + "\n"
		f, err := decode(spaced)
		if err != nil || !reflect.DeepEqual(expected, f) {
			t.Fatalf("whitespace changed fact: %+v %v", f, err)
		}
		cross := r
		if r.topic == "astracode.submission.events" {
			cross.topic = "astracode.problem.events"
		} else {
			cross.topic = "astracode.submission.events"
		}
		reject(t, cross)
	}
	r := submission("42", "17", "accepted")
	bad := replace(t, r, `"subject":"42"`, `"subject":"043"`)
	bad.key = "043"
	reject(t, bad)
	r = replace(t, r, `"time":"`+occurred+`"`, `"time":"2026-12-12T10:30:00.123456789Z"`)
	if f, err := decode(r); err != nil || f.Time.Nanosecond() != 123456789 {
		t.Fatalf("fractional time: %+v %v", f, err)
	}
}

func TestDecodeCanonicalizesUUIDIdentityWithoutChangingSubjectBinding(t *testing.T) {
	for _, original := range []record{quiz("true"), submission("42", "17", "accepted")} {
		lower, err := decode(original)
		if err != nil {
			t.Fatal(err)
		}
		upper := original
		for _, id := range []string{eventID, userID, attemptID, quizID} {
			upper.value = strings.ReplaceAll(upper.value, id, strings.ToUpper(id))
		}
		upper.key = strings.ToUpper(upper.key)
		got, err := decode(upper)
		if err != nil {
			t.Fatal(err)
		}
		if got.Subject != strings.ToUpper(lower.Subject) {
			t.Fatal("transport subject changed")
		}
		got.Subject = lower.Subject
		if !reflect.DeepEqual(got, lower) {
			t.Fatalf("UUID spelling changed identity: %+v != %+v", got, lower)
		}
		if upper.key != original.key {
			upper.key = original.key
			reject(t, upper)
		}
	}
}

// Use the permanent contract examples independently of the local record builders.
// A successful Contest verdict is still identified as Contest by the decoder.
func TestDecodeOwnerContractExamples(t *testing.T) {
	raw, err := os.ReadFile("../../../../../../docs/architecture/contracts/events/examples.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples []struct {
		Name, Topic, Key string
		Event            json.RawMessage
	}
	if err := json.Unmarshal(raw, &examples); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, example := range examples {
		switch example.Name {
		case "quiz-answered", "submission-judged":
		default:
			continue
		}
		seen[example.Name] = true
		t.Run(example.Name, func(t *testing.T) {
			f, err := Decode(example.Topic, []byte(example.Key), example.Event)
			if err != nil {
				t.Fatal(err)
			}
			if !f.Success || f.Subject != example.Key || f.UserID != "fa9b767f-be10-48e4-9640-000000000065" || f.AttemptID != "fa9b767f-be10-48e4-9640-000000000068" {
				t.Fatal("owner identity or outcome changed")
			}
			if example.Name == "quiz-answered" {
				if f.Item != (domain.Item{Kind: domain.Quiz, ID: "fa9b767f-be10-48e4-9640-00000000006a"}) || f.Contest != nil {
					t.Fatal("quiz identity changed")
				}
			} else if f.Item != (domain.Item{Kind: domain.Problem, ID: "17"}) || f.SubmissionID != 81 || f.AttemptRevision != 1 || f.Contest == nil || f.Contest.ID != "fa9b767f-be10-48e4-9640-000000000066" {
				t.Fatal("submission identity or contest context changed")
			}
		})
	}
	if len(seen) != 2 {
		t.Fatal("missing owner examples")
	}
}
