// Package identitytest holds the contract of the identity port as one suite of tests, and the identity in memory that
// passes it. It is imported by tests only.
package identitytest

import (
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/identity"
)

// Contract runs the contract of the identity port against the identities open returns, a new empty one for each test.
func Contract(t *testing.T, open func(t *testing.T) identity.Identity) {
	t.Helper()
	t.Run("the first pairing creates the one owner", func(t *testing.T) { t.Parallel(); firstPairing(t, open(t)) })
	t.Run("pairing again in a channel replaces the owner's account", func(t *testing.T) { t.Parallel(); pairingReplaces(t, open(t)) })
	t.Run("pairing the same account again keeps one account", func(t *testing.T) { t.Parallel(); pairingSameAccount(t, open(t)) })
	t.Run("an unknown account resolves to nobody", func(t *testing.T) { t.Parallel(); unknownAccount(t, open(t)) })
	t.Run("pairing in another channel makes no second owner", func(t *testing.T) { t.Parallel(); noSecondOwner(t, open(t)) })
}

// firstPairing checks that the first pairing creates the one owner.
func firstPairing(t *testing.T, ids identity.Identity) {
	t.Helper()
	if _, _, ok, err := ids.Owner(t.Context()); err != nil || ok {
		t.Fatalf("Owner of an empty identity returned ok %v and %v, want no owner", ok, err)
	}
	account := identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}

	paired := pair(t, ids, account)

	user, accounts := owner(t, ids)
	if !paired.Owner || user != paired || paired.ID == "" {
		t.Fatalf("PairOwner returned %+v and Owner %+v, want the same owner", paired, user)
	}
	if !slices.Equal(accounts, []identity.Account{account}) {
		t.Fatalf("the owner's accounts are %+v, want %+v", accounts, account)
	}
	if got, ok := resolve(t, ids, "telegram", "42"); !ok || got != user {
		t.Fatalf("telegram 42 resolves to %+v (%v), want the owner %+v", got, ok, user)
	}
}

// pairingReplaces checks that pairing again in a channel replaces the owner's account.
func pairingReplaces(t *testing.T, ids identity.Identity) {
	t.Helper()
	first := pair(t, ids, identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"})

	again := pair(t, ids, identity.Account{Channel: "telegram", ExternalID: "43", Address: "43"})

	if again != first {
		t.Fatalf("pairing again returned %+v, want the owner %+v", again, first)
	}
	if got, ok := resolve(t, ids, "telegram", "43"); !ok || got != first {
		t.Fatalf("telegram 43 resolves to %+v (%v), want the owner", got, ok)
	}
	if got, ok := resolve(t, ids, "telegram", "42"); ok {
		t.Fatalf("telegram 42 resolves to %+v, want nobody", got)
	}
	if _, accounts := owner(t, ids); len(accounts) != 1 {
		t.Fatalf("the owner has the accounts %+v, want one", accounts)
	}
}

// pairingSameAccount checks that pairing the same account again keeps one account.
func pairingSameAccount(t *testing.T, ids identity.Identity) {
	t.Helper()
	first := pair(t, ids, identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"})

	again := pair(t, ids, identity.Account{Channel: "telegram", ExternalID: "42", Address: "420"})

	user, accounts := owner(t, ids)
	if again != first || user != first {
		t.Fatalf("pairing again returned %+v and Owner %+v, want the owner %+v", again, user, first)
	}
	want := []identity.Account{{Channel: "telegram", ExternalID: "42", Address: "420"}}
	if !slices.Equal(accounts, want) {
		t.Fatalf("the owner's accounts are %+v, want %+v", accounts, want)
	}
}

// unknownAccount checks that an unknown account resolves to nobody.
func unknownAccount(t *testing.T, ids identity.Identity) {
	t.Helper()
	pair(t, ids, identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"})

	if got, ok := resolve(t, ids, "telegram", "41"); ok {
		t.Fatalf("telegram 41 resolves to %+v, want nobody", got)
	}
	if got, ok := resolve(t, ids, "other", "42"); ok {
		t.Fatalf("other 42 resolves to %+v, want nobody", got)
	}
}

// noSecondOwner checks that pairing in another channel makes no second owner.
func noSecondOwner(t *testing.T, ids identity.Identity) {
	t.Helper()
	first := pair(t, ids, identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"})

	second := pair(t, ids, identity.Account{Channel: "slack", ExternalID: "U42", Address: "D42"})

	if second != first {
		t.Fatalf("pairing in another channel returned %+v, want the owner %+v", second, first)
	}
	_, accounts := owner(t, ids)
	want := []identity.Account{
		{Channel: "slack", ExternalID: "U42", Address: "D42"},
		{Channel: "telegram", ExternalID: "42", Address: "42"},
	}
	if !slices.Equal(accounts, want) {
		t.Fatalf("the owner's accounts are %+v, want %+v ordered by channel", accounts, want)
	}
}

// pair pairs the owner with the account and returns the owner.
func pair(t *testing.T, ids identity.Identity, account identity.Account) identity.User {
	t.Helper()
	owner, err := ids.PairOwner(t.Context(), account)
	if err != nil {
		t.Fatal(err)
	}
	return owner
}

// owner returns the owner and its accounts, failing the test when there is none.
func owner(t *testing.T, ids identity.Identity) (identity.User, []identity.Account) {
	t.Helper()
	user, accounts, ok, err := ids.Owner(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("there is no owner")
	}
	return user, accounts
}

// resolve returns the user of the account, and whether there is one.
func resolve(t *testing.T, ids identity.Identity, channel, externalID string) (identity.User, bool) {
	t.Helper()
	user, ok, err := ids.Resolve(t.Context(), channel, externalID)
	if err != nil {
		t.Fatal(err)
	}
	return user, ok
}
