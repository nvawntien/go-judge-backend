// Package outbox provides isolated, owning-service publication primitives.
// It imports no service internals and defines no business event inventory.
package outbox

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

var (
	ErrInvalid   = errors.New("outbox: invalid publication")
	ErrMapping   = errors.New("outbox: mapping conflict")
	ErrOwnership = errors.New("outbox: ownership expired or changed")
	ErrStorage   = errors.New("outbox: storage unavailable")
	ErrCapacity  = errors.New("outbox: execution capacity exhausted")
	ErrUncertain = errors.New("outbox: delivery uncertain")
	ErrUnhealthy = errors.New("outbox: sender cleanup incomplete")
)

type KeyFormat string

const (
	OpaqueKey  KeyFormat = "opaque"
	DecimalKey KeyFormat = "positive_decimal"
	UUIDKey    KeyFormat = "uuid"
)

type Mapping struct {
	KeyFormat                                               KeyFormat
	Producer, Kind, Type, Source, Destination, Lane, Cohort string
	Legacy                                                  bool
	// ValidateData is producer-owned. The shared library does not own payload schemas.
	ValidateData func(json.RawMessage) error
}
type Registry struct {
	version     string
	fingerprint string
	mappings    map[string]Mapping
}

func mappingKey(producer, kind, typ string) string { return producer + "\x00" + kind + "\x00" + typ }
func text(s string) bool {
	return s != "" && len(s) <= 255 && utf8.ValidString(s) && strings.TrimSpace(s) == s && strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 127 }) < 0
}
func canonicalID(s string) bool {
	u, e := uuid.Parse(s)
	return e == nil && u.String() == s && u != uuid.Nil
}
func NewRegistry(version string, mappings []Mapping) (*Registry, error) {
	if !text(version) || len(mappings) == 0 {
		return nil, ErrInvalid
	}
	r := &Registry{version: version, mappings: make(map[string]Mapping)}
	cohorts := map[string]string{}
	keys := map[string]KeyFormat{}
	for _, m := range mappings {
		for _, s := range []string{m.Producer, m.Kind, m.Type, m.Destination, m.Lane, m.Cohort} {
			if !text(s) {
				return nil, ErrMapping
			}
		}
		if m.ValidateData == nil {
			return nil, ErrMapping
		}
		if m.KeyFormat != OpaqueKey && m.KeyFormat != DecimalKey && m.KeyFormat != UUIDKey {
			return nil, ErrMapping
		}
		ak := mappingKey(m.Producer, m.Kind, "")
		if f, ok := keys[ak]; ok && f != m.KeyFormat {
			return nil, ErrMapping
		}
		keys[ak] = m.KeyFormat
		if !m.Legacy && (m.Source != "astracode/"+m.Producer+"-service" || m.ValidateData == nil) {
			return nil, ErrMapping
		}
		k := mappingKey(m.Producer, m.Kind, m.Type)
		if _, ok := r.mappings[k]; ok {
			return nil, ErrMapping
		}
		c := mappingKey(m.Producer, m.Kind, m.Destination) + "\x00" + m.Cohort
		if lane, ok := cohorts[c]; ok && lane != m.Lane {
			return nil, ErrMapping
		}
		cohorts[c] = m.Lane
		r.mappings[k] = m
	}
	keysSorted := make([]string, 0, len(r.mappings))
	for k := range r.mappings {
		keysSorted = append(keysSorted, k)
	}
	sort.Strings(keysSorted)
	var metadata [][]string
	for _, k := range keysSorted {
		m := r.mappings[k]
		metadata = append(metadata, []string{m.Producer, m.Kind, m.Type, m.Source, m.Destination, m.Lane, m.Cohort, string(m.KeyFormat), strconv.FormatBool(m.Legacy)})
	}
	raw, _ := json.Marshal(struct {
		Version string
		Rules   [][]string
	}{version, metadata})
	sum := sha256.Sum256(raw)
	r.fingerprint = hex.EncodeToString(sum[:])
	return r, nil
}
func (r *Registry) Fingerprint() string { return r.fingerprint }
func (r *Registry) Version() string     { return r.version }

type Fact struct {
	ID, EventID, Producer, Kind, AggregateKey, Source string
	Time                                              time.Time
}
type Input struct {
	ID, Type, Destination, Key, Lane string
	Payload                          []byte
}
type Record struct {
	Fact               Fact
	Input              Input
	MappingVersion     string
	MappingFingerprint string
	Sequence           int64
}
type Prepared struct{ records []Record }
type Publication struct{ record Record }

func clone(r Record) Record          { r.Input.Payload = bytes.Clone(r.Input.Payload); return r }
func (p Publication) Record() Record { return clone(p.record) }
func (p Prepared) Records() []Record {
	v := make([]Record, len(p.records))
	for i, r := range p.records {
		v[i] = clone(r)
	}
	return v
}

// envelope rejects ambiguous duplicate attributes; payload schema validation stays with the producer.
func envelope(raw []byte) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return nil, ErrInvalid
	}
	fields := map[string]json.RawMessage{}
	for d.More() {
		t, e = d.Token()
		if e != nil {
			return nil, ErrInvalid
		}
		k, ok := t.(string)
		if !ok {
			return nil, ErrInvalid
		}
		if _, ok = fields[k]; ok {
			return nil, ErrInvalid
		}
		var v json.RawMessage
		if d.Decode(&v) != nil {
			return nil, ErrInvalid
		}
		fields[k] = v
	}
	if _, e = d.Token(); e != nil {
		return nil, ErrInvalid
	}
	if _, e = d.Token(); e != io.EOF {
		return nil, ErrInvalid
	}
	return fields, nil
}
func (r *Registry) Prepare(f Fact, in []Input) (Prepared, error) {
	if r == nil || !text(f.ID) || !text(f.Producer) || !text(f.Kind) || !text(f.AggregateKey) || f.Time.IsZero() || len(in) == 0 {
		return Prepared{}, ErrInvalid
	}
	out := Prepared{}
	ids, lanes := map[string]bool{}, map[string]bool{}
	for _, v := range in {
		m, ok := r.mappings[mappingKey(f.Producer, f.Kind, v.Type)]
		if !ok {
			return Prepared{}, ErrMapping
		}
		if !text(v.ID) || ids[v.ID] || v.Destination != m.Destination || v.Lane != m.Lane || v.Key != f.AggregateKey || len(v.Payload) == 0 {
			return Prepared{}, ErrMapping
		}
		ids[v.ID] = true
		lane := v.Destination + "\x00" + v.Lane
		if lanes[lane] {
			return Prepared{}, ErrMapping
		}
		lanes[lane] = true
		switch m.KeyFormat {
		case DecimalKey:
			n, e := strconv.ParseInt(f.AggregateKey, 10, 64)
			if e != nil || n <= 0 || strconv.FormatInt(n, 10) != f.AggregateKey {
				return Prepared{}, ErrMapping
			}
		case UUIDKey:
			if !canonicalID(f.AggregateKey) {
				return Prepared{}, ErrMapping
			}
		}
		if !m.Legacy {
			if !canonicalID(v.ID) || !canonicalID(f.EventID) || f.Source != m.Source || len(v.Payload) > 65536 {
				return Prepared{}, ErrInvalid
			}
			fields, e := envelope(v.Payload)
			if e != nil {
				return Prepared{}, e
			}
			expect := map[string]string{"specversion": "1.0", "id": f.EventID, "source": f.Source, "subject": f.AggregateKey, "type": v.Type, "datacontenttype": "application/json"}
			for k, w := range expect {
				var got string
				if json.Unmarshal(fields[k], &got) != nil || got != w {
					return Prepared{}, ErrInvalid
				}
			}
			var ts string
			if json.Unmarshal(fields["time"], &ts) != nil || !strings.HasSuffix(ts, "Z") {
				return Prepared{}, ErrInvalid
			}
			tm, e := time.Parse(time.RFC3339Nano, ts)
			if e != nil || !tm.Equal(f.Time) {
				return Prepared{}, ErrInvalid
			}
			if c, ok := fields["correlationid"]; ok {
				var id string
				if json.Unmarshal(c, &id) != nil || !canonicalID(id) {
					return Prepared{}, ErrInvalid
				}
			}
			if _, ok := fields["data_base64"]; ok {
				return Prepared{}, ErrInvalid
			}
			if len(fields["data"]) == 0 || fields["data"][0] != '{' || m.ValidateData(fields["data"]) != nil {
				return Prepared{}, ErrInvalid
			}
		} else {
			if f.EventID != "" || m.ValidateData(v.Payload) != nil {
				return Prepared{}, ErrInvalid
			}
		}
		out.records = append(out.records, Record{Fact: f, Input: Input{ID: v.ID, Type: v.Type, Destination: v.Destination, Key: v.Key, Lane: v.Lane, Payload: bytes.Clone(v.Payload)}, MappingVersion: r.version, MappingFingerprint: r.fingerprint})
	}
	return out, nil
}

// FromRecord validates stored immutable metadata before exposing a copy to a sender.
func (r *Registry) FromRecord(v Record) (Publication, error) {
	if r == nil || v.MappingVersion != r.Version() || v.MappingFingerprint != r.Fingerprint() || v.Sequence <= 0 {
		return Publication{}, ErrMapping
	}
	p, e := r.Prepare(v.Fact, []Input{v.Input})
	if e != nil {
		return Publication{}, e
	}
	p.records[0].Sequence = v.Sequence
	return Publication{record: p.records[0]}, nil
}
