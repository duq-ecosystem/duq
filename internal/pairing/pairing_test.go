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

func TestThePersonOfAnIdentifierBecomesTheOwner(t *testing.T) {
	t.Parallel()
	ids := identitytest.New()
	if err := pairing.OwnerByIdentifier(t.Context(), ids, "chat", "42"); err != nil {
		t.Fatalf("OwnerByIdentifier(chat, 42) = %v; want nil", err)
	}
	_, accounts, ok, err := ids.Owner(t.Context())
	if want := []identity.Account{{Channel: "chat", ExternalID: "42", Address: "42"}}; err != nil || !ok ||
		!slices.Equal(accounts, want) {
		t.Errorf("identity Owner() = %+v, %v, %v; want %+v, true, nil", accounts, ok, err, want)
	}
}
