// Package environment reads a configuration struct from the variables a lookup returns, by the env tags of
// github.com/caarlos0/env. A program gives it its environment as a value, so a test gives it its own.
package environment

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"

	"github.com/caarlos0/env/v11"
)

// Parse reads the variables of cfg, a pointer to a configuration struct, from the environment lookup returns. An
// error names the variable.
func Parse[T any](lookup func(string) (string, bool), cfg *T) error {
	err := env.ParseWithOptions(cfg, env.Options{Environment: variables(reflect.TypeFor[T](), lookup)})
	var parseErr env.ParseError
	if !errors.As(err, &parseErr) {
		return err
	}
	field, ok := reflect.TypeFor[T]().FieldByName(parseErr.Name)
	if !ok {
		return err
	}
	name, _, _ := strings.Cut(field.Tag.Get("env"), ",")
	return fmt.Errorf("%s: %w", name, parseErr.Err)
}

// variables returns the variables of the struct t and of the structs it embeds that lookup holds, by the names of
// their env tags.
func variables(t reflect.Type, lookup func(string) (string, bool)) map[string]string {
	out := map[string]string{}
	for field := range t.Fields() {
		if field.Anonymous {
			maps.Copy(out, variables(field.Type, lookup))
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("env"), ",")
		if value, ok := lookup(name); ok {
			out[name] = value
		}
	}
	return out
}
