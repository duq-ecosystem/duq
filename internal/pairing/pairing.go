// Package pairing makes a person of a channel the owner of Duq: the person who sends a pairing code there, or the
// person of an identifier.
package pairing

import (
	"context"
	"crypto/rand"
	"encoding/base32"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/identity"
)

// codeAlphabet is the alphabet of a pairing code: capital letters and digits without the look-alikes I, O, 0 and 1.
// Its 32 characters are the digits of base32, five bits each.
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// codeBytes is the number of random bytes of a pairing code: 40 bits, eight characters.
const codeBytes = 5

// Code returns a new pairing code of random characters of codeAlphabet.
func Code() (string, error) {
	b := make([]byte, codeBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.NewEncoding(codeAlphabet).WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// Owners is what the pairing asks of the identity.
type Owners interface {
	PairOwner(ctx context.Context, account identity.Account) error
}

// Owner waits for the person who sends code in the channel named name, whose pairing is ch, makes that person the
// owner in ids and returns the person.
func Owner(ctx context.Context, ids Owners, ch channel.Pairing, name, code string) (channel.Peer, error) {
	peer, err := ch.Paired(ctx, code)
	if err != nil {
		return channel.Peer{}, err
	}
	account := identity.Account{Channel: name, ExternalID: peer.ExternalID, Address: peer.Address}
	if err := ids.PairOwner(ctx, account); err != nil {
		return channel.Peer{}, err
	}
	return peer, nil
}

// OwnerByIdentifier makes the person known in the channel named name by the identifier id the owner in ids, with id
// as the address.
func OwnerByIdentifier(ctx context.Context, ids Owners, name, id string) error {
	return ids.PairOwner(ctx, identity.Account{Channel: name, ExternalID: id, Address: id})
}
