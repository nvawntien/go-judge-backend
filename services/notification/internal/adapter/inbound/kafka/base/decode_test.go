package base_test

import (
	"bytes"
	"encoding/json"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func decoder(t *testing.T) *base.Decoder {
	t.Helper()
	d, e := base.NewDecoder(os.DirFS(testkit.EventAssets()))
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func TestAcceptedInventory(t *testing.T) {
	d := decoder(t)
	raw, e := os.ReadFile(filepath.Join(testkit.EventAssets(), "examples.json"))
	if e != nil {
		t.Fatal(e)
	}
	var rows []struct {
		Topic, Key string
		Event      json.RawMessage
	}
	if e = json.Unmarshal(raw, &rows); e != nil {
		t.Fatal(e)
	}
	types := map[string]bool{}
	for _, row := range rows {
		v := d.Decode(base.Record{Position: entity.Position{Topic: row.Topic}, Key: row.Key, Value: row.Event})
		if v.Category != "accepted" && v.Category != "unselected" {
			t.Fatalf("accepted example rejected: %s %s", v.Category, row.Event)
		}
		var event struct{ Type string }
		_ = json.Unmarshal(row.Event, &event)
		types[event.Type] = true
	}
	if len(types) != 15 || !types["astracode.auth.user-followed.v1"] {
		t.Fatal("inventory drift")
	}
}
func TestExactIdentitiesAndOptionalCompatibility(t *testing.T) {
	d := decoder(t)
	original := testkit.EventRecord(t, "pre-check-completed")
	for _, value := range []string{"1.00000000000000001", "1.0", "1e0", "9223372036854775808", "-1", "0", "01"} {
		r := original
		r.Value = bytes.Replace(r.Value, []byte(`"content_id": 17`), []byte(`"content_id": `+value), 1)
		if d.Decode(r).Category == "accepted" {
			t.Fatalf("accepted numeric token %s", value)
		}
	}
	r := original
	r.Key = "9223372036854775807"
	r.Value = bytes.Replace(r.Value, []byte(`"subject": "17"`), []byte(`"subject": "9223372036854775807"`), 1)
	r.Value = bytes.Replace(r.Value, []byte(`"content_id": 17`), []byte(`"content_id": 9223372036854775807`), 1)
	if d.Decode(r).Category != "accepted" {
		t.Fatal("lossless int64 boundary")
	}
	for _, value := range []string{`"future"`, `{"x":1}`, `9007199254740993123456789`} {
		r = original
		r.Value = bytes.Replace(r.Value, []byte(`"content_id": 17`), []byte(`"content_id":17,"unknown_revision":`+value), 1)
		v := d.Decode(r)
		if v.Category != "accepted" {
			t.Fatal("unknown optional rejected", value)
		}
		if v.Fact.Digest != d.Decode(original).Fact.Digest {
			t.Fatal("unknown field poisons logical digest")
		}
	}
	r = original
	r.Value = bytes.Replace(r.Value, []byte(`pre-check-completed.v1`), []byte(`pre-check-completed.v99`), 1)
	r.Value = bytes.Replace(r.Value, []byte(`"content_id": 17`), []byte(`"content_id":1e0`), 1)
	if d.Decode(r).Category != "unsupported" {
		t.Fatal("unsupported payload validated")
	}
}
func TestRoutingAndRawBytes(t *testing.T) {
	d := decoder(t)
	original := testkit.EventRecord(t, "pre-check-completed")
	for _, change := range []func(*base.Record){func(r *base.Record) { r.Topic = "wrong" }, func(r *base.Record) { r.Key = "wrong" }, func(r *base.Record) {
		r.Value = bytes.Replace(r.Value, []byte("astracode/problem-service"), []byte("astracode/auth-service"), 1)
	}} {
		r := original
		change(&r)
		if d.Decode(r).Category != "routing_mismatch" {
			t.Fatal("routing accepted")
		}
	}
	r := original
	r.Value = append(append([]byte(nil), r.Value...), bytes.Repeat([]byte(" "), 65536-len(r.Value))...)
	if len(r.Value) != 65536 || d.Decode(r).Category != "accepted" {
		t.Fatal("raw boundary")
	}
	r.Value = append(r.Value, ' ')
	if d.Decode(r).Category != "malformed" {
		t.Fatal("oversized raw accepted")
	}
	r = original
	r.Value = bytes.Replace(r.Value, []byte(`"content_id": 17`), []byte(`"content_id":17,"unknown":"漢é\u0061"`), 1)
	r.Value = append(r.Value, bytes.Repeat([]byte(" "), 65536-len(r.Value))...)
	if d.Decode(r).Category != "accepted" {
		t.Fatal("multibyte/escape raw boundary")
	}
	for _, raw := range [][]byte{{0xff}, []byte(`{} {}`), []byte(`{`), []byte(`null`)} {
		r = original
		r.Value = raw
		if d.Decode(r).Category != "malformed" {
			t.Fatal("malformed accepted")
		}
	}
	r = original
	r.Value = []byte(strings.Replace(string(r.Value), `"correlationid": "fa9b767f-be10-48e4-9640-0000000000c9"`, `"correlationid":"FA9B767F-BE10-48E4-9640-0000000000C9"`, 1))
	if d.Decode(r).Category != "malformed" {
		t.Fatal("correlation provenance lexical")
	}
}
