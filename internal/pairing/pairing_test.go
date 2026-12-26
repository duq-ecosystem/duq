package pairing_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/pairing"
)

// Pipeline: Pairing codes are random characters of the alphabet.
func TestPairingCodesAreRandomCharactersOfTheAlphabet(t *testing.T) {
	t.Parallel()
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	first, second := pairing.Code(), pairing.Code()
	for _, code := range []string{first, second} {
		if len(code) != 8 || strings.Trim(code, alphabet) != "" {
			t.Errorf("Code() = %q; want 8 characters of %s", code, alphabet)
		}
	}
	if first == second {
		t.Errorf("Code(), Code() = %q, %q; want two different codes", first, second)
	}
}

// Pipeline: The person who sends the code becomes the owner.
// Pipeline: A person who sends the pairing code becomes the owner.
// Pipeline: The consumers of the ports run on the ports in memory.
func TestAPersonWhoSendsThePairingCodeBecomesTheOwner(t *testing.T) {
	t.Parallel()
	ids := identitytest.New()
	person := channel.Peer{ExternalID: "42", Address: "chat 42", Name: "Ann"}
	ch := channeltest.New("chat")
	ch.Pair("CODE2345", person)
	got, err := pairing.Owner(t.Context(), ids, ch.Pairing(), "chat", "CODE2345")
	if err != nil || got != person {
		t.Fatalf("pairing.Owner(chat, CODE2345) = %+v, %v; want %+v, nil", got, err, person)
	}
	_, accounts, ok, err := ids.Owner(t.Context())
	if want := []identity.Account{{Channel: "chat", ExternalID: "42", Address: "chat 42"}}; err != nil || !ok ||
		!slices.Equal(accounts, want) {
		t.Errorf("identity Owner() = %+v, %v, %v; want %+v, true, nil", accounts, ok, err, want)
	}
}

// Pipeline: Pairing and SetLanguage persist and update the owner's language.
func TestPipelinePairingAndSetLanguagePersistAndUpdateTheOwnersLanguage(t *testing.T) {
	t.Parallel()
	ids := identitytest.New()
	person := channel.Peer{ExternalID: "42", Address: "chat 42", Name: "Ann", Language: "ru"}
	ch := channeltest.New("chat")
	ch.Pair("CODE2345", person)

	got, err := pairing.Owner(t.Context(), ids, ch.Pairing(), "chat", "CODE2345")
	if err != nil || got != person {
		t.Fatalf("pairing.Owner(chat, CODE2345) = %+v, %v; want %+v, nil", got, err, person)
	}
	user, _, ok, err := ids.Owner(t.Context())
	if err != nil || !ok || user.Language != "ru" {
		t.Fatalf("Owner() after pairing with ru = %+v, %v, %v; want Language=ru", user, ok, err)
	}
	resolved, ok, err := ids.Resolve(t.Context(), "chat", "42")
	if err != nil || !ok || resolved.Language != "ru" {
		t.Fatalf("Resolve() after pairing with ru = %+v, %v, %v; want Language=ru", resolved, ok, err)
	}
	if err := ids.SetLanguage(t.Context(), user.ID, ""); err != nil {
		t.Fatalf("SetLanguage(empty) = %v; want nil", err)
	}
	if user, _, ok, err = ids.Owner(t.Context()); err != nil || !ok || user.Language != "ru" {
		t.Errorf("Owner().Language after empty SetLanguage = %q, ok=%v, err=%v; want ru", user.Language, ok, err)
	}
	if err := ids.SetLanguage(t.Context(), user.ID, "en"); err != nil {
		t.Fatalf("SetLanguage(en) = %v; want nil", err)
	}
	if user, _, ok, err = ids.Owner(t.Context()); err != nil || !ok {
		t.Fatalf("Owner() = %v, %v; want true, nil", ok, err)
	}
	if resolved, ok, err = ids.Resolve(t.Context(), "chat", "42"); err != nil || !ok {
		t.Fatalf("Resolve() = %v, %v; want true, nil", ok, err)
	}
	if user.Language != "en" || resolved.Language != "en" {
		t.Errorf("after SetLanguage(en): Owner=%+v, Resolve=%+v; want Language=en", user, resolved)
	}
}
