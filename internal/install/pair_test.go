package install

import (
	"slices"
	"testing"
)

func TestAnOwnerIdentifierOfTheOldConfigurationChoosesThePairingWithoutADialogue(t *testing.T) {
	for _, c := range []struct {
		existing map[string]string
		want     []string
	}{
		{map[string]string{"DUQ_TELEGRAM_OWNER_ID": "42"}, []string{"duq", "pair", "--external-id", "42"}},
		{map[string]string{"DUQ_TELEGRAM_OWNER_ID": "0"}, []string{"duq", "pair"}},
		{map[string]string{"DUQ_TELEGRAM_OWNER_ID": ""}, []string{"duq", "pair"}},
		{map[string]string{}, []string{"duq", "pair"}},
	} {
		if got := pairing(c.existing); !slices.Equal(got, c.want) {
			t.Errorf("pairing(%v) = %q, want %q", c.existing, got, c.want)
		}
	}
}
