package migrations

import (
	"errors"
	"slices"
	"testing"
)

// reversible is a sealing of the test: the name, a colon and the value.
func reversible(name, value string) ([]byte, error) {
	return []byte(name + ":" + value), nil
}

func TestTheKeptSignInIsSealedByTheMigration(t *testing.T) {
	t.Parallel()
	got, err := sealCredentials([]credential{{Engine: "first", Secret: "K"}, {Engine: "second", Secret: "T"}}, reversible)
	if err != nil {
		t.Fatal(err)
	}
	want := []secret{{Name: "engine/first", Value: []byte("engine/first:K")}, {Name: "engine/second", Value: []byte("engine/second:T")}}
	if !slices.EqualFunc(got, want, func(a, b secret) bool { return a.Name == b.Name && string(a.Value) == string(b.Value) }) {
		t.Errorf("the rows of secrets are %q, want %q", got, want)
	}
}

func TestASealingThatFailsFailsTheMigration(t *testing.T) {
	t.Parallel()
	failure := errors.New("no key")
	_, err := sealCredentials([]credential{{Engine: "first", Secret: "K"}}, func(string, string) ([]byte, error) { return nil, failure })
	if !errors.Is(err, failure) {
		t.Errorf("the migration's function returned %v, want %v", err, failure)
	}
}
