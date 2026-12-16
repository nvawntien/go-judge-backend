// Package base validates the accepted M1-06 artifacts by injection, without copying their schemas.
package base

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	js "github.com/santhosh-tekuri/jsonschema/v6"
	"go-judge-system/services/notification/internal/domain/entity"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Record struct {
	entity.Position
	Key   string
	Value []byte
}
type Result struct {
	Category string
	Fact     *entity.Fact
	Data     map[string]any
	Digest   [32]byte
}
type route struct{ Schema, Producer, SubjectField, OrderingCohort string }
type producer struct{ Source, Topic string }
type registry struct {
	MaxValueBytes int
	Producers     map[string]producer
	Events        map[string]route
}
type Decoder struct {
	registry   registry
	envelope   *js.Schema
	schemas    map[string]*js.Schema
	properties map[string]map[string]any
}
type denyLoader struct{}

func (denyLoader) Load(string) (any, error) {
	return nil, errors.New("external event schema loading prohibited")
}
func NewDecoder(assets fs.FS) (*Decoder, error) {
	return newDecoder(assets, false, false)
}

// NewCommunityDecoder selects the Discussion extension only on a configured consumer.
func NewCommunityDecoder(assets fs.FS) (*Decoder, error) { return newDecoder(assets, true, false) }

func NewDesignDecoder(assets fs.FS) (*Decoder, error) { return newDecoder(assets, true, true) }
func newDecoder(assets fs.FS, discussion, design bool) (*Decoder, error) {
	raw, err := fs.ReadFile(assets, "registry.json")
	if err != nil {
		return nil, err
	}
	d := &Decoder{schemas: map[string]*js.Schema{}, properties: map[string]map[string]any{}}
	if err = json.Unmarshal(raw, &d.registry); err != nil {
		return nil, err
	}
	if d.registry.MaxValueBytes != 65536 || len(d.registry.Events) != 16 || d.registry.Events["astracode.auth.premium-notice.v1"].OrderingCohort != "account-lifecycle" {
		return nil, errors.New("unexpected accepted event inventory")
	}
	c := js.NewCompiler()
	c.AssertFormat()
	c.UseLoader(denyLoader{})
	compile := func(path string) (*js.Schema, map[string]any, error) {
		raw, e := fs.ReadFile(assets, path)
		if e != nil {
			return nil, nil, e
		}
		v, e := js.UnmarshalJSON(bytes.NewReader(raw))
		if e != nil {
			return nil, nil, e
		}
		resource := "https://notification.invalid/" + path
		if e = c.AddResource(resource, v); e != nil {
			return nil, nil, e
		}
		s, e := c.Compile(resource)
		return s, v.(map[string]any)["properties"].(map[string]any), e
	}
	d.envelope, _, err = compile("envelope.schema.json")
	if err != nil {
		return nil, err
	}
	cohorts := map[string]bool{}
	for typ, r := range d.registry.Events {
		s, p, e := compile(r.Schema)
		if e != nil {
			return nil, fmt.Errorf("compile accepted schema %s: %w", typ, e)
		}
		d.schemas[typ] = s
		d.properties[typ] = p
		cohorts[r.OrderingCohort] = true
	}
	if len(cohorts) != 7 || !cohorts["user-follow"] || d.registry.Events["astracode.auth.user-followed.v1"].OrderingCohort != "user-follow" {
		return nil, errors.New("unexpected semantic cohorts")
	}
	if discussion {
		if d.registry.Producers == nil {
			return nil, errors.New("missing producers")
		}
		d.registry.Producers["discussion"] = producer{Source: "astracode/discussion-service", Topic: "astracode.discussion.events"}
		for _, shape := range []string{"post", "comment"} {
			path := "discussion/" + shape + ".schema.json"
			schema, fields, e := compile(path)
			if e != nil {
				return nil, fmt.Errorf("compile %s: %w", path, e)
			}
			kinds := []string{"approved", "changes-requested", "rejected", "published", "liked"}
			if shape == "comment" {
				kinds = []string{"commented", "replied"}
			}
			for _, kind := range kinds {
				typ := "astracode.discussion." + kind + ".v1"
				if _, ok := d.registry.Events[typ]; ok {
					return nil, errors.New("duplicate discussion event")
				}
				d.registry.Events[typ] = route{Schema: path, Producer: "discussion", SubjectField: "post_id", OrderingCohort: "discussion"}
				d.schemas[typ] = schema
				d.properties[typ] = fields
			}
		}
	}
	if design {
		const typ = "astracode.learning.design-graded.v1"
		const path = "design/graded.schema.json"
		schema, fields, e := compile(path)
		if e != nil {
			return nil, e
		}
		d.registry.Events[typ] = route{Schema: path, Producer: "learning", SubjectField: "user_id", OrderingCohort: "design-grade"}
		d.schemas[typ] = schema
		d.properties[typ] = fields
	}
	return d, nil
}

var decimal = regexp.MustCompile(`^[1-9][0-9]*$`)

func identity(v any) bool {
	n, ok := v.(json.Number)
	if !ok {
		return true
	}
	s := n.String()
	if !decimal.MatchString(s) {
		return false
	}
	_, err := strconv.ParseInt(s, 10, 64)
	return err == nil
}
func numericProperty(v any) bool {
	p := v.(map[string]any)
	if p["type"] == "integer" {
		return true
	}
	if choices, ok := p["oneOf"].([]any); ok {
		for _, choice := range choices {
			if numericProperty(choice) {
				return true
			}
		}
	}
	return false
}
func subject(v any) string {
	if n, ok := v.(json.Number); ok {
		return n.String()
	}
	s, _ := v.(string)
	return s
}
func (d *Decoder) Decode(r Record) Result {
	out := Result{Category: "malformed", Digest: sha256.Sum256(r.Value)}
	if len(r.Value) > d.registry.MaxValueBytes || !utf8.Valid(r.Value) {
		return out
	}
	value, err := js.UnmarshalJSON(bytes.NewReader(r.Value))
	if err != nil {
		return out
	}
	if d.envelope.Validate(value) != nil {
		return out
	}
	event := value.(map[string]any)
	typ := event["type"].(string)
	schema, ok := d.schemas[typ]
	if !ok {
		out.Category = "unsupported"
		return out
	}
	data := event["data"].(map[string]any)
	for name, p := range d.properties[typ] {
		if numericProperty(p) && !identity(data[name]) {
			return out
		}
		if strings.HasSuffix(name, "_revision") {
			if s, ok := data[name].(string); ok {
				if !decimal.MatchString(s) {
					return out
				}
				if _, err := strconv.ParseInt(s, 10, 64); err != nil {
					return out
				}
			}
		}
	}
	if schema.Validate(data) != nil {
		return out
	}
	route := d.registry.Events[typ]
	p := d.registry.Producers[route.Producer]
	if event["source"] != p.Source || r.Topic != p.Topic || event["subject"] != subject(data[route.SubjectField]) || r.Key != event["subject"] {
		out.Category = "routing_mismatch"
		return out
	}
	occurred, _ := time.Parse(time.RFC3339Nano, event["time"].(string))
	if typ == "astracode.contest.starting-soon.v1" {
		start, _ := time.Parse(time.RFC3339Nano, data["starts_at"].(string))
		remind, _ := time.Parse(time.RFC3339Nano, data["remind_at"].(string))
		if start.Sub(remind) != 30*time.Minute || data["expires_at"] != data["starts_at"] || occurred.Before(remind) || !occurred.Before(start) {
			return out
		}
	}
	out.Category = "unselected"
	if typ != "astracode.learning.design-graded.v1" && route.Producer != "discussion" && typ != "astracode.auth.entitlement-changed.v1" && typ != "astracode.auth.premium-notice.v1" && typ != "astracode.auth.user-followed.v1" && typ != "astracode.problem.pre-check-completed.v1" && typ != "astracode.problem.moderation-decided.v1" && typ != "astracode.contest.starting-soon.v1" {
		return out
	}
	known := map[string]any{}
	for name := range d.properties[typ] {
		if v, ok := data[name]; ok {
			known[name] = v
		}
	}
	canonical, _ := json.Marshal(struct {
		Source, ID, Type, Subject, Time string
		Data                            map[string]any
	}{p.Source, event["id"].(string), typ, r.Key, event["time"].(string), known})
	id, _ := uuid.Parse(event["id"].(string))
	out.Fact = &entity.Fact{Source: p.Source, ID: id, Type: typ, Subject: r.Key, Digest: sha256.Sum256(canonical), OccurredAt: occurred}
	if raw, ok := event["correlationid"].(string); ok {
		id, _ := uuid.Parse(raw)
		out.Fact.CorrelationID = &id
	}
	out.Data = known
	out.Category = "accepted"
	return out
}
