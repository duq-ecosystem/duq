// Package environment reads a configuration struct from the variables a lookup returns, by the env tags of
// github.com/caarlos0/env. A program gives it its environment as a value, so a test gives it its own.
package environment

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strconv"
	"strings"

	"github.com/caarlos0/env/v11"
)

// Parse reads the variables of cfg, a pointer to a configuration struct, from the environment lookup returns. The
// error holds every failure of the variables, each naming its variable.
func Parse[T any](lookup func(string) (string, bool), cfg *T) error {
	err := env.ParseWithOptions(cfg, env.Options{Environment: variables(reflect.TypeFor[T](), lookup)})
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

// Positive is an integer variable that must be above zero: a value that is not is refused when it is read.
type Positive int

// UnmarshalText reads the value of the variable, and refuses a value that is not above zero.
func (p *Positive) UnmarshalText(text []byte) error {
	n, err := strconv.Atoi(string(text))
	if err != nil {
		return err
	}
	if n <= 0 {
		return fmt.Errorf("not above zero: %d", n)
	}
	*p = Positive(n)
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
