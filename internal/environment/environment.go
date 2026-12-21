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

// Parse reads the variables of cfg, a pointer to a configuration struct, from the environment lookup returns. The
// error holds every failure of the variables, each naming its variable. Once they are read, the first integer field
// tagged positive:"true" that is not above zero is refused.
func Parse[T any](lookup func(string) (string, bool), cfg *T) error {
	err := env.ParseWithOptions(cfg, env.Options{Environment: variables(reflect.TypeFor[T](), lookup)})
	if err == nil {
		return notPositive(reflect.ValueOf(cfg).Elem())
	}
	var aggregate env.AggregateError
	if !errors.As(err, &aggregate) {
		return err
	}
	errs := make([]error, 0, len(aggregate.Errors))
	for _, e := range aggregate.Errors {
		var parseErr env.ParseError
		if errors.As(e, &parseErr) {
			field, _ := reflect.TypeFor[T]().FieldByName(parseErr.Name)
			name, _, _ := strings.Cut(field.Tag.Get("env"), ",")
			e = fmt.Errorf("%s: %w", name, parseErr.Err)
		}
		errs = append(errs, e)
	}
	return errors.Join(errs...)
}

// notPositive returns the error of the first field of the struct v, or of a struct it embeds, tagged positive:"true"
// whose value is not above zero, or nil.
func notPositive(v reflect.Value) error {
	for field := range v.Type().Fields() {
		value := v.FieldByIndex(field.Index)
		if field.Anonymous {
			if err := notPositive(value); err != nil {
				return err
			}
			continue
		}
		if field.Tag.Get("positive") == "true" && value.Int() <= 0 {
			name, _, _ := strings.Cut(field.Tag.Get("env"), ",")
			return fmt.Errorf("%s: not above zero: %d", name, value.Int())
		}
	}
	return nil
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
