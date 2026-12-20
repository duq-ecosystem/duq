package install

import (
	"context"
	"io"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// titles is a screen that records the titles of its steps and runs none of them.
type titles struct {
	screen.Screen
	steps []string
}

func (s *titles) Step(_ context.Context, title string, _ func(context.Context, io.Writer, io.Writer) error) error {
	s.steps = append(s.steps, title)
	return nil
}

func TestTheStepOfTheDatabaseIsNamedDatabase(t *testing.T) {
	t.Parallel()
	s := &titles{}
	if _, _, err := databaseStep(t.Context(), Options{Screen: s}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.steps, []string{"Database"}) {
		t.Errorf("the steps are %q, want Database", s.steps)
	}
}

func TestAnOwnerIdentifierOfTheOldConfigurationChoosesThePairingWithoutADialogue(t *testing.T) {
	t.Parallel()
	names, setups := offered(t)
	for _, name := range names {
		old := setups[name].OldOwner
		if old == "" {
			continue
		}
		for _, c := range []struct {
			existing map[string]string
			want     []string
		}{
			{map[string]string{old: "42"}, []string{"duq", "pair", "--external-id", "42"}},
			{map[string]string{old: "0"}, []string{"duq", "pair"}},
			{map[string]string{old: ""}, []string{"duq", "pair"}},
			{map[string]string{}, []string{"duq", "pair"}},
		} {
			if got := pairing(c.existing, old); !slices.Equal(got, c.want) {
				t.Errorf("pairing(%v, %s) = %q, want %q", c.existing, old, got, c.want)
			}
		}
	}
}
