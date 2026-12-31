package toolschema

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestReadAcceptsResolvingObjectAndRejectsEverythingElse(t *testing.T) {
	t.Parallel()
	props, req, err := Read(json.RawMessage(`{"type":"object","properties":{"title":{"type":"string"},"count":{"type":"integer"}},"required":["title"]}`))
	if err != nil {
		t.Fatalf("Read(valid) = %v; want nil", err)
	}
	slices.Sort(props)
	if !slices.Equal(props, []string{"count", "title"}) || !slices.Equal(req, []string{"title"}) {
		t.Errorf("Read(valid) = %v, %v; want [count title], [title]", props, req)
	}

	props, req, err = Read(json.RawMessage(`{}`))
	if err != nil || len(props) != 0 || len(req) != 0 {
		t.Errorf("Read({}) = %v, %v, %v; want empty, empty, nil", props, req, err)
	}

	for _, bad := range []string{
		`true`,
		`false`,
		`[]`,
		`null`,
		`"object"`,
		`123`,
		`{`,
		`{"type":"object","properties":[]}`,
		`{"$ref":"#/missing"}`,
	} {
		if _, _, err := Read(json.RawMessage(bad)); err == nil {
			t.Errorf("Read(%s) = nil; want error", bad)
		}
	}
}

func TestDecodeNormalizesEmptyChecksSchemaAndUnmarshals(t *testing.T) {
	t.Parallel()
	type sample struct {
		Name  string `json:"name,omitempty"`
		Small int8   `json:"small,omitempty"`
	}
	schema := json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"},"small":{"type":"integer"}}}`)

	for _, empty := range []json.RawMessage{nil, json.RawMessage("  \t\n ")} {
		var dst sample
		if wrong, err := Decode("demo", schema, empty, &dst); err != nil || wrong != "" || dst != (sample{}) {
			t.Errorf("Decode(%q) = (%q, %v, %+v); want empty, nil, zero", empty, wrong, err, dst)
		}
	}

	var dst sample
	if wrong, err := Decode("demo", schema, json.RawMessage(`{"name":"ok","small":7}`), &dst); err != nil || wrong != "" || dst.Name != "ok" || dst.Small != 7 {
		t.Errorf("Decode(valid) = (%q, %v, %+v); want ok/7", wrong, err, dst)
	}

	if wrong, err := Decode("demo", json.RawMessage(`{`), json.RawMessage(`{}`), &dst); err == nil || wrong != "" {
		t.Errorf("Decode(bad schema) = (%q, %v); want empty wrong and error", wrong, err)
	}

	for _, badRaw := range []string{`{`, `{"small":"nope"}`, `{"small":999}`} {
		if wrong, err := Decode("demo", schema, json.RawMessage(badRaw), &dst); err != nil || !strings.HasPrefix(wrong, "demo: ") {
			t.Errorf("Decode(%s) = (%q, %v); want 'demo: ...' and nil err", badRaw, wrong, err)
		}
	}
}
