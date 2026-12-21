// Package environment reads a configuration struct from the variables a lookup returns, by the env tags of
// github.com/caarlos0/env. A program gives it its environment as a value, so a test gives it its own.
package environment

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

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

// Seconds is a number of seconds above zero.
type Seconds struct{ Positive }

// Duration returns the seconds as a duration.
func (s Seconds) Duration() time.Duration { return time.Duration(s.Positive) * time.Second }

// NonNegative is an integer variable that must not be below zero.
type NonNegative int

// UnmarshalText reads the value of the variable, and refuses a value below zero.
func (n *NonNegative) UnmarshalText(text []byte) error {
	v, err := strconv.Atoi(string(text))
	if err != nil {
		return err
	}
	if v < 0 {
		return fmt.Errorf("below zero: %d", v)
	}
	*n = NonNegative(v)
	return nil
}

// AbsolutePath is a variable that must be an absolute path.
type AbsolutePath string

// UnmarshalText reads the value of the variable, and refuses a path that is not absolute.
func (p *AbsolutePath) UnmarshalText(text []byte) error {
	if !filepath.IsAbs(string(text)) {
		return fmt.Errorf("not an absolute path: %s", text)
	}
	*p = AbsolutePath(text)
	return nil
}

// WebAddress is a variable that must be an absolute http or https address.
type WebAddress string

// UnmarshalText reads the value of the variable, and refuses one that is not an absolute http or https address.
func (a *WebAddress) UnmarshalText(text []byte) error {
	u, err := url.Parse(string(text))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("not an absolute http or https address: %q", text)
	}
	*a = WebAddress(text)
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
