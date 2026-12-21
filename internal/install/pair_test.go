package install

import (
	"slices"
	"testing"
)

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
