package pairing_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/pairing"
)

func TestPairingCodesAreRandomCharactersOfTheAlphabet(t *testing.T) {
	t.Parallel()
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	first, err := pairing.Code()
	if err != nil {
		t.Fatal(err)
	}
	second, err := pairing.Code()
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{first, second} {
		if len(code) != 8 || strings.Trim(code, alphabet) != "" {
			t.Errorf("the code %q is not 8 characters of %s", code, alphabet)
		}
	}
	if first == second {
		t.Errorf("two codes are both %q", first)
	}
}

// sentCode is a pairing of the test in which the person returns the code they were given.
type sentCode struct {
	code   string
	person channel.Peer
}

func (sentCode) Link(_ context.Context, code string) (string, error) { return "link " + code, nil }

func (s sentCode) Paired(_ context.Context, code string) (channel.Peer, error) {
	if code != s.code {
		return channel.Peer{}, errors.New("nobody sent the code " + code)
	}
	return s.person, nil
}

func TestAPersonWhoSendsThePairingCodeBecomesTheOwner(t *testing.T) {
	t.Parallel()
	ids := identitytest.New()
	person := channel.Peer{ExternalID: "42", Address: "chat 42", Name: "Ann"}
	got, err := pairing.Owner(t.Context(), ids, sentCode{code: "CODE2345", person: person}, "chat", "CODE2345")
	if err != nil || got != person {
		t.Fatalf("the pairing returned %+v, %v; want %+v", got, err, person)
	}
	assertOwner(t, ids, identity.Account{Channel: "chat", ExternalID: "42", Address: "chat 42"})
}

func TestThePersonOfAnIdentifierBecomesTheOwner(t *testing.T) {
	t.Parallel()
	ids := identitytest.New()
	if err := pairing.OwnerByIdentifier(t.Context(), ids, "chat", "42"); err != nil {
		t.Fatal(err)
	}
	assertOwner(t, ids, identity.Account{Channel: "chat", ExternalID: "42", Address: "42"})
}

// assertOwner checks that the owner of ids has the one account want.
func assertOwner(t *testing.T, ids identity.Identity, want identity.Account) {
	t.Helper()
	_, accounts, ok, err := ids.Owner(t.Context())
	if err != nil || !ok || len(accounts) != 1 || accounts[0] != want {
		t.Errorf("the owner has the accounts %+v (paired %v, %v), want %+v", accounts, ok, err, want)
	}
}
