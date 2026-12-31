package identitytest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/identity"
)

// Pipeline: An unknown account resolves to nobody.
// Pipeline: The first pairing creates the owner.
// Pipeline: Pairing again in a channel replaces the owner's account.
// Pipeline: Pairing the same account again keeps one account.
// Pipeline: The owner is returned with the accounts of every channel.
// Pipeline: Pairing in another channel makes no second owner.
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
			if got, ok := resolve(t, ids, guest.Channel, guest.ExternalID); !ok || !sameUser(got, person) || got.Owner || got.ID == "" {
				t.Errorf("Resolve(%q, %q) = %+v, %v; want %+v, a person who is not the owner, true", guest.Channel, guest.ExternalID, got, ok, person)
			}
		})
		return ids
	})
}

func TestTheAllowlistInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	AllowlistContract(t, func(*testing.T) identity.Allowlist { return New() })
}

// Pipeline: Owner location persists across set, get, and clear
func TestPipelineOwnerLocationPersistsAcrossSetGetAndClear(t *testing.T) {
	t.Parallel()
	LocationsContract(t, func(t *testing.T) (identity.Locations, string) {
		t.Helper()
		ids := New()
		if err := ids.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
			t.Fatal(err)
		}
		owner, _, ok, err := ids.Owner(t.Context())
		if err != nil || !ok {
			t.Fatalf("Owner() = (%+v, %v, %v)", owner, ok, err)
		}
		return ids, owner.ID
	})
}
