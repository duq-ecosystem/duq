package identitytest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/identity"
)

func TestTheIdentityInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	Contract(t, func(*testing.T) identity.Identity { return New() })
}

// Pipeline: The identity in memory holds a person who is not the owner.
func TestTheIdentityInMemoryKeepsTheContractBesideAPersonWhoIsNotTheOwner(t *testing.T) {
	t.Parallel()
	guest := identity.Account{Channel: "one", ExternalID: "7", Address: "7"}
	Contract(t, func(t *testing.T) identity.Identity {
		t.Helper()
		ids := New()
		person := ids.Know(guest)
		t.Cleanup(func() {
			if got, ok := resolve(t, ids, guest.Channel, guest.ExternalID); !ok || got != person || got.Owner || got.ID == "" {
				t.Errorf("Resolve(%q, %q) = %+v, %v; want %+v, a person who is not the owner, true", guest.Channel, guest.ExternalID, got, ok, person)
			}
		})
		return ids
	})
}
