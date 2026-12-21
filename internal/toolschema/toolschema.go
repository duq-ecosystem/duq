// Package toolschema checks the arguments of a tool call against the tool's input schema.
package toolschema

import (
	"encoding/json"

	"github.com/google/jsonschema-go/jsonschema"
)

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
