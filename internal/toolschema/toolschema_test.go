package toolschema

import (
	"encoding/json"
	"slices"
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
