// Package environment reads a configuration struct from the variables a lookup returns, by the env tags of
// github.com/caarlos0/env. A program gives it its environment as a value, so a test gives it its own. The reader
// takes a lookup, not the KEY=value lines, because the channel port and the installer's check of a credential hand
// their adapters the variables by a lookup.
package environment

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// Lookup returns the lookup of the variables of environ, KEY=value lines.
func Lookup(environ []string) func(key string) (string, bool) {
	variables := env.ToMap(environ)
	return func(key string) (string, bool) {
		value, ok := variables[key]
		return value, ok
	}
}

// Parse reads the variables of cfg, a pointer to a configuration struct, from the environment lookup returns. The
// error holds every failure of the variables, each naming its variable. A struct that holds a variable in a field that
// is not exported is refused before anything is read, with an error that names the field.
func Parse[T any](lookup func(string) (string, bool), cfg *T) error {
	if field, ok := unexported(reflect.TypeFor[T]()); ok {
		return fmt.Errorf("%s: not exported, so its variables are not read", field)
	}
	fields, err := env.GetFieldParams(cfg)
	if err != nil {
		return err
	}
	variables := make(map[string]string, len(fields))
	for _, field := range fields {
		if value, ok := lookup(field.Key); ok {
			variables[field.Key] = value
		}
	}
	err = env.ParseWithOptions(cfg, env.Options{Environment: variables})
	var aggregate env.AggregateError
	if !errors.As(err, &aggregate) {
		return err
	}
	errs := make([]error, 0, len(aggregate.Errors))
	for _, e := range aggregate.Errors {
		var parseErr env.ParseError
		if errors.As(e, &parseErr) {
			e = fmt.Errorf("%s: %w", variable(fieldOf(reflect.TypeFor[T](), parseErr.Name, parseErr.Type)), parseErr.Err)
		}
		errs = append(errs, e)
	}
	return errors.Join(errs...)
}

// fieldOf returns the first field, in the order of the fields, of the struct t or of a struct field of it at any
// depth, embedded or named, whose name and type are name and typ: the field a parse error of the reader names.
func fieldOf(t reflect.Type, name string, typ reflect.Type) reflect.StructField {
	for i := range t.NumField() {
		field := t.Field(i)
		if field.Name == name && field.Type == typ {
			return field
		}
		if field.Type.Kind() == reflect.Struct {
			if found := fieldOf(field.Type, name, typ); found.Name != "" {
				return found
			}
		}
	}
	return reflect.StructField{}
}

// unexported returns the path of the first field of the struct t, its field names joined by dots, that is not exported
// and holds a variable: a field tagged env, or a struct with one at any depth.
func unexported(t reflect.Type) (string, bool) {
	for i := range t.NumField() {
		field := t.Field(i)
		if !field.IsExported() && holdsVariable(field) {
			return field.Name, true
		}
		if field.Type.Kind() == reflect.Struct {
			if path, ok := unexported(field.Type); ok {
				return field.Name + "." + path, true
			}
		}
	}
	return "", false
}

// holdsVariable reports whether field is tagged env, or is a struct with a field that holds a variable.
func holdsVariable(field reflect.StructField) bool {
	if _, ok := field.Tag.Lookup("env"); ok {
		return true
	}
	if field.Type.Kind() != reflect.Struct {
		return false
	}
	for i := range field.Type.NumField() {
		if holdsVariable(field.Type.Field(i)) {
			return true
		}
	}
	return false
}

// Name returns the variable of the field of a configuration struct T whose address field returns, by its env tag,
// so that an error about a value names it from the one place it is written.
func Name[T, F any](field func(cfg *T) *F) string {
	cfg := new(T)
	at := reflect.ValueOf(field(cfg)).Pointer()
	name, ok := fieldAt(reflect.ValueOf(cfg).Elem(), at)
	if !ok {
		panic(fmt.Sprintf("no field of %T is at the address given", cfg)) //nolint:forbidigo // a function that returns no field of T is a defect of its caller's code, found by the first run of it.
	}
	return name
}

// fieldAt returns the variable of the field of the struct v, or of a struct it embeds, at the address at.
func fieldAt(v reflect.Value, at uintptr) (string, bool) {
	for i := range v.NumField() {
		if field := v.Type().Field(i); field.Anonymous {
			if name, ok := fieldAt(v.Field(i), at); ok {
				return name, true
			}
		} else if v.Field(i).Addr().Pointer() == at {
			return variable(field), true
		}
	}
	return "", false
}

// variable returns the variable of field: the name of its env tag.
func variable(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("env"), ",")
	return name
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

// Origin is a variable that must be https://<host> without a path, a query or a fragment.
type Origin string

// UnmarshalText reads the value of the variable, and refuses one that is not https://<host> without a path.
func (o *Origin) UnmarshalText(text []byte) error {
	u, err := url.Parse(string(text))
	if err != nil || u.Host == "" || string(text) != "https://"+u.Host {
		return fmt.Errorf("not https://<host> without a path: %q", text)
	}
	*o = Origin(text)
	return nil
}
