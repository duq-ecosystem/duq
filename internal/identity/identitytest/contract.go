// Package identitytest holds the contract of the identity port as one suite of tests, and the identity in memory that
// passes it. It is imported by tests only.
package identitytest

import (
	"bytes"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/identity"
)

// Contract runs the contract of the identity port against the identities open returns, a new empty one for each test.
func Contract(t *testing.T, open func(t *testing.T) identity.Identity) {
	t.Helper()
	scenarios := []struct {
		name string
		run  func(t *testing.T, ids identity.Identity)
	}{
		{name: "the_first_pairing_creates_the_one_owner", run: func(t *testing.T, ids identity.Identity) {
			if _, _, ok, err := ids.Owner(t.Context()); err != nil || ok {
				t.Errorf("Owner() of an empty identity = ok %v, %v; want ok false, nil", ok, err)
			}
			account := identity.Account{Channel: "one", ExternalID: "42", Address: "42"}

			user := pair(t, ids, account)

			_, accounts := owner(t, ids)
			if !user.Owner || user.ID == "" {
				t.Errorf("Owner() after PairOwner(%+v) = %+v; want an owner with an identifier", account, user)
			}
			if !slices.Equal(accounts, []identity.Account{account}) {
				t.Errorf("Owner() returned the accounts %+v; want %+v", accounts, []identity.Account{account})
			}
			if got, ok := resolve(t, ids, "one", "42"); !ok || !sameUser(got, user) {
				t.Errorf("Resolve(%q, %q) = %+v, %v; want %+v, true", "one", "42", got, ok, user)
			}
		}},
		{name: "pairing_again_in_a_channel_replaces_the_owners_account", run: func(t *testing.T, ids identity.Identity) {
			first := pair(t, ids, identity.Account{Channel: "one", ExternalID: "42", Address: "42"})

			again := pair(t, ids, identity.Account{Channel: "one", ExternalID: "43", Address: "43"})

			if !sameUser(again, first) {
				t.Errorf("Owner() after PairOwner again = %+v; want %+v", again, first)
			}
			if got, ok := resolve(t, ids, "one", "43"); !ok || !sameUser(got, first) {
				t.Errorf("Resolve(%q, %q) = %+v, %v; want %+v, true", "one", "43", got, ok, first)
			}
			if got, ok := resolve(t, ids, "one", "42"); ok {
				t.Errorf("Resolve(%q, %q) = %+v, true; want nobody, false", "one", "42", got)
			}
			if _, accounts := owner(t, ids); len(accounts) != 1 {
				t.Errorf("Owner() returned the accounts %+v; want one", accounts)
			}
		}},
		{name: "pairing_the_same_account_again_keeps_one_account", run: func(t *testing.T, ids identity.Identity) {
			first := pair(t, ids, identity.Account{Channel: "one", ExternalID: "42", Address: "42"})

			again := pair(t, ids, identity.Account{Channel: "one", ExternalID: "42", Address: "420"})

			user, accounts := owner(t, ids)
			if !sameUser(again, first) || !sameUser(user, first) {
				t.Errorf("Owner() after PairOwner again = %+v and then %+v; want %+v", again, user, first)
			}
			want := []identity.Account{{Channel: "one", ExternalID: "42", Address: "420"}}
			if !slices.Equal(accounts, want) {
				t.Errorf("Owner() returned the accounts %+v; want %+v", accounts, want)
			}
		}},
		{name: "an_unknown_account_resolves_to_nobody", run: func(t *testing.T, ids identity.Identity) {
			pair(t, ids, identity.Account{Channel: "one", ExternalID: "42", Address: "42"})

			if got, ok := resolve(t, ids, "one", "41"); ok {
				t.Errorf("Resolve(%q, %q) = %+v, true; want nobody, false", "one", "41", got)
			}
			if got, ok := resolve(t, ids, "other", "42"); ok {
				t.Errorf("Resolve(%q, %q) = %+v, true; want nobody, false", "other", "42", got)
			}
		}},
		{name: "pairing_in_another_channel_makes_no_second_owner", run: func(t *testing.T, ids identity.Identity) {
			first := pair(t, ids, identity.Account{Channel: "one", ExternalID: "42", Address: "42"})

			second := pair(t, ids, identity.Account{Channel: "another", ExternalID: "U42", Address: "D42"})

			if !sameUser(second, first) {
				t.Errorf("Owner() after PairOwner in another channel = %+v; want %+v", second, first)
			}
			_, accounts := owner(t, ids)
			want := []identity.Account{
				{Channel: "another", ExternalID: "U42", Address: "D42"},
				{Channel: "one", ExternalID: "42", Address: "42"},
			}
			if !slices.Equal(accounts, want) {
				t.Errorf("Owner() returned the accounts %+v; want %+v ordered by channel", accounts, want)
			}
		}},
		{name: "pairing_and_set_language_persist_and_update_the_owners_language", run: func(t *testing.T, ids identity.Identity) {
			user := pair(t, ids, identity.Account{Channel: "one", ExternalID: "42", Address: "42"})
			if err := ids.SetLanguage(t.Context(), user.ID, " ru "); err != nil {
				t.Fatalf("SetLanguage(ru) = %v; want nil", err)
			}
			gotOwner, _ := owner(t, ids)
			gotResolved, ok := resolve(t, ids, "one", "42")
			if !ok || gotOwner.Language != "ru" || gotResolved.Language != "ru" {
				t.Fatalf("after SetLanguage(ru): Owner=%+v, Resolve=%+v; want Language=ru", gotOwner, gotResolved)
			}
			if err := ids.SetLanguage(t.Context(), user.ID, "   "); err != nil {
				t.Fatalf("SetLanguage(empty) = %v; want nil", err)
			}
			if gotOwner, _ = owner(t, ids); gotOwner.Language != "ru" {
				t.Errorf("after empty SetLanguage: Owner.Language = %q; want ru", gotOwner.Language)
			}
			if err := ids.SetLanguage(t.Context(), user.ID, "en"); err != nil {
				t.Fatalf("SetLanguage(en) = %v; want nil", err)
			}
			gotOwner, _ = owner(t, ids)
			gotResolved, _ = resolve(t, ids, "one", "42")
			if gotOwner.Language != "en" || gotResolved.Language != "en" {
				t.Errorf("after SetLanguage(en): Owner=%+v, Resolve=%+v; want Language=en", gotOwner, gotResolved)
			}
		}},
		{name: "pairing_and_set_voiceprint_persist_and_clear_the_owners_voiceprint", run: func(t *testing.T, ids identity.Identity) {
			user := pair(t, ids, identity.Account{Channel: "one", ExternalID: "42", Address: "42"})
			raw := []byte{1, 2, 3, 4}
			if err := ids.SetVoiceprint(t.Context(), user.ID, raw); err != nil {
				t.Fatalf("SetVoiceprint(raw) = %v; want nil", err)
			}
			raw[0] = 99
			gotOwner, _ := owner(t, ids)
			gotResolved, ok := resolve(t, ids, "one", "42")
			want := []byte{1, 2, 3, 4}
			if !ok || !bytes.Equal(gotOwner.Voiceprint, want) || !bytes.Equal(gotResolved.Voiceprint, want) {
				t.Fatalf("after SetVoiceprint: Owner=%v, Resolve=%v; want %v", gotOwner.Voiceprint, gotResolved.Voiceprint, want)
			}
			gotOwner.Voiceprint[1] = 88
			gotOwner2, _ := owner(t, ids)
			if !bytes.Equal(gotOwner2.Voiceprint, want) {
				t.Fatalf("Owner.Voiceprint mutated through caller slice: %v; want %v", gotOwner2.Voiceprint, want)
			}
			if err := ids.SetVoiceprint(t.Context(), user.ID, nil); err != nil {
				t.Fatalf("SetVoiceprint(nil) = %v; want nil", err)
			}
			gotOwner, _ = owner(t, ids)
			gotResolved, _ = resolve(t, ids, "one", "42")
			if len(gotOwner.Voiceprint) != 0 || len(gotResolved.Voiceprint) != 0 {
				t.Errorf("after SetVoiceprint(nil): Owner=%v, Resolve=%v; want empty", gotOwner.Voiceprint, gotResolved.Voiceprint)
			}
		}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) { t.Parallel(); scenario.run(t, open(t)) })
	}
}

// pair pairs the owner with the account and returns the owner.
func pair(t *testing.T, ids identity.Identity, account identity.Account) identity.User {
	t.Helper()
	if err := ids.PairOwner(t.Context(), account); err != nil {
		t.Fatalf("PairOwner(%+v) = %v; want nil", account, err)
	}
	user, _ := owner(t, ids)
	return user
}

// owner returns the owner and its accounts, failing the test when there is none.
func owner(t *testing.T, ids identity.Identity) (identity.User, []identity.Account) {
	t.Helper()
	user, accounts, ok, err := ids.Owner(t.Context())
	if err != nil {
		t.Fatalf("Owner() = %v; want nil", err)
	}
	if !ok {
		t.Fatal("Owner() = ok false; want an owner")
	}
	return user, accounts
}

func sameUser(a, b identity.User) bool {
	return a.ID == b.ID && a.Owner == b.Owner && a.Language == b.Language && bytes.Equal(a.Voiceprint, b.Voiceprint)
}

// resolve returns the user of the account, and whether there is one.
func resolve(t *testing.T, ids identity.Identity, channel, externalID string) (identity.User, bool) {
	t.Helper()
	user, ok, err := ids.Resolve(t.Context(), channel, externalID)
	if err != nil {
		t.Fatalf("Resolve(%q, %q) = %v; want nil", channel, externalID, err)
	}
	return user, ok
}
