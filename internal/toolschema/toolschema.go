// Package toolschema builds the input schema of a tool from the struct of its arguments and checks the arguments of
// a tool call against the tool's input schema.
package toolschema

import (
	"encoding/json"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
)

// For returns the input schema of a tool whose arguments are read into a T, as jsonschema.For builds it with a
// []string an array of strings and a json.RawMessage an object, changed by each edit.
func For[T any](edits ...func(*jsonschema.Schema)) json.RawMessage {
	// For fails only for a type JSON Schema has no type for, or a cycle, and Marshal only for a schema's Extra: the
	// arguments of Duq's tools are fixed structs of strings, and the tests of their listed schemas show each one.
	s, _ := jsonschema.For[T](&jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{ //nolint:errcheck // see above.
		reflect.TypeFor[[]string]():        {Type: "array", Items: &jsonschema.Schema{Type: "string"}},
		reflect.TypeFor[json.RawMessage](): {Type: "object"},
	}})
	for _, edit := range edits {
		edit(s)
	}
	raw, _ := json.Marshal(s) //nolint:errcheck,errchkjson // see above.
	return raw
}

// Check returns why the arguments, which are JSON, do not fit the schema, or "", and err when the schema does not
// unmarshal or resolve.
func Check(schema, arguments json.RawMessage) (reason string, err error) {
	var s jsonschema.Schema
	if err := json.Unmarshal(schema, &s); err != nil {
		return "", err
	}
	resolved, err := s.Resolve(nil)
	if err != nil {
		return "", err
	}
	var instance any
	json.Unmarshal(arguments, &instance) //nolint:errcheck,gosec // the arguments are a JSON value of the call's own arguments.
	if err := resolved.Validate(instance); err != nil {
		return err.Error(), nil //nolint:nilerr // arguments that do not fit are the reason, not a failure of the schema.
	}
	return "", nil
}
