// Package toolschema builds the input schema of a tool from the struct of its arguments and checks the arguments of
// a tool call against the tool's input schema.
package toolschema

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
)

// For returns the input schema of a tool whose arguments are read into a T, as jsonschema.For builds it with a
// []string an array of strings and a json.RawMessage an object, changed by each edit, or why it cannot be built.
func For[T any](edits ...func(*jsonschema.Schema)) (json.RawMessage, error) {
	s, err := jsonschema.For[T](&jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[[]string]():        {Type: "array", Items: &jsonschema.Schema{Type: "string"}},
		reflect.TypeFor[json.RawMessage](): {Type: "object"},
	}})
	if err != nil {
		return nil, err
	}
	for _, edit := range edits {
		edit(s)
	}
	return json.Marshal(s)
}

// Check returns why the arguments are not JSON or do not fit the schema, or "", and err when the schema does not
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
	wrong := json.Unmarshal(arguments, &instance)
	if wrong != nil {
		wrong = fmt.Errorf("the arguments are not JSON: %w", wrong)
	} else {
		wrong = resolved.Validate(instance)
	}
	if wrong != nil {
		return wrong.Error(), nil //nolint:nilerr // arguments that are wrong are the reason, not a failure of the schema.
	}
	return "", nil
}
