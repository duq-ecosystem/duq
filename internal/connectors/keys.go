package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

// placeholder matches the {variable} of the declared value of a header.
var placeholder = regexp.MustCompile(`\{[^{}]*\}`)

// keys keeps the values of the headers the owner gave for each connector, as one JSON object by the header's name,
// in the secret secretName of the connector.
type keys struct {
	secrets secrets.Store
}

// kept returns the kept values of the headers the owner gave for the connector name, by the header's name.
func (k keys) kept(ctx context.Context, name string) (map[string]string, error) {
	values := map[string]string{}
	value, err := k.secrets.Get(ctx, secretName(name))
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return values, nil
	case err != nil:
		return nil, err
	}
	return values, json.Unmarshal([]byte(value), &values)
}

// put keeps the values of the headers of the connector name.
func (k keys) put(ctx context.Context, name string, values map[string]string) error {
	value, err := json.Marshal(values)
	if err != nil {
		return err
	}
	return k.secrets.Put(ctx, secretName(name), string(value))
}

// delete deletes the values of the headers of the connector name.
func (k keys) delete(ctx context.Context, name string) error {
	return k.secrets.Delete(ctx, secretName(name))
}

// secretName returns the name of the secret of the keys of the connector name in the store of secrets.
func secretName(name string) string {
	return "connector/" + name
}

// headers returns the headers the server of c is sent: the kept values the owner gave, and the declared value of
// every required header that is not asked of the owner.
func (k keys) headers(ctx context.Context, c Connector) (map[string]string, error) {
	headers, err := k.kept(ctx, c.Name)
	if err != nil {
		return nil, err
	}
	for _, h := range c.Headers {
		if h.Required && !asked(h.Value) {
			headers[h.Name] = h.Value
		}
	}
	return headers, nil
}

// asked reports whether a header declared with the value is asked of the owner: the value is empty or has a
// placeholder.
func asked(value string) bool {
	return value == "" || placeholder.MatchString(value)
}

// needsKey reports whether one of the headers is required and asked of the owner.
func needsKey(headers []Header) bool {
	return slices.ContainsFunc(headers, func(h Header) bool { return h.Required && asked(h.Value) })
}

// askedNames returns the names of the required headers of c asked of the owner.
func askedNames(c Connector) []string {
	var names []string
	for _, h := range c.Headers {
		if h.Required && asked(h.Value) {
			names = append(names, h.Name)
		}
	}
	return names
}

// waiting returns the first header of c that is required and asked of the owner and has no kept value in values,
// and whether there is one.
func waiting(c Connector, values map[string]string) (Header, bool) {
	for _, h := range c.Headers {
		if _, kept := values[h.Name]; h.Required && asked(h.Value) && !kept {
			return h, true
		}
	}
	return Header{}, false
}

// unfillable returns the first required header of c whose declared value has more than one placeholder, which one
// key cannot fill, and whether there is one.
func unfillable(c Connector) (Header, bool) {
	for _, h := range c.Headers {
		if h.Required && len(placeholder.FindAllString(h.Value, 2)) > 1 {
			return h, true
		}
	}
	return Header{}, false
}

// fill returns the declared value of a header asked of the owner with its placeholder replaced by key, or key when
// nothing is declared.
func fill(declared, key string) string {
	if declared == "" {
		return key
	}
	at := placeholder.FindStringIndex(declared)
	return declared[:at[0]] + key + declared[at[1]:]
}
