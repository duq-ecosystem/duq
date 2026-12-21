package pairing_test

import (
	"context"
	"errors"
	"slices"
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
		t.Fatalf("Code() returned %v", err)
	}
	second, err := pairing.Code()
	if err != nil {
		t.Fatalf("Code() returned %v", err)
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
		t.Fatalf("Owner() = %+v, %v; want %+v, nil", got, err, person)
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
		t.Fatalf("OwnerByIdentifier() returned %v", err)
	}
	_, accounts, ok, err := ids.Owner(t.Context())
	if want := []identity.Account{{Channel: "chat", ExternalID: "42", Address: "42"}}; err != nil || !ok ||
		!slices.Equal(accounts, want) {
		t.Errorf("identity Owner() = %+v, %v, %v; want %+v, true, nil", accounts, ok, err, want)
	}
}
